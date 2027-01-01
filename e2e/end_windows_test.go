// SPDX-License-Identifier: MIT

//go:build e2e

package e2e

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	attachConsole            = kernel32.NewProc("AttachConsole")
	freeConsole              = kernel32.NewProc("FreeConsole")
	generateConsoleCtrlEvent = kernel32.NewProc("GenerateConsoleCtrlEvent")
	setConsoleCtrlHandler    = kernel32.NewProc("SetConsoleCtrlHandler")
)

const (
	createNewConsole  = 0x10       // a console of its own, with a window
	statusControlExit = 0xC000013A // what Windows ends a process with that has no handler
	ctrlCOf           = "S7COMMCTL_E2E_CTRL_C_OF"
)

func call(p *syscall.LazyProc, args ...uintptr) error {
	if ok, _, err := p.Call(args...); ok == 0 {
		return fmt.Errorf("%s: %w", p.Name, err)
	}
	return nil
}

// TestMain is also the process that presses Ctrl-C: Windows sends it to all processes of a
// console and to no single one, so the sender has to be in the console of the other.
func TestMain(m *testing.M) {
	pid, err := strconv.Atoi(os.Getenv(ctrlCOf))
	if err != nil {
		os.Exit(m.Run())
	}
	_ = call(freeConsole) // fails without one
	for _, err := range []error{
		call(attachConsole, uintptr(pid)),
		call(setConsoleCtrlHandler, 0, 1), // not this process
		call(generateConsoleCtrlEvent, syscall.CTRL_C_EVENT, 0),
	} {
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	time.Sleep(time.Second) // Windows delivers it in its own time
	os.Exit(0)
}

// endable prepares cmd for [askToEnd].
func endable(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	return cmd
}

// askToEnd asks the process to end. Windows has no SIGTERM: this is Ctrl-Break, which is the
// one that a program can send to another.
func askToEnd(cmd *exec.Cmd) error {
	return call(generateConsoleCtrlEvent, syscall.CTRL_BREAK_EVENT, uintptr(cmd.Process.Pid))
}

// endedBySystem reports whether the process ended since it had no handler yet.
func endedBySystem(cmd *exec.Cmd) bool {
	return uint32(cmd.ProcessState.ExitCode()) == statusControlExit
}

// fill writes to a pipe until it takes nothing any more. Windows does one thing at a time with
// an open pipe, whoever has it: while a write of this process waits, a program of Go that gets
// the same pipe does not even start. So the last write is taken back, and the pipe stays full.
func fill(t *testing.T, w *os.File) {
	t.Helper()
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		t.Fatal(err)
	}
	var h syscall.Handle
	if err := syscall.DuplicateHandle(self, syscall.Handle(w.Fd()), self, &h, 0, false, syscall.DUPLICATE_SAME_ACCESS); err != nil {
		t.Fatal(err)
	}
	again := os.NewFile(uintptr(h), "the same pipe")
	var taken atomic.Int64
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		for {
			if _, err := again.Write([]byte{0}); err != nil { // one byte: with more, some room can be left
				return
			}
			taken.Add(1)
		}
	}()
	for before := int64(-1); before != taken.Load(); {
		before = taken.Load()
		time.Sleep(200 * time.Millisecond)
	}
	_ = again.Close() // ends the write too
	<-ended
}

// How serve ends on Windows, by what a person or a program can do there.
func TestServeEndsOnWindows(t *testing.T) {
	// Windows lets a process inherit that it gets no Ctrl-C, and a CI runner can be one.
	if err := call(setConsoleCtrlHandler, 0, 0); err != nil {
		t.Fatal(err)
	}
	taskkill := func(args ...string) func(*exec.Cmd) (string, error) {
		return func(cmd *exec.Cmd) (string, error) {
			out, err := exec.Command("taskkill", append(args, "/PID", strconv.Itoa(cmd.Process.Pid))...).CombinedOutput()
			return string(out), err
		}
	}
	for _, c := range []struct {
		name    string
		flags   uint32
		end     func(*exec.Cmd) (string, error)
		refused bool // and serve goes on
		code    int
	}{
		{"Ctrl-Break", syscall.CREATE_NEW_PROCESS_GROUP, func(cmd *exec.Cmd) (string, error) { return "", askToEnd(cmd) }, false, 0},
		{"Ctrl-C", createNewConsole, func(cmd *exec.Cmd) (string, error) {
			self := exec.Command(os.Args[0])
			self.Env = append(os.Environ(), ctrlCOf+"="+strconv.Itoa(cmd.Process.Pid))
			out, err := self.CombinedOutput()
			return string(out), err
		}, false, 0},
		{"taskkill, with a window", createNewConsole, taskkill(), false, 0},
		{"taskkill, without a window", syscall.CREATE_NEW_PROCESS_GROUP, taskkill(), true, 0},
		{"taskkill /F", syscall.CREATE_NEW_PROCESS_GROUP, taskkill("/F"), false, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, w := pipe(t)
			var stderr bytes.Buffer
			cmd := serveDrive(w, &stderr)
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: c.flags, HideWindow: true}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = cmd.Process.Kill() })
			address := listening(t, r)
			out, err := c.end(cmd)
			t.Logf("%v\n%s", err, out)
			if (err != nil) != c.refused {
				t.Fatal("not what Windows is known to answer")
			}
			if c.refused {
				if output, code := run(t, "serve", "--check", "--listen", address); code != 0 {
					t.Errorf("it does not serve any more: exit %d\n%s", code, output)
				}
				if err := askToEnd(cmd); err != nil {
					t.Fatal(err)
				}
			}
			start := time.Now()
			if code := ends(t, cmd); code != c.code {
				t.Errorf("%v, want exit %d\n%s", cmd.ProcessState, c.code, &stderr)
			}
			t.Logf("%v after %v", cmd.ProcessState, time.Since(start))
			if conn, err := net.Dial("tcp", address); err == nil {
				_ = conn.Close()
				t.Error("something still listens")
			}
			left, err := exec.Command("tasklist", "/NH", "/FI", "PID eq "+strconv.Itoa(cmd.Process.Pid)).CombinedOutput()
			if err != nil || strings.Contains(string(left), "s7commctl") {
				t.Errorf("still there: %v\n%s", err, left)
			}
		})
	}
}
