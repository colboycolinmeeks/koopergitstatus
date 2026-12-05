// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/colboycolinmeeks/koopergitstatus/internal/testutil"
)

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "ctrl+f":
		return tea.KeyMsg{Type: tea.KeyCtrlF}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func press(m tea.Model, keys ...string) tea.Model {
	for _, k := range keys {
		m, _ = m.Update(key(k))
	}
	return m
}

func visibleNames(m tea.Model) []string {
	mm := m.(model)
	var out []string
	for _, i := range mm.visible {
		out = append(out, mm.folders[i].Name)
	}
	return out
}

func modelWith(t *testing.T, folders []Folder) tea.Model {
	t.Helper()
	var m tea.Model = newModel("/x", false, blueTheme())
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m, _ = m.Update(foldersMsg{gen: m.(model).gen, folders: folders})
	return m
}

func names(ns ...string) []Folder {
	var fs []Folder
	for _, n := range ns {
		fs = append(fs, Folder{Name: n, Path: "/x/" + n, Loaded: true})
	}
	return fs
}

// ---------------------------------------------------------------- search

func TestSearch(t *testing.T) {
	m := modelWith(t, names("api", "docs", "Web-Tools", "website"))

	// Typing narrows the list as you go, ignoring case. Keys that are
	// commands elsewhere (q, j, f) are just text in the search box.
	m = press(m, "/", "w", "E", "b")
	if got := strings.Join(visibleNames(m), ","); got != "Web-Tools,website" {
		t.Errorf("after /wEb: visible %s", got)
	}
	if !strings.Contains(ansi.Strip(m.View()), "/wEb▏  2 of 4") {
		t.Errorf("search box not shown:\n%s", ansi.Strip(m.View()))
	}
	m = press(m, "q")
	if !m.(model).searching || m.(model).search != "wEbq" {
		t.Fatalf("q should be typed into the search, got %+v", m.(model).search)
	}
	m = press(m, "backspace")
	if m.(model).search != "wEb" {
		t.Errorf("backspace: search = %q", m.(model).search)
	}

	// enter keeps the search and returns to normal keys.
	m = press(m, "enter", "down")
	if m.(model).searching || m.(model).search != "wEb" {
		t.Errorf("after enter: searching=%v search=%q", m.(model).searching, m.(model).search)
	}
	if got := selectedName(m); got != "website" {
		t.Errorf("down after enter should move: selected %q", got)
	}
	if !strings.Contains(ansi.Strip(m.View()), "Search: wEb  2 of 4 · / to change · esc to clear") {
		t.Errorf("search summary not shown:\n%s", ansi.Strip(m.View()))
	}

	// esc clears it, and the selection stays on the same folder.
	m = press(m, "esc")
	if m.(model).search != "" || len(visibleNames(m)) != 4 || selectedName(m) != "website" {
		t.Errorf("after esc: search=%q visible=%v selected=%q", m.(model).search, visibleNames(m), selectedName(m))
	}

	// No match: an explanation instead of an empty list.
	m = press(m, "/", "z", "z", "z")
	if !strings.Contains(ansi.Strip(m.View()), `No folders match "zzz". Press esc to clear the search.`) {
		t.Errorf("no-match note missing:\n%s", ansi.Strip(m.View()))
	}
	// esc while typing clears and closes the search box.
	m = press(m, "esc")
	if m.(model).searching || m.(model).search != "" {
		t.Errorf("esc while typing: searching=%v search=%q", m.(model).searching, m.(model).search)
	}
}

// ---------------------------------------------------------------- sort

