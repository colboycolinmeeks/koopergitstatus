// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package app is the kgs command line: it reads the flags, then either
// prints the status (-p, -json) or starts the interactive screen.
package app

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/colboycolinmeeks/koopergitstatus/internal/terminal"
	"github.com/colboycolinmeeks/koopergitstatus/internal/ui"
	"github.com/colboycolinmeeks/koopergitstatus/internal/version"
)

// Exit codes.
const (
	exitOK    = 0
	exitError = 1 // the directory can't be used, or the run failed
	exitUsage = 2 // bad flags or arguments
)

// Run is the whole program apart from the process exit, so tests can call
// it with their own arguments and output. It returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	// Used by the Makefile, so not listed in the help.
	if len(args) > 0 {
		switch args[0] {
		case "--release-notes", "-release-notes": // kgs --release-notes [VERSION]
			v := ""
			if len(args) > 1 {
				v = args[1]
			}
			notes, err := version.ReleaseNotesMarkdown(v)
			if err != nil {
				fmt.Fprintln(stderr, "kgs:", err)
				return exitError
			}
			fmt.Fprint(stdout, notes)
			return exitOK
		case "--changelog", "-changelog":
			fmt.Fprint(stdout, version.ChangelogMarkdown())
			return exitOK
		}
	}

	fs := flag.NewFlagSet("kgs", flag.ContinueOnError)
	fs.SetOutput(stderr)
	showHidden := fs.Bool("a", false, "include hidden folders (names starting with '.')")
	printOnly := fs.Bool("p", false, "print the status table and exit (no interactive UI)")
	jsonOut := fs.Bool("json", false, "print the status as JSON and exit (no interactive UI)")
	depth := fs.Int("depth", 1, "how many levels of folders to look in for repositories")
	showVersion := fs.Bool("version", false, "print the version, release and build information and exit")
	themeName := fs.String("theme", envOr("KOOPERGITSTATUS_THEME", ui.DefaultTheme),
		"colour theme: "+strings.Join(ui.ThemeNames(), " or ")+" (default from $KOOPERGITSTATUS_THEME)")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), `%s %s — the git status of every repository in a folder

Usage: kgs [flags] [directory]

Shows the git status of every folder directly inside directory
(default: the current directory).

Keys: ↑/↓ or j/k move · enter open a shell there · t open a new terminal
      window there · ←/→ up a level / into a folder · / search by name
      ctrl+\ menu of every action · b see and check out branches
      f cycle filter · S cycle sort · F fetch · ctrl+f fetch all
      a toggle hidden · c switch colours · r refresh · q quit
      w what's new · ? help

Set %s to choose the terminal opened by 't'.
Flags may be written with one dash or two (-version or --version).

Flags:
`, version.AppName, version.String(), terminal.Env)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage // the flag package has already printed the error and usage
	}

	fail := func(code int, err error) int {
		fmt.Fprintln(stderr, "kgs:", err)
		return code
	}

	if *showVersion {
		fmt.Fprintln(stdout, strings.Join(version.Report(false), "\n"))
		return exitOK
	}
	if fs.NArg() > 1 {
		fs.Usage()
		return exitUsage
	}
	if *depth < 1 {
		return fail(exitUsage, fmt.Errorf("-depth must be 1 or more, not %d", *depth))
	}
	// Checked before -p as well, so a mistyped theme is never silently ignored.
	theme, err := ui.LookupTheme(*themeName)
	if err != nil {
		return fail(exitUsage, err)
	}

	root := "."
	if fs.NArg() == 1 {
		root = fs.Arg(0)
	}
	root, err = filepath.Abs(root)
	if err == nil {
		var info os.FileInfo
		if info, err = os.Stat(root); err == nil && !info.IsDir() {
			err = fmt.Errorf("%s is not a directory", root)
		}
	}
	if err != nil {
		return fail(exitError, err)
	}

	if *printOnly || *jsonOut {
		folders, err := collect(root, *showHidden, *depth)
		if err == nil {
			if *jsonOut {
				err = writeJSON(stdout, folders)
			} else {
				err = writeTable(stdout, folders)
			}
		}
		if err != nil {
			return fail(exitError, err)
		}
		return exitOK
	}

	p := tea.NewProgram(ui.New(root, *showHidden, *depth, theme), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		return fail(exitError, err)
	}
	return exitOK
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
