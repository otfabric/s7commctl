// SPDX-License-Identifier: MIT

//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// run executes the binary named by S7COMMCTL_E2E_BIN (set by make e2e).
func run(t *testing.T, args ...string) (output string, exitCode int) {
	t.Helper()
	return runEnv(t, nil, args...)
}

// runEnv is run with env ("NAME=value") added to the environment.
func runEnv(t *testing.T, env []string, args ...string) (output string, exitCode int) {
	t.Helper()
	bin := os.Getenv("S7COMMCTL_E2E_BIN")
	if bin == "" {
		t.Fatal("S7COMMCTL_E2E_BIN is not set; run make e2e")
	}
	var out bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return out.String(), 0
	case errors.As(err, &exit):
		return out.String(), exit.ExitCode()
	default:
		t.Fatalf("run %s: %v", bin, err)
		return "", -1
	}
}

func TestVersionPrintsTheBuiltVersion(t *testing.T) {
	output, code := run(t, "version")
	if code != 0 {
		t.Fatalf("exit code %d, want 0\n%s", code, output)
	}
	// make e2e sets the variable to the tag of HEAD, empty when HEAD has none: then dev.
	want, ok := os.LookupEnv("S7COMMCTL_E2E_VERSION")
	if !ok {
		t.Fatal("S7COMMCTL_E2E_VERSION is not set; run make e2e")
	}
	if want = strings.TrimPrefix(want, "v"); want == "" {
		want = "dev"
	}
	if !strings.HasPrefix(output, "s7commctl "+want+" (") || strings.Count(output, "\n") != 1 ||
		!strings.Contains(output, ", go-s7comm ") {
		t.Fatalf("output is not the line of s7commctl %s:\n%s", want, output)
	}
	output, code = run(t, "version", "--json")
	if code != 0 || !strings.HasPrefix(output, `{"name":"s7commctl","version":"`+want+`","tag":`) {
		t.Fatalf("version --json: exit %d\n%s", code, output)
	}
}

// An unknown command is a usage error: exit code 2 in docs/exitcodes.md.
func TestUnknownCommandIsAUsageError(t *testing.T) {
	output, code := run(t, "nosuchcommand")
	if code != 2 {
		t.Fatalf("exit code %d, want 2\n%s", code, output)
	}
	if !strings.Contains(output, `unknown command "nosuchcommand"`) {
		t.Fatalf("output does not name the unknown command:\n%s", output)
	}
}

// S7COMMCTL_REQUEST_TIMEOUT sets --request-timeout: a negative value is a
// usage error (exit 2) before connecting, as on the command line.
func TestRequestTimeoutFromTheEnvironment(t *testing.T) {
	output, code := runEnv(t, []string{"S7COMMCTL_REQUEST_TIMEOUT=-1"}, "identify", "--ip", "127.0.0.1", "--port", "1")
	if code != 2 {
		t.Fatalf("exit code %d, want 2\n%s", code, output)
	}
	if !strings.Contains(output, "request-timeout must be >= 0 (0: no bound per request), got -1") {
		t.Fatalf("output does not name --request-timeout:\n%s", output)
	}
}

// The project commands work on files alone: exit code 1 for a difference, 3 for a
// file that is no export.
func TestProjectDiff(t *testing.T) {
	const block = "DATA_BLOCK \"Motor\"\n{ S7_Optimized_Access := 'FALSE' }\nVERSION : 0.1\nNON_RETAIN\n   STRUCT\n      Count : %s;\n      Speed : Int;\n   END_STRUCT;\n\n\nBEGIN\n\nEND_DATA_BLOCK\n"
	dir := t.TempDir()
	file := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	before, after := file("before.db", fmt.Sprintf(block, "Int")), file("after.db", fmt.Sprintf(block, "DInt"))
	if output, code := run(t, "project", "diff", before, before); code != 0 || !strings.Contains(output, "No differences") {
		t.Errorf("the same: exit %d\n%s", code, output)
	}
	if output, code := run(t, "project", "diff", before, after); code != 1 || !strings.Contains(output, "~ blocks/Motor/layout/offsets/Speed: 2.0 -> 4.0") {
		t.Errorf("a difference: exit %d\n%s", code, output)
	}
	if output, code := run(t, "project", "validate", file("bad.db", "no export")); code != 3 {
		t.Errorf("no export: exit %d\n%s", code, output)
	}
}

