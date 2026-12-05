// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// Text that comes from repositories (folder names, commit subjects, file
// paths, git's messages) must never reach the terminal as control
// characters in the interactive view. The -p table and the shell banner
// have their own tests in internal/app and internal/terminal.
func TestNoControlCharsFromRepos(t *testing.T) {
	const evil = "x\x1b]0;PWNED\x07y\x1b]52;c;ZXZpbA==\x07"
	folders := []Folder{
		{Name: "repo" + evil, Path: "/x/repo" + evil, IsRepo: true, Loaded: true, Status: RepoStatus{
			Branch: "main", OID: "abc", LastCommit: "abc1234 subject" + evil,
			Untracked: 1, Files: []FileChange{{Code: "??", Path: "file" + evil}}}},
		{Name: "broken", Path: "/x/broken", IsRepo: true, Loaded: true, Err: "git says" + evil},
	}
	check := func(where, out string) {
		t.Helper()
		for _, bad := range []string{"\x1b]", "\x07"} {
			if strings.Contains(out, bad) {
				t.Errorf("%s: output contains %q", where, bad)
			}
		}
	}

	var m tea.Model = newModel("/x"+evil, false, blueTheme())
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m, _ = m.Update(foldersMsg{gen: m.(model).gen, folders: folders})
	check("view, first row selected", m.View())
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	check("view, error row selected", m.View())
}