func TestSortModes(t *testing.T) {
	now := time.Now()
	fs := []Folder{
		{Name: "a-clean", IsRepo: true, Loaded: true, Status: RepoStatus{OID: "1", CommitTime: now.Add(-3 * time.Hour)}},
		{Name: "b-plain", Loaded: true},
		{Name: "c-dirty", IsRepo: true, Loaded: true, Status: RepoStatus{OID: "1", Untracked: 1, CommitTime: now.Add(-1 * time.Hour)}},
		{Name: "d-error", IsRepo: true, Loaded: true, Err: "boom"},
		{Name: "e-ahead", IsRepo: true, Loaded: true, Status: RepoStatus{OID: "1", Upstream: "o/m", Ahead: 1, CommitTime: now.Add(-2 * time.Hour)}},
	}
	for i := range fs {
		fs[i].Path = "/x/" + fs[i].Name
	}
	m := modelWith(t, fs)
	m = press(m, "down", "down") // select c-dirty

	want := []struct{ mode, order string }{
		{"status", "d-error,c-dirty,e-ahead,a-clean,b-plain"},
		{"last commit", "c-dirty,e-ahead,a-clean,b-plain,d-error"},
		{"name", "a-clean,b-plain,c-dirty,d-error,e-ahead"},
	}
	for _, w := range want {
		m = press(m, "S")
		if got := m.(model).sortBy.String(); got != w.mode {
			t.Fatalf("sort = %q, want %q", got, w.mode)
		}
		if got := strings.Join(visibleNames(m), ","); got != w.order {
			t.Errorf("sorted by %s: %s, want %s", w.mode, got, w.order)
		}
		if got := selectedName(m); got != "c-dirty" {
			t.Errorf("sorted by %s: selection moved to %q", w.mode, got)
		}
	}
}

// ---------------------------------------------------------------- depth

// ---------------------------------------------------------------- json

// ---------------------------------------------------------------- fetch

func TestAgo(t *testing.T) {
	now := time.Now()
	for d, want := range map[time.Duration]string{
		10 * time.Second: "just now", 5 * time.Minute: "5m ago", 3 * time.Hour: "3h ago",
		47 * time.Hour: "47h ago", 72 * time.Hour: "3d ago",
	} {
		if got := ago(now.Add(-d), now); got != want {
			t.Errorf("ago(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestFetchKeys(t *testing.T) {
	root, _ := testutil.RemoteWithNewCommit(t)
	if err := os.Mkdir(filepath.Join(root, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	var m tea.Model = newModel(root, false, blueTheme())
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m = drive(t, m, m.Init())

	// F on a folder that isn't a repo explains why nothing happens.
	m = press(m, "down")
	m, cmd := m.Update(key("F"))
	if cmd != nil || !strings.Contains(m.(model).flash, "plain is not a git repository") {
		t.Errorf("F on plain: flash %q", m.(model).flash)
	}

	// F on the repo: shown as fetching, then behind once done.
	m = press(m, "g")
	m, cmd = m.Update(key("F"))
	if !strings.Contains(ansi.Strip(m.View()), "fetching…") {
		t.Errorf("row should show fetching…:\n%s", ansi.Strip(m.View()))
	}
	m = drive(t, m, cmd)
	f, _ := m.(model).selected()
	if f.Status.Behind != 1 || len(m.(model).fetching) != 0 || m.(model).flash != "Fetched local" {
		t.Errorf("after F: behind=%d fetching=%v flash=%q", f.Status.Behind, m.(model).fetching, m.(model).flash)
	}
	if !strings.Contains(ansi.Strip(m.View()), "· fetched just now") {
		t.Errorf("detail pane should say when it was fetched:\n%s", ansi.Strip(m.View()))
	}

	// ctrl+f fetches every repo and reports a summary.
	m, cmd = m.Update(key("ctrl+f"))
	m = drive(t, m, cmd)
	if m.(model).flash != "Fetched 1 repos" || m.(model).fetchAll.total != 0 {
		t.Errorf("after ctrl+f: flash %q, progress %+v", m.(model).flash, m.(model).fetchAll)
	}
}

func TestFetchFailureReported(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	testutil.Git(t, root, "init", "-q", repo)
	testutil.Git(t, repo, "remote", "add", "origin", filepath.Join(root, "missing.git"))
	var m tea.Model = newModel(root, false, blueTheme())
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m = drive(t, m, m.Init())
	m, cmd := m.Update(key("F"))
	m = drive(t, m, cmd)
	mm := m.(model)
	if !mm.flashErr || !strings.HasPrefix(mm.flash, "Fetch failed for repo: ") || len(mm.fetching) != 0 {
		t.Errorf("flash %q (error %v), fetching %v", mm.flash, mm.flashErr, mm.fetching)
	}
}