// From an export to a program: the marker, the code, and a program with it that reads and
// writes a test server.
func TestGenerate(t *testing.T) {
	const dir = "testdata/drive"
	export, manifest := filepath.Join(dir, "Drive.xml"), filepath.Join(dir, "manifest.json")
	source, err := os.ReadFile(export)
	if err != nil {
		t.Fatal(err)
	}
	output, code := run(t, "generate", "marker", export, "--manifest", manifest, "--block", "Drive")
	if code != 0 || strings.Count(output, "16#") != 5 {
		t.Fatalf("marker: exit %d\n%s", code, output)
	}
	for _, f := range strings.Fields(output) {
		if strings.HasPrefix(f, "16#") && !bytes.Contains(source, []byte(f)) {
			t.Errorf("%s does not have %s", export, f)
		}
	}

	file := filepath.Join(t.TempDir(), "plc.go")
	output, code = run(t, "generate", "go", export, "--manifest", manifest, "--writable", "Drive.Setpoint", "--output", file)
	if code != 0 || !strings.Contains(output, "not in the code: Recipe: ") || !strings.Contains(output, "warning: writes from generated code are experimental") {
		t.Fatalf("go: exit %d\n%s", code, output)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(dir, "plc", "plc.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("the code is not that of %s/plc/plc.go, whose README.md says how to renew it:\n%s", dir, got)
	}

	out, err := exec.Command("go", "run", "./"+dir+"/client").CombinedOutput()
	const wantRun = "setpoint 1.5, enable true, hours 1234\n" +
		"without permission: not-sent true\n" +
		"acknowledged: setpoint 25.5\n" +
		"another marker: not-sent true\n"
	if err != nil || string(out) != wantRun {
		t.Errorf("the program: %v\n%s\nwant\n%s", err, out, wantRun)
	}

	// What the project forbids stays forbidden, and there is no code.
	if output, code := run(t, "generate", "go", export, "--manifest", manifest, "--writable", "Drive.Hours"); code != 3 || !strings.Contains(output, "ExternalWritable") {
		t.Errorf("a restricted value: exit %d\n%s", code, output)
	}
}

// From an export to a simulated controller whose values change, a program with generated code
// that reads it, and the end by a signal, which is Ctrl-Break on Windows.
func TestServe(t *testing.T) {
	const dir = "testdata/drive"
	from := []string{"serve", "--project", filepath.Join(dir, "Drive.xml"), "--manifest", filepath.Join(dir, "manifest.json")}
	cmd := endable(exec.Command(os.Getenv("S7COMMCTL_E2E_BIN"), append(from, "--scenario", filepath.Join(dir, "scenario.json"), "--listen", "127.0.0.1:0")...))
	cmd.Env = append(os.Environ(), "S7COMMCTL_TIMEOUT=100") // of other commands too: no error here
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill() }() // does nothing after Wait
	lines := bufio.NewScanner(stdout)
	if !lines.Scan() {
		t.Fatalf("no output: %v\n%s", lines.Err(), stderr.String())
	}
	address, what, _ := strings.Cut(strings.TrimPrefix(lines.Text(), "listening on "), ": ")
	if !strings.Contains(what, "It is no PLC and not PLCSIM") {
		t.Errorf("first line %q", lines.Text())
	}

	if output, code := run(t, "serve", "--check", "--listen", address); code != 0 || output != address+" accepts connections\n" {
		t.Errorf("check: exit %d\n%s", code, output)
	}
	out, err := exec.Command("go", "run", "./"+dir+"/watch", address).CombinedOutput()
	const want = "the values change, and fit each other\n" +
		"first write: access denied\n" +
		"second write: enable true\n" +
		"write of the generated code: not-sent true\n"
	if err != nil || string(out) != want {
		t.Errorf("the program: %v\n%s\nwant\n%s", err, out, want)
	}

	if err := askToEnd(cmd); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	var events strings.Builder
	for lines.Scan() {
		events.WriteString(lines.Text() + "\n")
	}
	if err := cmd.Wait(); err != nil || time.Since(start) > 9*time.Second {
		t.Errorf("the end: %v after %v\n%s", err, time.Since(start), stderr.String())
	}
	if !strings.Contains(events.String(), ` "not now": refuse`) {
		t.Errorf("no fault in\n%s", events.String())
	}
	if want := "not in the simulated controller: Recipe: no offsets (optimized)"; !strings.Contains(stderr.String(), want) {
		t.Errorf("no %q in\n%s", want, stderr.String())
	}

	// Nobody is there any more, and no other address without a word about the clients.
	if output, code := run(t, "serve", "--check", "--listen", address, "--timeout", "100"); code != 4 {
		t.Errorf("check after the end: exit %d\n%s", code, output)
	}
	if output, code := run(t, append(from, "--listen", "0.0.0.0:0")...); code != 2 || !strings.Contains(output, "--insecure-allow-any-client") {
		t.Errorf("another address: exit %d\n%s", code, output)
	}
}

