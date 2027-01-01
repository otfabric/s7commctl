// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/otfabric/go-cotp"
	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/wire"
)

func TestExitError_UsageCode(t *testing.T) {
	err := ExitUsage(errors.New("bad input"))
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatal("expected *ExitError")
	}
	if ee.Code != 2 {
		t.Errorf("expected code 2 (usage), got %d", ee.Code)
	}
}

func TestExitError_OperationCode(t *testing.T) {
	err := ExitOperation(errors.New("no valid rack/slot"))
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatal("expected *ExitError")
	}
	if ee.Code != 1 {
		t.Errorf("expected code 1 (operation), got %d", ee.Code)
	}
}

func TestExitError_RuntimeCode(t *testing.T) {
	err := ExitRuntime(errors.New("connect failed"))
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatal("expected *ExitError")
	}
	if ee.Code != 6 {
		t.Errorf("expected code 6 (protocol), got %d", ee.Code)
	}
}

func TestReadCommand_NoIP_ReturnsUsageExit(t *testing.T) {
	rootCmd.SetArgs([]string{"read"})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	err := rootCmd.Execute()
	if err == nil {
		t.Fatal("expected error when running read without IP")
	}
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected *ExitError, got %T: %v", err, err)
	}
	if ee.Code != 2 {
		t.Errorf("expected exit code 2 (usage), got %d", ee.Code)
	}
}

// TestCompareRead_InvalidCandidates_ReturnsUsageExit exercises parseCandidates error path.
func TestCompareRead_InvalidCandidates_ReturnsUsageExit(t *testing.T) {
	rootCmd.SetArgs([]string{"compare", "read", "--ip", "127.0.0.1", "--area", "I", "--offset", "0", "--size", "4", "--candidates", "x/y"})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	err := rootCmd.Execute()
	if err == nil {
		t.Fatal("expected error for invalid candidates")
	}
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected *ExitError: %T %v", err, err)
	}
	if ee.Code != 2 {
		t.Errorf("expected exit code 2 (usage), got %d", ee.Code)
	}
}

func TestClassifiedExitCodes(t *testing.T) {
	refused := &net.OpError{Op: "dial", Err: errors.New("refused")}
	for _, c := range []struct {
		name string
		err  error
		want int
	}{
		{"nil", nil, 0},
		{"cobra", errors.New("unknown flag: --x"), 2},
		{"operation", ExitOperation(errors.New("short read")), 1},
		{"connect", ExitConnect(errors.New("connect failed")), 4},
		{"connect refused", ExitConnect(fmt.Errorf("connect failed: %w", refused)), 4},
		{"connect timeout", ExitConnect(fmt.Errorf("connect failed: %w", context.DeadlineExceeded)), 5},
		{"request timeout", ExitRuntime(fmt.Errorf("identify failed: %w", context.DeadlineExceeded)), 5},
		{"interrupted", ExitRuntime(fmt.Errorf("read failed: %w", context.Canceled)), 130},
		{"not connected", ExitRuntime(client.ErrNotConnected), 4},
		{"protocol", ExitRuntime(client.ErrProtocolFailure), 6},
		{"truncated", ExitRuntime(wire.ErrInvalidDataLength), 6},
		{"request too large", ExitRuntime(client.ErrRequestExceedsPDU), 3},
		{"permission", ExitConnect(fs.ErrPermission), 9},
		{"address rejected", ExitRuntime(fmt.Errorf("write failed: %w", &client.ValidationError{Message: "DB number too large"})), 2},
		{"output file", ExitRuntime(&fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist}), 10},
	} {
		if got := exitCode(c.err); got != c.want {
			t.Errorf("%s: exit %d, want %d", c.name, got, c.want)
		}
	}
	for _, f := range []func(error) error{ExitUsage, ExitOperation, ExitConnect, ExitRuntime} {
		if f(nil) != nil {
			t.Error("nil error must stay nil")
		}
	}
}

