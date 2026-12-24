// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/colboycolinmeeks/koopergitstatus/internal/version"
)

// The opening screen shows the version in the title bar, and says how to
// see what's new until the first key is pressed.
func TestOpeningScreenShowsVersion(t *testing.T) {
	m := modelWith(t, names("api", "docs"))
	view := ansi.Strip(m.View())
	lines := strings.Split(view, "\n")
	if !strings.HasPrefix(lines[0], " "+version.AppName+" "+version.Version+" ") {
		t.Errorf("title bar lacks the version: %q", lines[0])
	}
	if !strings.Contains(view, version.String()+" · ctrl+\\ menu · w what's new · ? help") {
		t.Errorf("opening message missing:\n%s", view)
	}
	m = press(m, "down")
	if strings.Contains(ansi.Strip(m.View()), "w what's new · ? help") {
		t.Error("opening message should go at the first key")
	}
	if !strings.HasPrefix(strings.Split(ansi.Strip(m.View()), "\n")[0], " "+version.AppName+" "+version.Version) {
		t.Error("the version should stay in the title bar")
	}
}

func TestWhatsNewAndHelpScreens(t *testing.T) {
	for _, c := range []struct {
		key   string
		title string
		want  []string
	}{
		{"w", "What's new in " + version.AppName + " " + version.Version,
			[]string{"Version " + version.Version + " — " + version.ReleaseName(), "The first public release"}},
		{"?", "Help · " + version.AppName + " " + version.Version,
			[]string{"Release:     " + version.ReleaseName(), "Platform:", "fetch every repo", "what's new"}},
	} {
		m := modelWith(t, names("api", "docs"))
		m = press(m, "down", c.key)
		view := ansi.Strip(m.View())
		if !strings.HasPrefix(view, " "+c.title) {
			t.Errorf("%s: title %q", c.key, strings.SplitN(view, "\n", 2)[0])
		}
		for _, w := range c.want {
			if !strings.Contains(view, w) {
				t.Errorf("%s: screen lacks %q:\n%s", c.key, w, view)
			}
		}
		if strings.ContainsAny(view, "{}") {
			t.Errorf("%s: highlight braces shown:\n%s", c.key, view)
		}
		// Keys scroll the text instead of acting on the list.
		m = press(m, "j", "q")
		if m.(model).viewer != nil {
			t.Errorf("%s: q should close the screen", c.key)
		}
		if selectedName(m) != "docs" {
			t.Errorf("%s: list selection changed to %q", c.key, selectedName(m))
		}
		// esc closes it too, and ctrl+c still quits.
		m = press(m, c.key, "esc")
		if m.(model).viewer != nil {
			t.Errorf("%s: esc should close the screen", c.key)
		}
		m = press(m, c.key)
		if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC}); cmd == nil {
			t.Errorf("%s: ctrl+c should quit", c.key)
		} else if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s: ctrl+c should quit", c.key)
		}
	}
}

// The text screens fill the window exactly and scroll within their text.
func TestViewerFitsAndScrolls(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {40, 10}, {120, 6}} {
		var m tea.Model = newModel("/x", false, blueTheme())
		m, _ = m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m = press(m, "?")
		for _, keys := range [][]string{nil, {"G"}, {"g", "j", "j"}} {
			m = press(m, keys...)
			lines := strings.Split(m.View(), "\n")
			if len(lines) != size[1] {
				t.Errorf("%v after %v: %d lines", size, keys, len(lines))
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > size[0] {
					t.Errorf("%v after %v: line %d is %d wide", size, keys, i, w)
				}
			}
		}
		v := m.(model).viewer
		if v.top < 0 || v.top > max(0, len(v.lines)-m.(model).viewerRows()) {
			t.Errorf("%v: scrolled out of range: top %d of %d", size, v.top, len(v.lines))
		}
	}
}
