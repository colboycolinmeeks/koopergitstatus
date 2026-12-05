// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"math"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// fiveRepos returns a model at the given size listing repos a…e, none loaded.
func fiveRepos(t *testing.T, width int) tea.Model {
	t.Helper()
	var fs []Folder
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		fs = append(fs, Folder{Name: n, Path: "/x/" + n, IsRepo: true})
	}
	var m tea.Model = newModel("/x", false, blueTheme())
	m, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
	m, _ = m.Update(foldersMsg{gen: m.(model).gen, folders: fs})
	return m
}

func loaded(m tea.Model, name string, st RepoStatus) tea.Model {
	m, _ = m.Update(statusMsg{gen: m.(model).gen, path: "/x/" + name, isRepo: true, status: st})
	return m
}

func selectedName(m tea.Model) string {
	f, _ := m.(model).selected()
	return f.Name
}

var (
	cleanStatus = RepoStatus{Branch: "main", OID: "abc"}
	dirtyStatus = RepoStatus{Branch: "main", OID: "abc", Untracked: 1}
)

// Regression test: in "needs attention" mode, when the selected repo turned
// out clean and left the list, the cursor jumped back to the top.
func TestAttentionFilterKeepsPlace(t *testing.T) {
	m := fiveRepos(t, 100)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")}) // repos only
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")}) // needs attention
	if got := m.(model).filter; got != filterAttention {
		t.Fatalf("filter = %v, want needs attention", got)
	}
	for i := 0; i < 3; i++ {
		m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	if got := selectedName(m); got != "d" {
		t.Fatalf("selected %q, want d", got)
	}

	// Another repo loading must not move the cursor.
	m = loaded(m, "a", cleanStatus)
	if got := selectedName(m); got != "d" {
		t.Errorf("after a turned out clean: selected %q, want d", got)
	}
	// The selected repo leaves the list: the next one down is selected.
	m = loaded(m, "d", cleanStatus)
	if got := selectedName(m); got != "e" {
		t.Errorf("after d turned out clean: selected %q, want e", got)
	}
	// The last repo leaves the list: the one above it is selected.
	m = loaded(m, "e", cleanStatus)
	if got := selectedName(m); got != "c" {
		t.Errorf("after e turned out clean: selected %q, want c", got)
	}
	// A repo that needs attention stays.
	m = loaded(m, "c", dirtyStatus)
	if got := selectedName(m); got != "c" {
		t.Errorf("after c turned out dirty: selected %q, want c", got)
	}
}

// STATUS is the most important column, so on a narrow terminal the other
// columns give way before it is cut off.
func TestNarrowTerminalKeepsStatus(t *testing.T) {
	cases := []struct {
		width                 int
		branch, sync, changes bool
	}{
		{120, true, true, true},
		{80, true, true, true},
		{75, true, true, false},
		{60, true, true, false},
		{50, true, false, false},
		{40, false, false, false},
	}
	for _, c := range cases {
		m := fiveRepos(t, c.width)
		m = loaded(m, "a", dirtyStatus)
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		header, row := lines[2], lines[3]
		if !strings.Contains(row, "uncommitted") {
			t.Errorf("width %d: STATUS cut off: %q", c.width, row)
		}
		for _, col := range []struct {
			name string
			want bool
		}{{"BRANCH", c.branch}, {"SYNC", c.sync}, {"CHANGES", c.changes}} {
			if got := strings.Contains(header, col.name); got != col.want {
				t.Errorf("width %d: %s shown = %v, want %v: %q", c.width, col.name, got, col.want, header)
			}
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w > c.width {
				t.Errorf("width %d: line %d is %d wide", c.width, i, w)
			}
		}
	}
}

// xterm256 returns the RGB value of an xterm 256-colour palette entry
// (16–255; the first 16 depend on the terminal's scheme).
func xterm256(n int) (r, g, b float64) {
	if n >= 232 {
		v := float64(8 + 10*(n-232))
		return v, v, v
	}
	n -= 16
	level := []float64{0, 95, 135, 175, 215, 255}
	return level[n/36], level[(n/6)%6], level[n%6]
}

// contrast is the WCAG contrast ratio between two palette colours.
func contrast(a, b int) float64 {
	lum := func(n int) float64 {
		r, g, bl := xterm256(n)
		lin := func(c float64) float64 {
			c /= 255
			if c <= 0.04045 {
				return c / 12.92
			}
			return math.Pow((c+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(bl)
	}
	la, lb := lum(a), lum(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

func colourIndex(t *testing.T, c lipgloss.TerminalColor) int {
	t.Helper()
	col, ok := c.(lipgloss.Color)
	if !ok {
		t.Fatalf("colour %v is not a palette index", c)
	}
	n, err := strconv.Atoi(string(col))
	if err != nil || n < 16 || n > 255 {
		t.Fatalf("colour %q is not a fixed palette index (16-255)", col)
	}
	return n
}

// Every piece of text in the blue theme must reach the WCAG AA contrast
// ratio for normal text (4.5:1) against the background it is drawn on.
func TestBlueThemeContrast(t *testing.T) {
	th := blueTheme()
	bodyBg := th.Body.GetBackground()
	barBg := th.Bar.GetBackground()
	pairs := []struct {
		name   string
		fg, bg lipgloss.TerminalColor
	}{
		{"body text", th.Body.GetForeground(), bodyBg},
		{"bar text", th.Bar.GetForeground(), barBg},
		{"bar keys / program name", th.BarAccent.GetForeground(), barBg},
		{"bar secondary text", th.BarDim.GetForeground(), barBg},
		{"selected row", th.Selected.GetForeground(), th.Selected.GetBackground()},
		{"error", th.Error.GetForeground(), th.Error.GetBackground()},
		{"bad status", th.Bad.GetForeground(), th.Bad.GetBackground()},
	}
	for name, s := range map[string]lipgloss.Style{
		"header": th.Header, "label": th.Label, "accent": th.Accent, "dim": th.Dim,
		"rule": th.Rule, "message": th.Message, "changes": th.Changes, "clean": th.Clean,
		"dirty": th.Dirty, "ahead": th.Ahead, "behind": th.Behind, "muted": th.Muted,
		"staged": th.Staged, "unstaged": th.Unstaged,
	} {
		pairs = append(pairs, struct {
			name   string
			fg, bg lipgloss.TerminalColor
		}{name, s.GetForeground(), bodyBg})
	}
	for _, p := range pairs {
		if r := contrast(colourIndex(t, p.fg), colourIndex(t, p.bg)); r < 4.5 {
			t.Errorf("%s: contrast %.2f:1, want at least 4.5:1", p.name, r)
		}
	}
}

// esc is "back/cancel" in most terminal programs; pressing it by habit
// must not throw away where you were.
func TestEscDoesNotQuit(t *testing.T) {
	m := fiveRepos(t, 100)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}) // no-op key
	mm := m.(model)
	mm.setFlash("Could not open terminal", true)
	m, cmd := tea.Model(mm).Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil {
		if _, quit := cmd().(tea.QuitMsg); quit {
			t.Fatal("esc quit the program")
		}
	}
	if m.(model).flash != "" {
		t.Errorf("esc should dismiss the message, flash = %q", m.(model).flash)
	}
	for _, k := range []tea.KeyMsg{{Type: tea.KeyRunes, Runes: []rune("q")}, {Type: tea.KeyCtrlC}} {
		_, cmd := m.Update(k)
		if cmd == nil {
			t.Fatalf("%v should quit", k)
		}
		if _, quit := cmd().(tea.QuitMsg); !quit {
			t.Errorf("%v should quit", k)
		}
	}
}

// git lists a new folder as one untracked entry, so "?1" can mean a folder
// full of files. The detail pane says so next to it.
func TestNewFolderLabelled(t *testing.T) {
	m := fiveRepos(t, 100)
	m = loaded(m, "a", RepoStatus{Branch: "main", OID: "abc", Untracked: 2,
		Files: []FileChange{{Code: "??", Path: "newdir/"}, {Code: "??", Path: "top.txt"}}})
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "?? newdir/  (new folder, counted once)") {
		t.Errorf("new folder not labelled:\n%s", view)
	}
	if strings.Contains(view, "top.txt  (new folder") {
		t.Errorf("a new file was labelled as a folder:\n%s", view)
	}
}

// The bw theme must not set any colour: the 16 basic colours are remapped by
// terminal colour schemes (gray is often the background colour), which hid
// text. Every element uses the terminal's own colours.
func TestBWThemeHasNoColours(t *testing.T) {
	th := bwTheme()
	for name, s := range map[string]lipgloss.Style{
		"body": th.Body, "bar": th.Bar, "bar accent": th.BarAccent, "bar dim": th.BarDim,
		"header": th.Header, "label": th.Label, "selected": th.Selected, "accent": th.Accent,
		"dim": th.Dim, "rule": th.Rule, "message": th.Message, "error": th.Error,
		"changes": th.Changes, "clean": th.Clean, "dirty": th.Dirty, "ahead": th.Ahead,
		"behind": th.Behind, "bad": th.Bad, "muted": th.Muted, "staged": th.Staged,
		"unstaged": th.Unstaged,
	} {
		if _, ok := s.GetForeground().(lipgloss.NoColor); !ok {
			t.Errorf("%s: foreground %v, want none", name, s.GetForeground())
		}
		if _, ok := s.GetBackground().(lipgloss.NoColor); !ok {
			t.Errorf("%s: background %v, want none", name, s.GetBackground())
		}
	}
}