// serveDrive is serve of the test data, at a free port.
func serveDrive(stdout, stderr io.Writer) *exec.Cmd {
	const dir = "testdata/drive"
	cmd := endable(exec.Command(os.Getenv("S7COMMCTL_E2E_BIN"), "serve", "--project", filepath.Join(dir, "Drive.xml"), "--manifest", filepath.Join(dir, "manifest.json"), "--listen", "127.0.0.1:0"))
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return cmd
}

// pipe returns a pipe that the test closes at its end.
func pipe(t *testing.T) (r, w *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = r.Close(), w.Close() })
	return r, w
}

// listening reads the first line of serve, and returns the address.
func listening(t *testing.T, r *os.File) string {
	t.Helper()
	var line string
	var err error
	read := make(chan struct{})
	go func() {
		line, err = bufio.NewReader(r).ReadString('\n')
		close(read)
	}()
	select { // and no deadline, which a pipe of Windows does not have
	case <-read:
	case <-time.After(30 * time.Second):
		t.Fatal("no line for 30 s")
	}
	address, _, ok := strings.Cut(strings.TrimPrefix(line, "listening on "), ": ")
	if err != nil || !ok {
		t.Fatalf("%q: %v", line, err)
	}
	return address
}

// ends waits for the process, for at most the 9 s of the documents and what starting takes.
func ends(t *testing.T, cmd *exec.Cmd) int {
	t.Helper()
	late := time.AfterFunc(9*time.Second, func() { _ = cmd.Process.Kill() })
	defer late.Stop()
	_ = cmd.Wait()
	return cmd.ProcessState.ExitCode() // -1 after a signal
}

