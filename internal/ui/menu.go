// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"

	"github.com/colboycolinmeeks/koopergitstatus/internal/textutil"
	"github.com/colboycolinmeeks/koopergitstatus/internal/version"
)

// The menu shows every action, in groups, each with the key that does it.
// Press the key, or click the action. The keys are the ones that work in
// the list without the menu, and handleKey does the work for both. It works
// like Kooper Console's menu, but opens with ctrl+\ because Kooper Console
// takes ctrl+] for its own when kgs runs inside it.

const (
	prefixKey   = `ctrl+\`
	prefixLabel = `^\`
)

type menuItem struct {
	key   string // as tea.KeyMsg.String() gives it
	label string
}

type menuGroup struct {
	title string
	items []menuItem
}

var menuGroups = []menuGroup{
	{"Folder", []menuItem{
		{"enter", "open a shell"},
		{"t", "new terminal window"},
		{"b", "branches / check out"},
		{"F", "fetch"},
		{"right", "go into it"},
		{"left", "up a level"},
	}},
	{"List", []menuItem{
		{"/", "search"},
		{"f", "filter"},
		{"S", "sort"},
		{"a", "hidden folders"},
		{"ctrl+f", "fetch every repo"},
		{"r", "refresh"},
	}},
	{"kgs", []menuItem{
		{"c", "colours"},
		{"w", "what's new"},
		{"?", "help"},
		{"q", "quit"},
	}},
}

// menuKeyLabels are the keys the menu shows in a shorter form.
var menuKeyLabels = map[string]string{"left": "←", "right": "→", "ctrl+f": "^f"}

// menuEntry is a line of a menu column: a heading if it has no key.
type menuEntry struct{ key, label string }

const menuKeyWidth = 5 // "enter"

// menuHit is an action in the menu on screen, for clicks: its row, and its
// first and last column.
type menuHit struct {
	y, x0, x1 int
	key       string
}

func menuColumnWidth(col []menuEntry) int {
	w := 0
	for _, e := range col {
		w = max(w, menuKeyWidth+4+runewidth.StringWidth(e.label))
	}
	return w
}

// menuColumns arranges the groups in as many columns as fit in the window.
func (m model) menuColumns() [][]menuEntry {
	var cols [][]menuEntry
	for _, perColumn := range []int{1, 2, len(menuGroups)} {
		cols = nil
		width := 2
		for i, g := range menuGroups {
			if i%perColumn == 0 {
				cols = append(cols, nil)
			}
			c := &cols[len(cols)-1]
			*c = append(*c, menuEntry{label: g.title})
			for _, it := range g.items {
				*c = append(*c, menuEntry(it))
			}
		}
		for _, c := range cols {
			width += menuColumnWidth(c)
		}
		if width <= m.width {
			break
		}
	}
	return cols
}

// menuBox draws the menu, and says where it goes and where its actions are
// on the screen.
func (m model) menuBox() (box []string, hits []menuHit, x, y int) {
	t := m.theme
	plain := lipgloss.NewStyle()
	cols := m.menuColumns()
	note := m.keyNote("press a key", "or click", "esc", "closes")
	if m.menuMiss != "" {
		note = append([]seg{{" " + m.menuMiss + " isn't in the menu ·", t.Message}}, m.keyNote("esc", "closes")...)
	}
	inner, height := 0, 0
	for _, c := range cols {
		inner += menuColumnWidth(c)
		height = max(height, len(c))
	}
	inner = max(inner, min(segsWidth(note), m.width-2))
	height = min(height, max(1, m.height-boxExtra)) // a very short window shows what fits
	x, y = m.centre(inner+2, height+boxExtra)

	var rows []string
	for r := 0; r < height; r++ {
		var segs []seg
		at := x + 1
		for _, c := range cols {
			w := menuColumnWidth(c)
			switch {
			case r >= len(c):
				segs = append(segs, seg{strings.Repeat(" ", w), plain})
			case c[r].key == "":
				segs = append(segs, seg{textutil.Pad(" "+c[r].label, w), t.Header})
			default:
				key := c[r].key
				if l := menuKeyLabels[key]; l != "" {
					key = l
				}
				segs = append(segs,
					seg{" " + runewidth.FillLeft(key, menuKeyWidth) + "  ", t.Label},
					seg{textutil.Pad(c[r].label, w-menuKeyWidth-3), plain})
				hits = append(hits, menuHit{y: y + 1 + r, x0: at, x1: at + w - 1, key: c[r].key})
			}
			at += w
		}
		rows = append(rows, renderLine(t.Body, inner, segs...))
	}
	return m.box(" "+prefixLabel+" "+version.AppName+" menu ", rows, note, inner), hits, x, y
}

func (m model) handleMenuKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch k {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", prefixKey:
		m.menu = false
		return m, tea.DisableMouse
	}
	for _, g := range menuGroups {
		for _, it := range g.items {
			if it.key == k {
				return m.runMenu(msg)
			}
		}
	}
	m.menuMiss = k // say so, and leave the menu open
	return m, nil
}

// runMenu closes the menu and does what the key does in the list.
func (m model) runMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.menu = false
	next, cmd := m.handleKey(msg)
	if cmd == nil {
		return next, tea.DisableMouse
	}
	// In order: the mouse must be off before a shell takes the screen.
	return next, tea.Sequence(tea.DisableMouse, cmd)
}

// clickMenu does the action clicked, or closes the menu for a click
// outside it.
func (m model) clickMenu(x, y int) (tea.Model, tea.Cmd) {
	box, hits, x0, y0 := m.menuBox()
	for _, h := range hits {
		if y == h.y && x >= h.x0 && x <= h.x1 {
			return m.runMenu(keyMsg(h.key))
		}
	}
	if y < y0 || y >= y0+len(box) || x < x0 || x >= x0+ansi.StringWidth(box[0]) {
		m.menu = false
		return m, tea.DisableMouse
	}
	return m, nil
}

// keyMsg is the key press that tea.KeyMsg.String() calls key, for the keys
// in the menu.
func keyMsg(key string) tea.KeyMsg {
	switch key {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "ctrl+f":
		return tea.KeyMsg{Type: tea.KeyCtrlF}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
}
