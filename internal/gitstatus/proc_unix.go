// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build unix

package gitstatus

import (
	"os/exec"
	"syscall"
)

// detachFromTerminal starts cmd in a new session, which has no controlling
// terminal, so neither it nor anything it starts can open /dev/tty.
func detachFromTerminal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