// askAgainUntilItEnds asks the process to end every half a second, and returns its exit code. Not
// twice only: the system can make one of two signals when the process did not take the first.
func askAgainUntilItEnds(t *testing.T, cmd *exec.Cmd) int {
	t.Helper()
	stop := make(chan struct{})
	var asking sync.WaitGroup
	asking.Go(func() {
		for {
			_ = askToEnd(cmd)
			select {
			case <-stop:
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
	})
	defer asking.Wait()
	defer close(stop)
	return ends(t, cmd)
}

// A reader of stdout that goes away ends serve with an exit code and not by SIGPIPE: with the
// first line when it is not there from the start, and with the next line when it goes later.
// Then stderr can be one that takes nothing.
func TestServeStdoutClosed(t *testing.T) {
	for _, later := range []bool{false, true} {
		r, w := pipe(t)
		if !later {
			_ = r.Close()
		}
		var said bytes.Buffer
		cmd := serveDrive(w, &said)
		errR, errW := pipe(t)
		if later {
			cmd.Stderr = errW
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		_ = w.Close()
		if later {
			address := listening(t, r)
			fill(t, errW)
			_ = r.Close()
			conn, err := net.Dial("tcp", address) // which makes a line
			if err != nil {
				_ = cmd.Process.Kill()
				t.Fatal(err)
			}
			_ = conn.Close()
		}
		if code := ends(t, cmd); code != 10 || !later && strings.Count(said.String(), "Error: ") != 1 {
			t.Errorf("later %v: %v, want exit 10\n%s", later, cmd.ProcessState, &said)
		}
		_ = errR.Close()
	}
}

// A stdout that takes nothing any more, with somebody who still holds it: serve cannot write
// its last lines, and says so with the exit code.
func TestServeStdoutBlocked(t *testing.T) {
	r, w := pipe(t)
	var said bytes.Buffer
	cmd := serveDrive(w, &said)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	address := listening(t, r)
	fill(t, w)
	// An answer says that serve has the connection, and so a line for stdout.
	ip, port, _ := strings.Cut(address, ":")
	if output, code := run(t, "read", "--ip", ip, "--port", port, "--area", "DB", "--db", "20", "--offset", "10", "--size", "4", "--strict-read"); code != 0 || !strings.Contains(output, "success") {
		t.Errorf("read: exit %d\n%s", code, output)
	}
	if err := askToEnd(cmd); err != nil {
		t.Fatal(err)
	}
	if code := ends(t, cmd); code != 10 || !strings.Contains(said.String(), "stdout does not take the last lines") {
		t.Errorf("%v, want exit 10\n%s", cmd.ProcessState, &said)
	}
}

// A stderr that takes nothing from the start on holds up neither the listener nor the end.
func TestServeStderrBlocked(t *testing.T) {
	r, w := pipe(t)
	_, errW := pipe(t)
	fill(t, errW)
	cmd := serveDrive(w, errW)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	address := listening(t, r)
	conn, err := net.Dial("tcp", address)
	if err != nil {
		t.Error(err)
	} else {
		_ = conn.Close()
	}
	if err := askToEnd(cmd); err != nil {
		t.Fatal(err)
	}
	if code := ends(t, cmd); code != 0 {
		t.Errorf("%v, want exit 0", cmd.ProcessState)
	}
}

// A signal while serve still reads the project: it ends with 0 and never listens.
func TestServeSignalBeforeListening(t *testing.T) {
	// Large enough to be read for much longer than the process needs to take a signal.
	var source strings.Builder
	comment := strings.Repeat("-", 120)
	for i := range 3500 {
		fmt.Fprintf(&source, "DATA_BLOCK \"B%d\"\n{ S7_Optimized_Access := 'FALSE' }\nVAR\n", i)
		for m := range 120 {
			fmt.Fprintf(&source, "  Member%d : Real := 1.5; // %s\n", m, comment)
		}
		source.WriteString("END_VAR\nEND_DATA_BLOCK\n")
	}
	dir := t.TempDir()
	file, manifest := filepath.Join(dir, "Large.db"), filepath.Join(dir, "manifest.json")
	for to, text := range map[string]string{file: source.String(), manifest: `{"format": "s7-manifest/1", "source": "a test", "family": "S7-1500", "blocks": {"B0": {"number": 1}}}`} {
		if err := os.WriteFile(to, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Before the process has its handler a signal ends it. Only then the test waits longer.
	for wait := 50 * time.Millisecond; ; wait *= 2 {
		var out, stderr bytes.Buffer
		cmd := endable(exec.Command(os.Getenv("S7COMMCTL_E2E_BIN"), "serve", "--project", file, "--manifest", manifest, "--listen", "127.0.0.1:0"))
		cmd.Stdout, cmd.Stderr = &out, &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(wait)
		if err := askToEnd(cmd); err != nil {
			t.Fatalf("%v\n%s", err, &stderr)
		}
		_ = cmd.Wait()
		if endedBySystem(cmd) && wait < 2*time.Second {
			continue
		}
		if cmd.ProcessState.ExitCode() != 0 || out.Len() > 0 {
			t.Errorf("%v\n%s\n%.500s", cmd.ProcessState, &out, &stderr)
		}
		return
	}
}

// A stdout that nobody reads any more holds pcap-decode, and a signal alone does not change that.
// A second one ends it, with 130.
func TestSecondSignalEndsWhatHangs(t *testing.T) {
	// A capture with more lines of output than a pipe takes. Each is the same frame without data.
	capture := []byte{0xD4, 0xC3, 0xB2, 0xA1, 2, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xFF, 0xFF, 0, 0, 1, 0, 0, 0}
	tpkt := []byte{3, 0, 0, 7, 2, 0xF0, 0x80}
	packet := slices.Concat(
		make([]byte, 12), []byte{8, 0}, // Ethernet
		[]byte{0x45, 0, 0, byte(40 + len(tpkt)), 0, 0, 0, 0, 64, 6, 0, 0, 10, 0, 0, 1, 10, 0, 0, 2},
		[]byte{0xC3, 0x50, 0, 102, 0, 0, 0, 0, 0, 0, 0, 0, 0x50, 0x10, 0, 0, 0, 0, 0, 0}, tpkt)
	size := byte(len(packet))
	for range 20000 {
		capture = append(append(capture, 0, 0, 0, 0, 0, 0, 0, 0, size, 0, 0, 0, size, 0, 0, 0), packet...)
	}
	file := filepath.Join(t.TempDir(), "long.pcap")
	if err := os.WriteFile(file, capture, 0o600); err != nil {
		t.Fatal(err)
	}
	r, w := pipe(t)
	var stderr bytes.Buffer
	cmd := endable(exec.Command(os.Getenv("S7COMMCTL_E2E_BIN"), "pcap-decode", "--file", file))
	cmd.Stdout, cmd.Stderr = w, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Read(make([]byte, 1)); err != nil { // it is at work now, and nobody reads on
		t.Error(err)
	}
	if code := askAgainUntilItEnds(t, cmd); code != 130 || strings.TrimSpace(stderr.String()) != "Error: ended by a second signal" {
		t.Errorf("exit %d, want 130\n%s", code, &stderr)
	}
}

// When stdout and stderr take nothing, the end of serve takes longer than the second after which
// another signal ends other commands. serve keeps its own end, and its exit code.
func TestServeIsNotEndedByASecondSignal(t *testing.T) {
	r, w := pipe(t)
	_, errW := pipe(t)
	cmd := serveDrive(w, errW)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	address := listening(t, r)
	fill(t, w)
	fill(t, errW)
	conn, err := net.Dial("tcp", address) // which makes a line
	if err != nil {
		t.Error(err)
	} else {
		_ = conn.Close()
	}
	start := time.Now()
	if code := askAgainUntilItEnds(t, cmd); code != 10 {
		t.Errorf("%v, want exit 10", cmd.ProcessState)
	}
	t.Logf("it ended after %v", time.Since(start)) // with less than a second it would be no test
}

// A write that the PLC has confirmed, and a stdout that takes nothing: the second signal ends it,
// and the error says that the value was written.
func TestSecondSignalAfterAWrite(t *testing.T) {
	r, w := pipe(t)
	var said bytes.Buffer
	plc := serveDrive(w, &said)
	if err := plc.Start(); err != nil {
		t.Fatal(err)
	}
	ip, port, _ := strings.Cut(listening(t, r), ":")
	_, full := pipe(t)
	fill(t, full)
	// Nothing tells when the write is done. When a signal came before that, the test waits longer.
	for wait := 200 * time.Millisecond; ; wait *= 2 {
		var stderr bytes.Buffer
		cmd := endable(exec.Command(os.Getenv("S7COMMCTL_E2E_BIN"), "write", "--dangerous", "--force", "--ip", ip, "--port", port, "--area", "DB", "--db", "20", "--offset", "0", "--value", "00000001", "--timeout", "60000"))
		cmd.Stdout, cmd.Stderr = full, &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(wait)
		code := askAgainUntilItEnds(t, cmd)
		if early := endedBySystem(cmd) || strings.Contains(stderr.String(), " failed: "); early && wait < 20*time.Second {
			continue
		}
		if code != 130 || strings.TrimSpace(stderr.String()) != "Error: ended by a second signal; the value was written" {
			t.Errorf("exit %d, want 130\n%s", code, &stderr)
		}
		break
	}
	if err := askToEnd(plc); err != nil {
		t.Fatal(err)
	}
	if code := ends(t, plc); code != 0 {
		t.Errorf("serve: %v\n%s", plc.ProcessState, &said)
	}
}

// The code of generate go writes to a simulated S7-300, which tells the length of a data
// block. That is no evidence about a real one.
func TestServeGeneratedWrite(t *testing.T) {
	const dir = "testdata/drive"
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(manifest, bytes.Replace(b, []byte("S7-1500"), []byte("S7-300"), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	r, w := pipe(t)
	var stderr bytes.Buffer
	cmd := endable(exec.Command(os.Getenv("S7COMMCTL_E2E_BIN"), "serve", "--project", filepath.Join(dir, "Drive.xml"), "--manifest", manifest, "--listen", "127.0.0.1:0"))
	cmd.Stdout, cmd.Stderr = w, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	address := listening(t, r)
	out, err := exec.Command("go", "run", "./"+dir+"/watch", "-write", address).CombinedOutput()
	if want := "write of the generated code: acknowledged, setpoint 1\n"; err != nil || string(out) != want {
		t.Errorf("the program: %v\n%s\nwant\n%s", err, out, want)
	}
	if err := askToEnd(cmd); err != nil {
		t.Fatal(err)
	}
	if code := ends(t, cmd); code != 0 {
		t.Errorf("%v\n%s", cmd.ProcessState, &stderr)
	}
}

// A password in the proxy, here from the environment, is in no output.
func TestProxyPasswordIsNotPrinted(t *testing.T) {
	env := []string{"S7COMMCTL_PROXY=socks5://user:secret@127.0.0.1:9"}
	for _, args := range [][]string{
		{"compare", "marker", "testdata/drive/Drive.xml", "--manifest", "testdata/drive/manifest.json", "--ip", "127.0.0.1", "--format", "json"},
		{"write", "--dangerous", "--force", "--value", "01", "--ip", "127.0.0.1"}, {"read", "--ip", "127.0.0.1"}, {"discover", "--cidr", "192.0.2.0/30"},
		{"read", "--help"}, {"compare", "marker", "--help"}, {"discover", "--help"},
	} {
		output, code := runEnv(t, env, args...)
		want := 2
		if args[len(args)-1] == "--help" {
			want = 0
		}
		if code != want || strings.Contains(output, "secret") {
			t.Errorf("%v: exit %d\n%s", args, code, output)
		}
	}
}

// wantScript runs the script of EXAMPLES.md. What comes after it, which starts the programs that
// write, runs only when the comparison ends with 0, and otherwise the script ends with its code.
func wantScript(t *testing.T, script string, want int) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	_, err2 := exec.LookPath("jq")
	if err := errors.Join(err, err2); runtime.GOOS == "windows" || err != nil {
		t.Logf("the script was not run: %v", err)
		return
	}
	script = `s7commctl() { "$S7COMMCTL_E2E_BIN" "$@"; }` + "\n" + script + "\necho PROGRAMS THAT WRITE\n"
	for _, options := range []string{"-c", "-ec"} { // a CI job often has -e
		cmd := exec.Command(bash, options, script)
		cmd.Dir = t.TempDir() // for marker.json
		bin, err := filepath.Abs(os.Getenv("S7COMMCTL_E2E_BIN"))
		if err != nil {
			t.Fatal(err)
		}
		cmd.Env = append(os.Environ(), "S7COMMCTL_E2E_BIN="+bin)
		output, _ := cmd.CombinedOutput()
		if code, goesOn := cmd.ProcessState.ExitCode(), strings.Contains(string(output), "PROGRAMS THAT WRITE"); code != want || goesOn != (want == 0) || !strings.Contains(string(output), "Drive\t") {
			t.Errorf("bash %s: exit %d, want %d, goes on %v\n%s", options, code, want, goesOn, output)
		}
	}
}

// A download that keeps the old marker, and one that does not: compare marker finds the first
// one, and is content with the second. The controller is a simulated S7-300, which tells the
// length, and then an S7-1500, which does not. The command is the one of EXAMPLES.md, and the
// environment can name an area for other commands.
func TestCompareMarker(t *testing.T) {
	const dir = "testdata/drive"
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	temp := t.TempDir()
	write := func(name, text string) string {
		name = filepath.Join(temp, name)
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	s71500 := filepath.Join(dir, "manifest.json")
	s7300 := write("s7300.json", strings.Replace(read("manifest.json"), "S7-1500", "S7-300", 1))

	// In the project nobody may write Enable any more. The layout is the same, and so are the
	// start values of the marker: that is what a download leaves that keeps them.
	const enable = `<Member Name="Enable" Datatype="Bool" />`
	changed := strings.Replace(read("Drive.xml"), enable, strings.TrimSuffix(enable, " />")+
		`><AttributeList><BooleanAttribute Name="ExternalWritable" SystemDefined="true">false</BooleanAttribute></AttributeList></Member>`, 1)
	kept := write("kept.xml", changed)
	words := func(export string) (w []string) {
		output, code := run(t, "generate", "marker", export, "--manifest", s7300, "--block", "Drive")
		if code != 0 {
			t.Fatalf("marker: exit %d\n%s", code, output)
		}
		for _, f := range strings.Fields(output) {
			if strings.HasPrefix(f, "16#") {
				w = append(w, f)
			}
		}
		return w
	}
	before, now := words(filepath.Join(dir, "Drive.xml")), words(kept)
	if len(before) != 5 || len(now) != 5 || before[1] == now[1] {
		t.Fatalf("%q, %q", before, now)
	}
	for i := range before {
		changed = strings.Replace(changed, before[i], now[i], 1)
	}
	project := write("new.xml", changed)

	examples, err := os.ReadFile("../EXAMPLES.md")
	if err != nil {
		t.Fatal(err)
	}
	_, command, _ := strings.Cut(string(examples), "### After a download: is the new marker in the controller?")
	_, command, _ = strings.Cut(command, "   s7commctl ")
	command, _, _ = strings.Cut(command, "\n")
	_, script, _ := strings.Cut(string(examples), "\n```bash\ncode=0\n")
	script, _, _ = strings.Cut("code=0\n"+script, "\n```\n")
	if !strings.Contains(script, "s7commctl compare marker ./export --manifest plant.json --ip 192.168.0.1 ") {
		t.Fatalf("the script of EXAMPLES.md: %q", script)
	}
	if command != "compare marker ./export --manifest plant.json --ip 192.168.0.1 --rack 0 --slot 1" {
		t.Fatalf("the first command of EXAMPLES.md after a download: %q", command)
	}

	for _, test := range []struct {
		name, controller, manifest string
		exit                       int
		want                       []string
	}{
		{"the old marker", kept, s7300, 1, []string{"Drive (DB20): mismatch. ", "in the project:    " + strings.Join(now, " ") + "\n", "in the controller: " + strings.Join(before, " ") + "\n"}},
		{"the new marker", project, s7300, 0, []string{"Drive (DB20): equal\n", "This does not replace the check before each write"}},
		{"the old marker, and no length", kept, s71500, 1, []string{"Drive (DB20): mismatch. "}},
		{"the new marker, and no length", project, s71500, 1, []string{"Drive (DB20): insufficient evidence. The marker is equal, and the length is not known.", "This is no sign of an old project"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			r, w := pipe(t)
			var stderr bytes.Buffer
			cmd := endable(exec.Command(os.Getenv("S7COMMCTL_E2E_BIN"), "serve", "--project", test.controller, "--manifest", test.manifest, "--listen", "127.0.0.1:0"))
			cmd.Stdout, cmd.Stderr = w, &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			_, port, _ := strings.Cut(listening(t, r), ":")
			args := strings.Fields(command)
			for i, a := range args {
				switch a {
				case "./export":
					args[i] = project
				case "plant.json":
					args[i] = s7300
				case "192.168.0.1":
					args[i] = "127.0.0.1"
				}
			}
			output, code := runEnv(t, []string{"S7COMMCTL_AREA=M"}, append(args, "--port", port)...)
			if code != test.exit {
				t.Errorf("exit %d, want %d", code, test.exit)
			}
			for _, want := range test.want {
				if !strings.Contains(output, want) {
					t.Errorf("no %q in\n%s", want, output)
				}
			}
			if t.Failed() || testing.Verbose() {
				t.Log(output)
			}
			wantScript(t, strings.NewReplacer("./export", "'"+project+"'", "plant.json", "'"+s7300+"'", "192.168.0.1", "127.0.0.1 --port "+port).Replace(script), test.exit)
			if err := askToEnd(cmd); err != nil {
				t.Fatal(err)
			}
			if code := ends(t, cmd); code != 0 {
				t.Errorf("%v\n%s", cmd.ProcessState, &stderr)
			}
		})
	}
}

// The script for a CI job in EXAMPLES.md, as it is there, with the options that a CI system
// gives to bash. "go" is one of the test, which reads from the address that the script gives it.
// However the script ends, no serve is left.
func TestServeScriptForCI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script is for a shell of Linux or macOS: README.md says what ends serve on Windows")
	}
	text, err := os.ReadFile("../EXAMPLES.md")
	if err != nil {
		t.Fatal(err)
	}
	_, script, _ := strings.Cut(string(text), "In a CI job on Linux or macOS, ")
	_, script, _ = strings.Cut(script, "```bash\n")
	script, _, ok := strings.Cut(script, "```\n")
	if !ok || !strings.Contains(script, "s7commctl serve ") {
		t.Fatalf("no script:\n%s", script)
	}
	bin, err := filepath.Abs(os.Getenv("S7COMMCTL_E2E_BIN"))
	if err != nil {
		t.Fatal(err)
	}
	const (
		good    = "s7commctl read --ip 127.0.0.1 --port \"${S7_ADDRESS##*:}\" --area DB --db 20 --size 4 --strict-read"
		failing = "exit 7"
		lasting = "while [ -e tested ]; do sleep 0.1; done"
	)
	for _, c := range []struct {
		name, options, tests string
		refused              bool
		code                 int // of the script; -1 is the signal that it gets
	}{
		{"good", "-c", good, false, 0},
		{"good, -e", "-ec", good, false, 0},
		{"refused", "-c", good, true, 1},
		{"refused, -e", "-ec", good, true, 1},
		{"failing", "-c", failing, false, 7},
		{"failing, -e", "-ec", failing, false, 7},
		{"failing, -e and pipefail", "-eo pipefail -c", failing, false, 7},
		{"SIGTERM", "-c", lasting, false, -1},
		{"SIGTERM, -e", "-ec", lasting, false, -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			project, err := os.ReadFile("testdata/drive/Drive.xml")
			if err != nil {
				t.Fatal(err)
			}
			if c.refused {
				project = project[:len(project)/2]
			}
			if err := os.Mkdir(filepath.Join(dir, "export"), 0o700); err != nil {
				t.Fatal(err)
			}
			files := map[string][]byte{"export/Drive.xml": project,
				"serve.jsonl": []byte(`{"event":"Listening","address":"127.0.0.1:1"}` + "\n"), // of an earlier run
				"go":          []byte("#!/bin/sh\necho \"$S7_ADDRESS\" > address && mv address tested\n" + c.tests + "\n")}
			for to, from := range map[string]string{"plant.json": "manifest.json", "scenario.json": "scenario.json"} {
				if files[to], err = os.ReadFile(filepath.Join("testdata/drive", from)); err != nil {
					t.Fatal(err)
				}
			}
			for to, b := range files {
				if err := os.WriteFile(filepath.Join(dir, to), b, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(bin, filepath.Join(dir, "s7commctl")); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			cmd := exec.Command("bash", append(strings.Fields(c.options), script)...)
			cmd.Dir, cmd.Env = dir, append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			cmd.Stdout, cmd.Stderr, cmd.WaitDelay = &out, &out, 20*time.Second
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			tested := filepath.Join(dir, "tested")
			if c.code == -1 {
				for end := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
					if _, err := os.Stat(tested); err == nil {
						break
					} else if time.Now().After(end) {
						_ = cmd.Process.Kill()
						t.Fatal("the tests did not begin")
					}
				}
				if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			}
			if c.code != -1 {
				_ = cmd.Wait()
			}
			address, _ := os.ReadFile(tested)
			if c.code == -1 {
				_ = os.Remove(tested) // which ends the tests of the script
				_ = cmd.Wait()
			}
			if code := cmd.ProcessState.ExitCode(); code != c.code {
				t.Errorf("exit %d, want %d\n%s", code, c.code, &out)
			}
			if (len(address) > 0) == c.refused || strings.Contains(out.String(), "the simulated controller did not start\n") != c.refused {
				t.Errorf("tested at %q\n%s", address, &out)
			}
			if c.refused {
				return
			}
			// After a signal the script does not wait for serve.
			for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				conn, err := net.Dial("tcp", strings.TrimSpace(string(address)))
				if err != nil {
					break
				}
				_ = conn.Close()
				if c.code != -1 || time.Now().After(end) {
					t.Fatal("serve still runs")
				}
			}
		})
	}
}

// An error is printed once, and the name of a file in it does nothing to the terminal.
func TestErrorIsOneCleanLine(t *testing.T) {
	const name = "x\x1b]0;own\x07.xml"
	for _, args := range [][]string{{"project", "inspect", name}, {"serve", "--project", name}, {"no" + name}} {
		output, code := run(t, args...)
		if code == 0 || strings.ContainsAny(output, "\x1b\x07") || strings.Count(output, "\n") != 1 || !strings.HasPrefix(output, "Error: ") || !strings.Contains(output, `\x1b]0;own\`) {
			t.Errorf("%q: exit %d, %q", args, code, output)
		}
	}
}
