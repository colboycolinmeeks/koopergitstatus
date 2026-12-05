// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package terminal

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

// Regression test: the Windows terminal commands used to include the folder
// path, which cmd.exe and wt.exe parse themselves, so a folder named
// "x&calc" could run a command. They must not depend on the folder at all;
// the folder is given as the working directory instead.
func TestWindowsTerminalCommandHasNoPath(t *testing.T) {
	cases := map[bool][]string{
		true:  {"wt.exe", "-d", "."},
		false: {"cmd", "/c", "start", "", "cmd"},
	}
	for haveWT, want := range cases {
		got := windowsTerminalCommand(haveWT)
		if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
			t.Errorf("windowsTerminalCommand(%v) = %q, want %q", haveWT, got, want)
		}
	}
}

// Folder names come from the disk, so the banner printed before the shell
// starts must not pass control characters to the terminal.
func TestShellBannerIsClean(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs /bin/true as the shell")
	}
	const evil = "x\x1b]0;PWNED\x07y"
	var out bytes.Buffer
	sc := &ShellCommand{Dir: t.TempDir() + "/" + evil}
	sc.SetStdout(&out)
	t.Setenv("SHELL", "/bin/true") // exits at once; we only want the banner
	_ = sc.Run()
	if s := out.String(); !strings.Contains(s, "Opening a shell in") || strings.ContainsAny(s, "\x1b\x07") {
		t.Errorf("banner %q", s)
	}
}
