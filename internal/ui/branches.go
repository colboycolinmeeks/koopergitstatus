// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/colboycolinmeeks/koopergitstatus/internal/gitstatus"
	"github.com/colboycolinmeeks/koopergitstatus/internal/textutil"
)

// branchesView is the box listing one repository's branches, to check one
// out. The model is a value, so a change replaces the view with a copy.
type branchesView struct {
	path, name string // the repository
	loaded     bool
	err        error
	all        []gitstatus.Branch
	search     string // only branches whose name contains this are shown
	cursor     int    // index into shown()
}

func branchesCmd(path string) tea.Cmd {
	return func() tea.Msg {
		bs, err := gitstatus.Branches(path)
		return branchesMsg{path: path, branches: bs, err: err}
	}
}

func switchCmd(path, name string, b gitstatus.Branch) tea.Cmd {
	return func() tea.Msg {
		return switchDoneMsg{path: path, name: name, branch: b, err: gitstatus.Switch(path, b)}
	}
}

// shown is the branches that match the search.
func (v branchesView) shown() []gitstatus.Branch {
	var out []gitstatus.Branch
	for _, b := range v.all {
		if strings.Contains(strings.ToLower(b.Display()), strings.ToLower(v.search)) {
			out = append(out, b)
		}
	}
	return out
}

func (v branchesView) selected() (gitstatus.Branch, bool) {
	if s := v.shown(); v.cursor >= 0 && v.cursor < len(s) {
		return s[v.cursor], true
	}
	return gitstatus.Branch{}, false
}

// with is the view showing the branches in msg. The first time the current
// branch is selected; after a fetch, the one that was selected before.
func (v branchesView) with(msg branchesMsg) *branchesView {
	old, had := v.selected()
	v.loaded, v.all, v.err = true, msg.branches, msg.err
	v.cursor = 0
	for i, b := range v.shown() {
		if had && b.Display() == old.Display() || !had && b.Current {
			v.cursor = i
			break
		}
	}
	return &v
}

func (m model) handleBranchesKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := *m.branches
	search := v.search
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEsc:
		if v.search == "" {
			m.branches = nil
			return m, nil
		}
		v.search = ""
	case tea.KeyEnter:
		b, ok := v.selected()
		if !ok {
			return m, nil
		}
		m.branches = nil
		if b.Current {
			m.setFlash(v.name+" is already on "+b.Name, false)
			return m, nil
		}
		m.switching[v.path] = true
		m.setFlash("Switching "+v.name+" to "+b.Name+"…", false)
		return m, switchCmd(v.path, v.name, b)
	case tea.KeyCtrlF:
		cmd := m.fetchOne(v.path, v.name)
		return m, cmd
	case tea.KeyUp:
		v.cursor--
	case tea.KeyDown:
		v.cursor++
	case tea.KeyPgUp:
		v.cursor -= m.branchRows()
	case tea.KeyPgDown:
		v.cursor += m.branchRows()
	case tea.KeyHome:
		v.cursor = 0
	case tea.KeyEnd:
		v.cursor = len(v.all)
	case tea.KeyBackspace:
		if r := []rune(v.search); len(r) > 0 {
			v.search = string(r[:len(r)-1])
		}
	case tea.KeyRunes:
		v.search += string(msg.Runes)
	}
	if v.search != search {
		v.cursor = 0
	}
	v.cursor = max(0, min(v.cursor, len(v.shown())-1))
	m.branches = &v
	return m, nil
}

// branchRows is how many branches fit in the box, under its search line.
// It doesn't depend on the search, so the box keeps its size as you type.
func (m model) branchRows() int {
	return max(1, min(len(m.branches.all), m.height-boxExtra-1))
}

// branchesBox draws the box, and says where it goes on the screen.
func (m model) branchesBox() (box []string, x, y int) {
	t := m.theme
	v := *m.branches
	plain := lipgloss.NewStyle()
	inner := max(1, min(100, m.width-2))
	shown := v.shown()

	find := []seg{{" /", t.Label}, {v.search + "▏", t.Message}}
	if v.search == "" {
		find = append(find, seg{" type to search", t.Dim})
	} else {
		find = append(find, seg{fmt.Sprintf("  %d of %d", len(shown), len(v.all)), t.Dim})
	}
	rows := []string{renderLine(t.Body, inner, find...)}

	nameWidth := 0
	for _, b := range v.all {
		nameWidth = max(nameWidth, runewidth.StringWidth(textutil.Clean(b.Display())))
	}
	nameWidth = min(nameWidth, max(12, inner/2))

	count := m.branchRows()
	top := max(0, v.cursor-count+1)
	for i := top; i < top+count; i++ {
		var line []seg
		base := t.Body
		switch {
		case i < len(shown):
			b := shown[i]
			mark := "  "
			if b.Current {
				mark = "● "
			}
			sync := t.Dim
			if i == v.cursor {
				base, sync = t.Selected, plain
			} else if b.Ahead+b.Behind > 0 {
				sync = t.Changes
			}
			line = []seg{{" " + mark + textutil.Pad(b.Display(), nameWidth) + "  ", plain},
				{textutil.Pad(b.SyncText(), ColSync) + "  ", sync},
				{textutil.Pad(b.When, 14) + "  " + b.Subject, plain}}
		case i > top:
		case !v.loaded:
			line = []seg{{"   Reading branches…", t.Dim}}
		case v.err != nil:
			line = []seg{{" ", plain}, {" git: " + v.err.Error() + " ", t.Error}}
		case len(v.all) == 0:
			line = []seg{{"   No branches yet.", t.Dim}}
		default:
			line = []seg{{"   No branches match. Press esc to clear the search.", t.Dim}}
		}
		rows = append(rows, renderLine(base, inner, line...))
	}

	note := m.keyNote("enter", "check out", "^f", "fetch", "esc", "close", "●", "current")
	switch {
	case m.flash != "" && m.flashErr:
		note = []seg{{" ", plain}, {" " + m.flash + " ", t.Error}}
	case m.flash != "":
		note = []seg{{" " + m.flash, t.Message}}
	}
	x, y = m.centre(inner+2, len(rows)+boxExtra)
	return m.box(" Branches · "+v.name+" ", rows, note, inner), x, y
}
