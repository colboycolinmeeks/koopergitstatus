// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/colboycolinmeeks/koopergitstatus/internal/version"
)

// textView is a scrollable page of text shown over the list: the help
// screen (?) and What's new (w). Text in {braces} is highlighted.
type textView struct {
	title string
	lines []string
	top   int // first line shown
}

// viewerRows is how many lines of text fit between the title and footer.
func (m model) viewerRows() int { return max(1, m.height-2) }

func (m model) handleViewerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := *m.viewer // copy: the model is a value, so don't share the pointer's target
	page := m.viewerRows()
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q", "enter", "?", "w":
		m.viewer = nil
		return m, nil
	case "up", "k":
		v.top--
	case "down", "j":
		v.top++
	case "pgup", "ctrl+u", "b":
		v.top -= page
	case "pgdown", "ctrl+d", " ":
		v.top += page
	case "home", "g":
		v.top = 0
	case "end", "G":
		v.top = len(v.lines)
	}
	v.top = max(0, min(v.top, len(v.lines)-page))
	m.viewer = &v
	return m, nil
}

func (m model) viewerView() string {
	t := m.theme
	v := m.viewer
	rows := m.viewerRows()
	lines := []string{m.line(t.Bar, seg{" " + v.title + " ", t.BarAccent.Bold(true)})}
	for i := v.top; i < v.top+rows; i++ {
		if i < len(v.lines) {
			lines = append(lines, m.line(t.Body, highlight(" "+v.lines[i], t.Accent)...))
		} else {
			lines = append(lines, m.line(t.Body))
		}
	}
	keys := []seg{{" ", lipgloss.NewStyle()}, {"↑↓", t.BarAccent}, {" scroll  ", t.BarDim},
		{"esc", t.BarAccent}, {" close", t.BarDim}}
	if len(v.lines) > rows {
		end := min(len(v.lines), v.top+rows)
		keys = append(keys, seg{"  " + strconv.Itoa(v.top+1) + "–" + strconv.Itoa(end) + " of " + strconv.Itoa(len(v.lines)), t.BarDim})
	}
	lines = append(lines, m.line(t.Bar, keys...))
	return strings.Join(lines, "\n")
}

// highlight splits s at {braces}: the text inside is drawn in hl, the
// braces themselves are dropped.
func highlight(s string, hl lipgloss.Style) []seg {
	var out []seg
	plain := lipgloss.NewStyle()
	for s != "" {
		i := strings.IndexByte(s, '{')
		j := strings.IndexByte(s[max(i, 0):], '}')
		if i < 0 || j < 0 {
			out = append(out, seg{s, plain})
			break
		}
		j += i
		out = append(out, seg{s[:i], plain}, seg{s[i+1 : j], hl})
		s = s[j+1:]
	}
	return out
}

// helpLines is the help screen: what the program is, the version and build,
// and every key.
func helpLines() []string {
	lines := version.Report(true)
	lines = append(lines, "",
		"{Keys}",
		"  {ctrl+\\}          the menu: every action, with its key",
		"  {↑ ↓} or {j k}      move              {pgup pgdn}   a page at a time",
		"  {home end} or {g G} first / last      {← →}         up a level / into a folder",
		"  {enter} or {s}      open a shell in the folder (type exit to come back)",
		"  {t} or {o}          open a new terminal window in the folder",
		"  {b}               see the repo's branches, and check one out",
		"  {/}               search by name    {esc}         clear the search",
		"  {f}               cycle the filter: all folders, repos only, needs attention",
		"  {S}               cycle the sort: name, status, last commit",
		"  {F}               fetch the selected repo     {ctrl+f}  fetch every repo",
		"  {r}               refresh           {a}           show or hide hidden folders",
		"  {c}               switch colours    {q}           quit",
		"  {w}               what's new        {?}           this help",
		"",
		"{Columns}",
		"  SYNC     ↑ commits to push, ↓ commits to pull (as of the last fetch)",
		"  CHANGES  +staged  ~modified  ?untracked  !conflicts",
		"",
		"Run {kgs -h} for the command-line flags. Press {esc} to close.",
	)
	return lines
}
