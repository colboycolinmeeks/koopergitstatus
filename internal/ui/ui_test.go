// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// The view must always fill exactly the window, with no line wider than it,
// or the terminal will scroll and the UI will jitter.
func TestViewFitsWindow(t *testing.T) {
	var folders []Folder
	for _, n := range []string{"alpha", "a-very-long-folder-name-that-will-certainly-need-truncating", "plain"} {
		folders = append(folders, Folder{Name: n, Path: "/x/" + n, IsRepo: n != "plain", Loaded: true})
	}
	folders[0].Status = RepoStatus{Branch: "main", Upstream: "origin/main", Ahead: 1, Untracked: 2,
		Files: []FileChange{{Code: "??", Path: "a"}, {Code: "??", Path: "b"}}}

	for _, size := range [][2]int{{80, 24}, {120, 40}, {50, 12}, {200, 8}} {
		for _, name := range ThemeNames() {
			theme, _ := LookupTheme(name)
			var m tea.Model = newModel("/x", false, theme)
			m, _ = m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			mm := m.(model)
			m, _ = m.Update(foldersMsg{gen: mm.gen, folders: folders})
			lines := strings.Split(m.View(), "\n")
			if len(lines) != size[1] {
				t.Errorf("%dx%d: got %d lines", size[0], size[1], len(lines))
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > size[0] {
					t.Errorf("%s %dx%d: line %d is %d wide: %q", name, size[0], size[1], i, w, l)
				}
			}
		}
	}
}

// drive runs a command the way Bubble Tea would and feeds every message it
// produces back into the model (one level of tea.Batch is enough here).
func drive(t *testing.T, m tea.Model, cmd tea.Cmd) tea.Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			m = drive(t, m, c)
		}
		return m
	}
	m, next := m.Update(msg)
	return drive(t, m, next)
}

// Regression test: results of the first scan, started from Init, used to be
// dropped as stale, leaving the list empty.
func TestStartupAndNavigation(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"one", "two", "two/inner"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var m tea.Model = newModel(root, false, blueTheme())
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = drive(t, m, m.Init())
	if got := len(m.(model).folders); got != 2 {
		t.Fatalf("after startup: got %d folders, want 2\n%s", got, ansi.Strip(m.View()))
	}

	// Into "two" (→), which contains "inner".
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = drive(t, m, cmd)
	mm := m.(model)
	if mm.root != filepath.Join(root, "two") || len(mm.folders) != 1 || mm.folders[0].Name != "inner" {
		t.Fatalf("after →: root=%s folders=%+v", mm.root, mm.folders)
	}

	// Back up (←): "two" should be selected again.
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = drive(t, m, cmd)
	if f, ok := m.(model).selected(); !ok || f.Name != "two" || m.(model).root != root {
		t.Fatalf("after ←: root=%s selected=%+v", m.(model).root, f)
	}
}

func TestThemes(t *testing.T) {
	if _, err := LookupTheme("nope"); err == nil {
		t.Error("expected error for unknown theme")
	}
	th, err := LookupTheme("")
	if err != nil || th.Name != DefaultTheme {
		t.Errorf("default theme: %v %v", th.Name, err)
	}
	if nextTheme(nextTheme(th)).Name != th.Name {
		t.Error("cycling through the two themes should come back to the start")
	}
}
