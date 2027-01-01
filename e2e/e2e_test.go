// SPDX-License-Identifier: MIT

//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
// that reads it, and the end by a signal.
func TestServe(t *testing.T) {
	const dir = "testdata/drive"
	from := []string{"serve", "--project", filepath.Join(dir, "Drive.xml"), "--manifest", filepath.Join(dir, "manifest.json")}
	cmd := exec.Command(os.Getenv("S7COMMCTL_E2E_BIN"), append(from, "--scenario", filepath.Join(dir, "scenario.json"), "--listen", "127.0.0.1:0")...)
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

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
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
