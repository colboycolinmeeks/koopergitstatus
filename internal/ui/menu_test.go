// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/colboycolinmeeks/koopergitstatus/internal/gitstatus"
	"github.com/colboycolinmeeks/koopergitstatus/internal/testutil"
)

var ctrlBackslash = tea.KeyMsg{Type: tea.KeyCtrlBackslash}

func openMenu(m tea.Model) tea.Model {
	m, _ = m.Update(ctrlBackslash)
	return m
}

func screen(m tea.Model) string { return ansi.Strip(m.View()) }

func TestMenu(t *testing.T) {
	m := openMenu(modelWith(t, names("api", "docs")))
	for _, want := range []string{`^\ Kooper Git Status menu`, "enter  open a shell", "b  branches / check out", "q  quit"} {
		if !strings.Contains(screen(m), want) {
			t.Errorf("menu lacks %q:\n%s", want, screen(m))
		}
	}
	// A key that isn't in it says so, and the menu stays.
	m = press(m, "x")
	if !m.(model).menu || !strings.Contains(screen(m), "x isn't in the menu") {
		t.Errorf("after x:\n%s", screen(m))
	}
	// A key that is does what it does in the list, and closes the menu.
	m = press(m, "f")
	if m.(model).menu || m.(model).filter != filterRepos {
		t.Errorf("after f: menu=%v filter=%v", m.(model).menu, m.(model).filter)
	}
	for _, k := range []tea.KeyMsg{key("esc"), ctrlBackslash} {
		m = openMenu(m)
		if m, _ = m.Update(k); m.(model).menu {
			t.Errorf("%v should close the menu", k)
		}
	}
	// It opens from the help, the search box and the branches too.
	for _, k := range []string{"?", "/"} {
		m = openMenu(press(m, k))
		if mm := m.(model); !mm.menu || mm.viewer != nil || mm.searching {
			t.Errorf("menu doesn't open after %s", k)
		}
		m = press(m, "esc")
	}
}

// Every action in the menu must be a key press that works, by key and by
// click, and no key may be there twice.
func TestMenuKeysAndClicks(t *testing.T) {
	m := openMenu(modelWith(t, names("api")))
	_, hits, x0, _ := m.(model).menuBox()
	seen := map[string]bool{}
	for _, h := range hits {
		if seen[h.key] || keyMsg(h.key).String() != h.key {
			t.Errorf("menu key %q: twice, or not a key", h.key)
		}
		seen[h.key] = true
		line := []rune(strings.Split(screen(m), "\n")[h.y])
		label := menuKeyLabels[h.key]
		if label == "" {
			label = h.key
		}
		if got := string(line[h.x0 : h.x1+1]); !strings.HasPrefix(strings.TrimSpace(got), label+" ") {
			t.Errorf("%q isn't where clicks look for it: %q", h.key, got)
		}
	}
	click := func(x, y int) tea.Model {
		next, _ := m.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		return next
	}
	for _, h := range hits {
		if h.key == "?" {
			if c := click(h.x0+2, h.y).(model); c.menu || c.viewer == nil {
				t.Error("clicking help should open it")
			}
		}
	}
	if click(0, 0).(model).menu {
		t.Error("a click outside should close the menu")
	}
	if !click(x0, hits[0].y).(model).menu {
		t.Error("a click on the border should leave the menu open")
	}
}

func branchesModel(t *testing.T, w, h int, theme Theme) tea.Model {
	t.Helper()
	var m tea.Model = newModel("/x", false, theme)
	m, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m, _ = m.Update(foldersMsg{gen: m.(model).gen, folders: []Folder{
		{Name: "日本語日本語日本語日本語", Path: "/x/r", IsRepo: true, Loaded: true, Status: cleanStatus}}})
	m = press(m, "b")
	m, _ = m.Update(branchesMsg{path: "/x/r", branches: []gitstatus.Branch{
		{Name: "dev\x1b]0;PWNED\x07", When: "1 hour ago", Subject: "s\x1b]52;c;x\x07"},
		{Name: "main", Current: true, Upstream: "origin/main", Behind: 2, When: "2 days ago"},
		{Name: "a-very-long-branch-name/that-has-to-be-cut-to-fit-in-the-box/on-most-screens", Remote: "origin"},
	}})
	return m
}

