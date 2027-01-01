// SPDX-License-Identifier: MIT

//go:build e2e && !windows

package e2e

import (
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// endable prepares cmd for [askToEnd].
func endable(cmd *exec.Cmd) *exec.Cmd { return cmd }

// askToEnd asks the process to end, as a service manager or a container does.
func askToEnd(cmd *exec.Cmd) error { return cmd.Process.Signal(syscall.SIGTERM) }

// endedBySystem reports whether the process ended since it had no handler yet.
func endedBySystem(cmd *exec.Cmd) bool { return cmd.ProcessState.ExitCode() == -1 }

// fill writes to a pipe until it takes nothing any more, and then until its reader is closed.
func fill(_ *testing.T, w *os.File) {
	var taken atomic.Int64
	go func() {
		for {
			if _, err := w.Write([]byte{0}); err != nil { // one byte: with more, some room can be left
				return
			}
			taken.Add(1)
		}
	}()
	for before := int64(-1); before != taken.Load(); {
		before = taken.Load()
		time.Sleep(200 * time.Millisecond)
	}
}