// TestReadStatusCode: a failed read's status gives its exit code: the
// connection (4), a timeout (5), and the PLC or the protocol (6) otherwise.
func TestReadStatusCode(t *testing.T) {
	for _, tc := range []struct {
		status client.ReadStatus
		want   int
	}{
		{client.ReadStatusTransportErr, codeTransport},
		{client.ReadStatusTimeout, codeTimeout},
		{client.ReadStatusRejected, codeProtocol},
		{client.ReadStatusProtocolErr, codeProtocol},
		{client.ReadStatusEmptyRead, codeProtocol},
		{client.ReadStatusShortRead, codeProtocol},
		{client.ReadStatusInconclusive, codeProtocol},
	} {
		if got := readStatusCode(tc.status); got != tc.want {
			t.Errorf("readStatusCode(%s) = %d, want %d", tc.status, got, tc.want)
		}
	}
}

// A connection that the PLC ends in place of an answer is a lost one, in every command that has
// one request or needs all of them. A write then also says that its outcome is unknown.
func TestLostConnectionIsTransport(t *testing.T) {
	for _, command := range [][]string{
		{"write", "--dangerous", "--force", "--value", "01"}, {"write", "--dangerous", "--force", "--value", strings.Repeat("01", 500)},
		{"write", "--dangerous", "--force", "--type", "bool", "--bit", "1", "--value", "true"},
		{"diagnostic"}, {"list", "blocks", "--type", "DB"}, {"list", "db"}, {"blocks", "--type", "DB"},
		{"block", "info", "--type", "DB", "--number", "1"}, {"block", "upload", "--type", "DB", "--number", "1"},
		{"identify"}, {"fingerprint"}, {"list", "blocks"}, {"blocks"},
		{"read", "--strict-read"}, {"compare", "marker", driveExport, "--manifest", driveManifest},
	} {
		t.Run(strings.Join(command[:min(len(command), 3)], " "), func(t *testing.T) {
			at := map[string]int{"identify": 3, "fingerprint": 3, "list blocks": 8, "blocks": 8}[strings.Join(command, " ")] // its last
			p := newFakePLC(t)
			p.upload = [][]byte{{1}}
			p.onRequest, p.hangUpAt = func(int) bool { return true }, max(at, 2) // after the setup
			r := runCLI(t, p.args(command...)...)
			want := 4
			if command[0] == "read" {
				want = 1 // it has a result, and that is no success
			}
			if exitCode(r.err) != want {
				t.Errorf("exit %d, want %d: %v", exitCode(r.err), want, r.err)
			}
			if command[0] == "write" && !errors.Is(r.err, client.ErrOutcomeUnknown) {
				t.Errorf("%v", r.err)
			}
		})
	}
	for err, want := range map[error]int{
		&cotp.DisconnectError{}: 4, &cotp.DisconnectError{Cause: io.EOF}: 4, client.ErrNotConnected: 4,
		io.EOF: 6, io.ErrUnexpectedEOF: 6, // of a file
		errors.Join(cotp.ErrDisconnected, client.ErrProtocolFailure): 6,
	} {
		if got := exitCode(ExitRuntime(fmt.Errorf("x: %w", err))); got != want {
			t.Errorf("%v: exit %d, want %d", err, got, want)
		}
	}
}