func TestBoxesFitWindow(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {121, 40}, {50, 12}, {200, 8}, {33, 24}, {20, 5}, {3, 3}} {
		for _, name := range ThemeNames() {
			theme, _ := LookupTheme(name)
			b := branchesModel(t, size[0], size[1], theme)
			for what, m := range map[string]tea.Model{"branches": b, "menu": openMenu(b)} {
				// The list itself needs 8 lines; boxes mustn't add to it.
				list := press(b, "esc")
				view := m.View()
				if strings.Contains(view, "\x1b]") || strings.Contains(view, "\x07") {
					t.Errorf("%s: control characters on screen", what)
				}
				lines := strings.Split(view, "\n")
				if want := strings.Count(list.View(), "\n") + 1; len(lines) != want {
					t.Errorf("%s %v: %d lines, want %d", what, size, len(lines), want)
				}
				for i, l := range lines {
					if w := ansi.StringWidth(l); w != size[0] {
						t.Errorf("%s %s %v: line %d is %d wide: %q", what, name, size, i, w, ansi.Strip(l))
					}
				}
			}
		}
	}
}

func TestBranchesSearchAndSelection(t *testing.T) {
	m := branchesModel(t, 100, 30, blueTheme())
	if b, _ := m.(model).branches.selected(); b.Name != "main" {
		t.Errorf("the current branch should be selected first, got %q", b.Name)
	}
	m = press(m, "d", "E", "v")
	if b, _ := m.(model).branches.selected(); !strings.HasPrefix(b.Name, "dev") || !strings.Contains(screen(m), "1 of 3") {
		t.Errorf("search: selected %q\n%s", b.Name, screen(m))
	}
	m = press(m, "q", "enter") // no match: enter does nothing
	if m.(model).branches == nil || !strings.Contains(screen(m), "No branches match") {
		t.Errorf("no match:\n%s", screen(m))
	}
	m = press(m, "esc", "down", "enter")
	if m.(model).branches != nil {
		t.Error("enter should close the box")
	}

	// Not a repository, and an error from git.
	m = press(modelWith(t, names("plain")), "b")
	if m.(model).branches != nil || !strings.Contains(screen(m), "plain is not a git repository") {
		t.Errorf("b on a plain folder:\n%s", screen(m))
	}
	m = branchesModel(t, 100, 30, blueTheme())
	m, _ = m.Update(branchesMsg{path: "/x/r", err: errors.New("it broke")})
	if !strings.Contains(screen(m), "git: it broke") {
		t.Errorf("error not shown:\n%s", screen(m))
	}
}

// A branch pushed by someone else: fetch it, see it, check it out.
func TestCheckOutFetchedBranch(t *testing.T) {
	root, local := testutil.RemoteWithNewCommit(t)
	bare := strings.TrimSpace(testutil.Git(t, local, "remote", "get-url", "origin"))
	testutil.Git(t, bare, "branch", "feature/x", "main")

	var m tea.Model = newModel(root, false, blueTheme())
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = drive(t, m, m.Init())
	do := func(k string) {
		t.Helper()
		next, cmd := m.Update(key(k))
		m = drive(t, next, cmd)
	}
	do("b")
	if strings.Contains(screen(m), "feature/x") {
		t.Fatal("the new branch is listed before it was fetched")
	}
	do("ctrl+f")
	if !strings.Contains(screen(m), "origin/feature/x") {
		t.Fatalf("the new branch isn't listed after a fetch:\n%s", screen(m))
	}
	for _, k := range []string{"f", "e", "a"} {
		do(k)
	}
	do("enter")
	f, _ := m.(model).selected()
	if f.Status.Branch != "feature/x" || f.Status.Upstream != "origin/feature/x" || len(m.(model).switching) != 0 {
		t.Errorf("after checking out: %+v", f.Status)
	}
	if !strings.Contains(screen(m), "local is now on feature/x") {
		t.Errorf("result not reported:\n%s", screen(m))
	}
}
