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
	"strings"
	"testing"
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
		{"read", "--strict-read"}, {"compare", "marker", driveExport, "--manifest", driveManifest},
	} {
		t.Run(strings.Join(command[:min(len(command), 3)], " "), func(t *testing.T) {
			p := newFakePLC(t)
			p.upload = [][]byte{{1}}
			p.onRequest, p.hangUpAt = func(int) bool { return true }, 2 // after the setup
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
	for _, err := range []error{&cotp.DisconnectError{}, io.EOF, io.ErrUnexpectedEOF, client.ErrNotConnected} {
		if got := exitCode(ExitRuntime(fmt.Errorf("x: %w", err))); got != 4 {
			t.Errorf("%v: exit %d", err, got)
		}
	}
	if got := exitCode(ExitRuntime(errors.Join(io.EOF, client.ErrProtocolFailure))); got != 6 {
		t.Errorf("a protocol failure: exit %d", got)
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
		if err == nil {
			err = self.Signal(os.Interrupt)
		}
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(300 * time.Millisecond)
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