// The first signal cancels the work. The second one ends the process, but not within a second of
// the first, not when the work is done, and not in a command that ends itself.
func TestSecondSignal(t *testing.T) {
	const far = time.Hour
	t.Cleanup(func() { endsItself.Store(false); signalMeanwhile.Store(nil) })
	for name, test := range map[string]struct {
		signals []time.Duration // after the start
		done    time.Duration   // the work, after the start
		itself  bool
		more    string
		ended   time.Duration // 0 is never
	}{
		"none":                 {nil, time.Minute, false, "", 0},
		"one":                  {[]time.Duration{time.Minute}, far, false, "", 0},
		"two":                  {[]time.Duration{time.Minute, 2 * time.Minute}, far, false, "", 2 * time.Minute},
		"two in write":         {[]time.Duration{time.Minute, 2 * time.Minute}, far, false, "; the value was written", 2 * time.Minute},
		"twice at once":        {[]time.Duration{time.Minute, time.Minute}, far, false, "", time.Minute + sameSignal},
		"twice, and it ends":   {[]time.Duration{time.Minute, time.Minute}, time.Minute + sameSignal/2, false, "", 0},
		"after the work":       {[]time.Duration{2 * time.Minute, 3 * time.Minute}, time.Minute, false, "", 0},
		"one after the work":   {[]time.Duration{time.Minute, 3 * time.Minute}, 2 * time.Minute, false, "", 0},
		"serve ends by itself": {[]time.Duration{time.Minute, 2 * time.Minute, 3 * time.Minute}, far, true, "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				endsItself.Store(test.itself)
				signalMeanwhile.Store(nil)
				if test.more != "" {
					signalMeanwhile.Store(new(strings.TrimPrefix(test.more, "; ")))
				}
				var w work
				start := time.Now()
				var canceled, ended time.Duration
				signals := make(chan os.Signal, 2)
				over := make(chan struct{})
				go func() {
					defer close(over)
					w.watch(signals, func() { canceled = time.Since(start) }, func(err error) {
						ended = time.Since(start)
						if exitCode(err) != 130 || err.Error() != "ended by a second signal"+test.more {
							t.Errorf("exit %d, %v", exitCode(err), err)
						}
					})
				}()
				for _, at := range test.signals {
					time.AfterFunc(at, func() { signals <- os.Interrupt })
				}
				if test.done < far {
					time.AfterFunc(test.done, w.finish)
				}
				time.Sleep(10 * time.Minute)
				synctest.Wait()
				if ended != test.ended || len(test.signals) > 0 && canceled != test.signals[0] {
					t.Errorf("canceled after %v, ended after %v, want %v", canceled, ended, test.ended)
				}
				if len(test.signals) == 0 {
					signals <- os.Interrupt
				}
				if ended == 0 {
					close(signals)
				}
				<-over
			})
		})
	}
}

// What the commands say for a second signal: serve that it ends itself, and write what is known of
// the value at each of its requests, and then that it was written.
func TestSecondSignalInCommands(t *testing.T) {
	reset := func() { endsItself.Store(false); signalMeanwhile.Store(nil) }
	t.Cleanup(reset)
	reset()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	runCLIContext(t, ctx, "serve", "--project", driveExport, "--manifest", driveManifest, "--listen", "127.0.0.1:0").ok(t)
	if !endsItself.Load() {
		t.Error("serve: a second signal would cut off its end")
	}

	const advice = "do not repeat it automatically: read the value back, which shows what it is now, not whether this write was carried out"
	const unknown, unknownPart, written = "the outcome of the write is unknown; " + advice, "the outcome of the write is unknown; the value needs more than one request, and a part of it can be written; " + advice, "the value was written"
	now := func() string {
		if text := signalMeanwhile.Load(); text != nil {
			return *text
		}
		return ""
	}
	for name, test := range map[string]struct {
		args []string
		want []string // at each request, and at the end
	}{
		"raw":    {[]string{"--value", "01"}, []string{"", unknown, written}},
		"bool":   {[]string{"--type", "bool", "--bit", "1", "--value", "true"}, []string{"", unknown, written}},
		"string": {[]string{"--type", "string", "--value", "a"}, []string{"", "", unknown, written}}, // its length is read first
		"long":   {[]string{"--value", strings.Repeat("01", 300)}, []string{"", unknownPart, unknownPart, written}},
	} {
		t.Run(name, func(t *testing.T) {
			reset()
			p := newFakePLC(t)
			p.read = func(byte, int, int, int) fakeReply { return fakeReply{data: []byte{20}} }
			var mu sync.Mutex
			var got []string
			p.onRequest = func(int) bool {
				mu.Lock()
				defer mu.Unlock()
				got = append(got, now())
				return true
			}
			runCLI(t, append(p.args("write", "--dangerous", "--force"), test.args...)...).ok(t)
			mu.Lock()
			defer mu.Unlock()
			if got = append(got, now()); !slices.Equal(got, test.want) {
				t.Errorf("%q, want %q", got, test.want)
			}
		})
	}
}

