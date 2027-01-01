// SPDX-License-Identifier: MIT

//go:build e2e && !windows

package e2e

import (
	"os/exec"
	"syscall"
)

// endable prepares cmd for [askToEnd].
func endable(cmd *exec.Cmd) *exec.Cmd { return cmd }

// askToEnd asks the process to end, as a service manager or a container does.
func askToEnd(cmd *exec.Cmd) error { return cmd.Process.Signal(syscall.SIGTERM) }

// endedBySystem reports whether the process ended since it had no handler yet.
func endedBySystem(cmd *exec.Cmd) bool { return cmd.ProcessState.ExitCode() == -1 }
