// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package terminal opens a new terminal window, or the user's shell in the
// current terminal, in a given folder.
package terminal

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/colboycolinmeeks/koopergitstatus/internal/textutil"
)

// Environment variable that overrides how a new terminal window is opened.
//
//	macOS:   an application name, e.g. KOOPERGITSTATUS_TERMINAL=iTerm
//	others:  a command line; "{dir}" is replaced by the folder path, e.g.
//	         KOOPERGITSTATUS_TERMINAL="kitty --directory {dir}"
//	         If "{dir}" is absent the command is started inside the folder.
//	         That is the safer choice on Windows, where a program that parses
//	         its own command line (cmd.exe, wt.exe) may treat characters in a
//	         folder name as operators.
const Env = "KOOPERGITSTATUS_TERMINAL"

// OpenWindow opens a new terminal window whose working directory is
// dir. It returns as soon as the terminal has been launched.
func OpenWindow(dir string) error {
	if custom := strings.TrimSpace(os.Getenv(Env)); custom != "" && runtime.GOOS != "darwin" {
		return startDetached(dir, expandTemplate(custom, dir))
	}
	switch runtime.GOOS {
	case "darwin":
		return startDetached(dir, []string{"open", "-a", macTerminalApp(), dir})
	case "windows":
		return openWindowsTerminal(dir)
	default:
		return openUnixTerminal(dir)
	}
}

// macTerminalApp picks the app to open: the override, else the terminal we
// are running in, else Terminal.app.
func macTerminalApp() string {
	if app := strings.TrimSpace(os.Getenv(Env)); app != "" {
		return app
	}
	switch os.Getenv("TERM_PROGRAM") {
	case "iTerm.app":
		return "iTerm"
	case "ghostty":
		return "Ghostty"
	case "WezTerm":
		return "WezTerm"
	case "WarpTerminal":
		return "Warp"
	}
	return "Terminal"
}

func openWindowsTerminal(dir string) error {
	_, err := exec.LookPath("wt.exe")
	return startDetached(dir, windowsTerminalCommand(err == nil))
}

// windowsTerminalCommand returns the command that opens a new console
// window. It takes no folder on purpose: startDetached runs it in the
// folder, and both commands open their window in their current directory.
//
// The folder must never be on these command lines. cmd.exe treats & | < >
// and ^ as operators and wt.exe splits its command line at ';', and neither
// follows the quoting rules Go uses for arguments. A folder named "x&calc"
// or "x;calc" would otherwise run calc.
func windowsTerminalCommand(haveWindowsTerminal bool) []string {
	if haveWindowsTerminal {
		return []string{"wt.exe", "-d", "."}
	}
	// `start` is a cmd built-in; the empty string is the window title.
	return []string{"cmd", "/c", "start", "", "cmd"}
}

// openUnixTerminal tries the common Linux/BSD terminals in turn.
func openUnixTerminal(dir string) error {
	candidates := [][]string{
		{"x-terminal-emulator"},
		{"gnome-terminal", "--working-directory={dir}"},
		{"konsole", "--workdir", "{dir}"},
		{"xfce4-terminal", "--working-directory={dir}"},
		{"kitty", "--directory", "{dir}"},
		{"alacritty", "--working-directory", "{dir}"},
		{"wezterm", "start", "--cwd", "{dir}"},
		{"foot", "--working-directory={dir}"},
		{"xterm"},
	}
	for _, c := range candidates {
		if _, err := exec.LookPath(c[0]); err == nil {
			args := make([]string, len(c))
			for i, a := range c {
				args[i] = strings.ReplaceAll(a, "{dir}", dir)
			}
			return startDetached(dir, args)
		}
	}
	return fmt.Errorf("no terminal emulator found; set %s", Env)
}

func expandTemplate(tmpl, dir string) []string {
	fields := strings.Fields(tmpl)
	for i, f := range fields {
		fields[i] = strings.ReplaceAll(f, "{dir}", dir)
	}
	return fields
}

// startDetached launches args inside dir without waiting for it to exit.
func startDetached(dir string, args []string) error {
	if len(args) == 0 {
		return errors.New("empty terminal command")
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap the child; we don't care how it exits
	return nil
}

// userShell returns the command for the user's interactive shell.
func userShell() []string {
	if runtime.GOOS == "windows" {
		if _, err := exec.LookPath("pwsh.exe"); err == nil {
			return []string{"pwsh.exe", "-NoLogo"}
		}
		if c := os.Getenv("COMSPEC"); c != "" {
			return []string{c}
		}
		return []string{"cmd.exe"}
	}
	if s := os.Getenv("SHELL"); s != "" {
		return []string{s}
	}
	return []string{"/bin/sh"}
}

// ShellCommand runs the user's shell inside Dir, in the current terminal.
// It implements tea.ExecCommand so Bubble Tea can hand over the terminal and
// take it back when the shell exits.
type ShellCommand struct {
	Dir            string // the folder to start the shell in
	stdin          io.Reader
	stdout, stderr io.Writer
}

func (s *ShellCommand) SetStdin(r io.Reader)  { s.stdin = r }
func (s *ShellCommand) SetStdout(w io.Writer) { s.stdout = w }
func (s *ShellCommand) SetStderr(w io.Writer) { s.stderr = w }

func (s *ShellCommand) Run() error {
	args := userShell()
	fmt.Fprintf(s.stdout, "\n  Opening a shell in %s\n  Type 'exit' to return to Kooper Git Status.\n\n", textutil.Clean(s.Dir))
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = s.Dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.stdin, s.stdout, s.stderr
	cmd.Env = append(os.Environ(), "KOOPERGITSTATUS_SUBSHELL=1")
	return cmd.Run()
}