// execution is execute in a goroutine of its own. exit ends only the goroutine that calls it.
func execution(t *testing.T, args ...string) (signals chan os.Signal, exits chan int) {
	t.Helper()
	resetCommands(context.Background())
	t.Cleanup(func() { resetCommands(context.Background()) })
	rootCmd.SetArgs(args)
	signals, exits = make(chan os.Signal, 2), make(chan int, 2)
	go func() {
		ended := false
		defer func() {
			if !ended {
				exits <- 0 // the end of main
			}
		}()
		execute(signals, func(code int) {
			ended = true
			exits <- code
			runtime.Goexit()
		})
	}()
	return signals, exits
}

func TestExecuteFails(t *testing.T) {
	_, stderr := captureOutput(t, func() {
		if _, exits := execution(t, "read", "--no-such-flag"); <-exits != 2 {
			t.Error("the exit code is not 2")
		}
	})
	if stderr != "Error: unknown flag: --no-such-flag\n" {
		t.Errorf("%q", stderr)
	}
}

// A second signal ends the process, with its error and 130. When the work then ends too, before
// the process is gone, it does not go on to an end of its own with another exit code.
func TestExecuteSecondSignal(t *testing.T) {
	endsItself.Store(false)
	signalMeanwhile.Store(nil)
	packets := make([][]byte, 5000) // more lines than a pipe takes
	for i := range packets {
		packets[i] = buildEtherIPv4TCP(t, "10.0.0.1", "10.0.0.2", 45000, 102, s7ReadRequestFrame(9))
	}
	file := writePCAP(t, packets...)
	_, stderr := captureOutput(t, func() {
		r, w, err := os.Pipe()
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = w.Close() }()
		os.Stdout = w
		signals, exits := execution(t, "pcap-decode", "--file", file)
		if _, err := r.Read(make([]byte, 1)); err != nil { // it is at work, and nobody reads on
			t.Error(err)
		}
		signals <- os.Interrupt
		signals <- os.Interrupt
		if code := <-exits; code != 130 {
			t.Errorf("exit %d", code)
		}
		_ = r.Close() // ends the work
		stacks := make([]byte, 1<<20)
		for { // until it ends again, or waits for nothing that can come
			select {
			case code := <-exits:
				t.Errorf("and then exit %d", code)
				return
			case <-time.After(time.Millisecond):
			}
			for stack := range strings.SplitSeq(string(stacks[:runtime.Stack(stacks, true)]), "\n\n") {
				if strings.Contains(stack, "[select (no cases)") && strings.Contains(stack, "(*work).finish(") {
					return
				}
			}
		}
	})
	if stderr != "Error: ended by a second signal\n" {
		t.Errorf("%q", stderr)
	}
}

// A signal after a command has done its work does not end the process as if it had not. The
// process is this test again. It sends the signal to itself when Execute has returned, and waits
// for what it does. On a slow machine that can be too short to see a failure, and never makes one.
func TestSignalAfterTheWork(t *testing.T) {
	const name = "S7COMMCTL_TEST_SIGNAL_AFTER"
	if os.Getenv(name) != "" {
		rootCmd.SetArgs([]string{"version"})
		Execute()
		self, err := os.FindProcess(os.Getpid())
		for _, wait := range []time.Duration{300 * time.Millisecond, sameSignal} { // and for a second one
			if err == nil {
				err = self.Signal(os.Interrupt)
			}
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(wait)
		}
		return
	}
	if runtime.GOOS == "windows" {
		t.Skip("a process cannot send itself Ctrl-C there")
	}
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-test.run", "^TestSignalAfterTheWork$")
	cmd.Env = append(os.Environ(), name+"=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, output)
	}
}
