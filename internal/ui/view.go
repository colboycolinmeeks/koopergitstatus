// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/colboycolinmeeks/koopergitstatus/internal/gitstatus"
	"github.com/colboycolinmeeks/koopergitstatus/internal/textutil"
	"github.com/colboycolinmeeks/koopergitstatus/internal/version"
)

// ---------------------------------------------------------------- view

const (
	ColBranch  = 18
	ColSync    = 10
	ColChanges = 16
	ColStatus  = 12
	gap        = 2
)

// detailRows is the height of the detail pane below the list.
func (m model) detailRows() int {
	// Up to a third of the screen, but always leave room for one list row.
	return max(0, min(10, max(4, m.height/3), m.height-7))
}

// listRows is how many folder rows fit on screen.
func (m model) listRows() int {
	// title + blank + column header + separator + detail + blank + footer
	return max(1, m.height-6-m.detailRows())
}

// minNameWidth is the narrowest the FOLDER column gets before other
// columns are hidden to make room.
const minNameWidth = 12

// columns reports which optional columns fit in the window. FOLDER and
// STATUS are always shown. When the window is too narrow for everything,
// CHANGES goes first, then SYNC, then BRANCH: the STATUS label already says
// whether there are changes or commits to push or pull, and the detail
// pane shows all of it for the selected folder.
func (m model) columns() (branch, sync, changes bool) {
	need := func(widths ...int) int {
		n := 2 + minNameWidth + gap + ColStatus
		for _, w := range widths {
			n += w + gap
		}
		return n
	}
	switch {
	case m.width >= need(ColBranch, ColSync, ColChanges):
		return true, true, true
	case m.width >= need(ColBranch, ColSync):
		return true, true, false
	case m.width >= need(ColBranch):
		return true, false, false
	}
	return false, false, false
}

func (m model) nameWidth() int {
	branch, sync, changes := m.columns()
	fixed := 2 + gap + ColStatus
	for _, c := range []struct {
		shown bool
		width int
	}{{branch, ColBranch}, {sync, ColSync}, {changes, ColChanges}} {
		if c.shown {
			fixed += c.width + gap
		}
	}
	return max(minNameWidth, m.width-fixed)
}

// cells pads the text of each column that fits in the window to its width,
// in display order, dropping the columns that don't fit.
func (m model) cells(name, branch, sync, changes, status seg) []seg {
	showBranch, showSync, showChanges := m.columns()
	out := []seg{{textutil.Pad(name.text, m.nameWidth()), name.style}}
	add := func(shown bool, s seg, width int) {
		if shown {
			out = append(out, seg{textutil.Pad(s.text, width), s.style})
		}
	}
	add(showBranch, branch, ColBranch)
	add(showSync, sync, ColSync)
	add(showChanges, changes, ColChanges)
	add(true, status, ColStatus)
	return out
}

// joinCells puts a gap between cells, after the two-cell row prefix.
func joinCells(prefix seg, cells []seg) []seg {
	out := []seg{prefix}
	for i, c := range cells {
		if i > 0 {
			out = append(out, seg{strings.Repeat(" ", gap), lipgloss.NewStyle()})
		}
		out = append(out, c)
	}
	return out
}

// seg is a piece of a line drawn in one style.
type seg struct {
	text  string
	style lipgloss.Style
}

// line draws segs on base, cut or padded to exactly the window width, so
// the base background fills the whole line.
func (m model) line(base lipgloss.Style, segs ...seg) string {
	return renderLine(base, m.width, segs...)
}

// renderLine is line for any width.
func renderLine(base lipgloss.Style, width int, segs ...seg) string {
	var b strings.Builder
	used := 0
	for _, sg := range segs {
		t := textutil.Clean(sg.text) // every piece of text on screen passes through here
		if t == "" || used >= width {
			continue
		}
		if used+runewidth.StringWidth(t) > width {
			t = runewidth.Truncate(t, width-used, "…")
		}
		b.WriteString(sg.style.Inherit(base).Render(t))
		used += runewidth.StringWidth(t)
	}
	if used < width {
		b.WriteString(base.Render(strings.Repeat(" ", width-used)))
	}
	return b.String()
}

func (m model) View() string {
	if m.viewer != nil {
		return m.viewerView()
	}
	t := m.theme
	plain := lipgloss.NewStyle()
	var lines []string
	add := func(s string) { lines = append(lines, s) }
	body := func(segs ...seg) { add(m.line(t.Body, segs...)) }

	add(m.titleLine())
	body()
	add(m.columnHeader())

	rows := m.listRows()
	note := ""
	switch {
	case m.err != nil:
		body(seg{"  ", plain}, seg{m.err.Error(), t.Error})
		rows--
	case m.folders == nil && m.shownGen != m.gen:
		note = "Scanning…"
	case len(m.folders) == 0:
		note = "No subfolders here. Press ← to go up a level."
	case len(m.visible) == 0 && m.search != "":
		note = "No folders match \"" + m.search + "\". Press esc to clear the search."
	case len(m.visible) == 0:
		note = "No folders match the filter (" + m.filter.String() + "). Press f to change it."
	}
	if note != "" {
		body(seg{"  " + note, t.Dim})
		rows--
	}
	for i := m.offset; i < len(m.visible) && i < m.offset+rows; i++ {
		add(m.row(m.folders[m.visible[i]], i == m.cursor))
	}
	for i := max(0, len(m.visible)-m.offset); i < rows; i++ {
		body()
	}

	body(seg{strings.Repeat(t.RuleChar, max(0, m.width)), t.Rule})
	detail := m.detail()
	for i := 0; i < m.detailRows(); i++ {
		if i < len(detail) {
			body(detail[i]...)
		} else {
			body()
		}
	}
	matches := fmt.Sprintf("  %d of %d", len(m.visible), len(m.folders))
	switch {
	case m.searching:
		body(seg{" /", t.Label}, seg{m.search + "▏", t.Message}, seg{matches, t.Dim})
	case m.flash != "" && m.flashErr:
		body(seg{" ", plain}, seg{" " + m.flash + " ", t.Error})
	case m.flash != "":
		body(seg{" " + m.flash, t.Message})
	case m.search != "":
		body(seg{" Search: ", t.Label}, seg{m.search, t.Message},
			seg{matches + " · / to change · esc to clear", t.Dim})
	default:
		body()
	}
	add(m.footer())
	switch {
	case m.menu:
		box, _, x, y := m.menuBox()
		return m.overlay(lines, box, x, y)
	case m.branches != nil:
		box, x, y := m.branchesBox()
		return m.overlay(lines, box, x, y)
	}
	return strings.Join(lines, "\n")
}

func (m model) titleLine() string {
	t := m.theme
	repos, attention := 0, 0
	for _, f := range m.folders {
		if f.IsRepo {
			repos++
			if f.Loaded && f.NeedsAttention() {
				attention++
			}
		}
	}
	info := fmt.Sprintf("   %d folders · %d repos · %d need attention · showing %s",
		len(m.folders), repos, attention, m.filter)
	if m.sortBy != sortName {
		info += " · by " + m.sortBy.String()
	}
	if m.depth > 1 {
		info += fmt.Sprintf(" · %d levels", m.depth)
	}
	if m.pending > 0 {
		info += fmt.Sprintf(" · checking %d…", m.pending)
	}
	if n := len(m.fetching); n > 0 {
		info += fmt.Sprintf(" · fetching %d…", n)
	}
	return m.line(t.Bar,
		seg{" " + version.AppName + " " + version.Version + " ", t.BarAccent.Bold(true)},
		seg{" " + m.root, lipgloss.NewStyle().Bold(true)},
		seg{info, t.BarDim})
}

func (m model) columnHeader() string {
	h := m.theme.Header
	cells := m.cells(seg{"FOLDER", h}, seg{"BRANCH", h}, seg{"SYNC", h},
		seg{"CHANGES", h}, seg{"STATUS", h})
	return m.line(m.theme.Body, joinCells(seg{"  ", lipgloss.NewStyle()}, cells)...)
}

func (m model) row(f gitstatus.Folder, sel bool) string {
	t := m.theme
	label, kind := f.Label()
	if m.fetching[f.Path] {
		label, kind = "fetching…", gitstatus.KindMuted
	}
	if m.switching[f.Path] {
		label, kind = "switching…", gitstatus.KindMuted
	}
	var branch, sync, changes string
	if f.IsRepo && f.Loaded && f.Err == "" {
		branch = f.Status.BranchName()
		sync = f.Status.SyncText()
		changes = f.Status.ChangesText()
	}
	plain := lipgloss.NewStyle()
	nameStyle, syncStyle := plain, plain
	if !f.IsRepo {
		nameStyle = t.Dim
	}
	if f.Status.Upstream == "" {
		syncStyle = t.Dim
	}
	cells := m.cells(seg{f.Name, nameStyle}, seg{branch, plain}, seg{sync, syncStyle},
		seg{changes, t.Changes}, seg{label, t.status(kind)})

	// The selected row is one solid bar across the whole width, drawn
	// without per-cell colours so nothing breaks it up.
	if sel {
		texts := make([]string, len(cells))
		for i, c := range cells {
			texts[i] = c.text
		}
		return m.line(t.Selected, seg{"▶ " + strings.Join(texts, strings.Repeat(" ", gap)), plain})
	}
	return m.line(t.Body, joinCells(seg{"  ", plain}, cells)...)
}

// detail returns the lines of the detail pane for the selected folder.
func (m model) detail() [][]seg {
	f, ok := m.selected()
	if !ok {
		return nil
	}
	t := m.theme
	plain := lipgloss.NewStyle()
	out := [][]seg{{{" ", plain}, {f.Name, t.Accent}, {"  " + f.Path, t.Dim}}}
	switch {
	case !f.IsRepo:
		return append(out, []seg{{" Not a git repository.", t.Dim}})
	case !f.Loaded:
		return append(out, []seg{{" Checking status…", t.Dim}})
	case f.Err != "":
		return append(out, []seg{{" ", plain}, {" git: " + f.Err + " ", t.Error}})
	}

	s := f.Status
	br := []seg{{" Branch: ", t.Label}, {s.BranchName(), plain}}
	switch {
	case s.Upstream == "":
		br = append(br, seg{"  (no upstream)", t.Dim})
	case s.UpstreamGone:
		br = append(br, seg{" → " + s.Upstream, plain},
			seg{"  (remote branch not found — never pushed or deleted)", t.Dim})
	default:
		br = append(br, seg{" → " + s.Upstream + fmt.Sprintf("  (ahead %d, behind %d)", s.Ahead, s.Behind), plain})
	}
	if s.Stashes > 0 {
		st := fmt.Sprintf("  · %d stash", s.Stashes)
		if s.Stashes > 1 {
			st += "es"
		}
		br = append(br, seg{st, plain})
	}
	// How fresh SYNC is: it only knows what the last fetch brought in.
	switch {
	case !s.LastFetch.IsZero():
		br = append(br, seg{"  · fetched " + ago(s.LastFetch, time.Now()), t.Dim})
	case s.Upstream != "":
		br = append(br, seg{"  · never fetched", t.Dim})
	}
	out = append(out, br)
	if s.LastCommit != "" {
		out = append(out, []seg{{" Last commit: ", t.Label}, {s.LastCommit, plain}})
	} else {
		out = append(out, []seg{{" No commits yet.", t.Dim}})
	}
	if len(s.Files) == 0 {
		return append(out, []seg{{" Working tree clean.", t.Clean}})
	}
	out = append(out, []seg{{" Changes:", t.Label}, {"  (1st column = staged, 2nd = not staged)", t.Dim}})
	room := m.detailRows() - len(out)
	for i, fc := range s.Files {
		if i == room-1 && len(s.Files) > room {
			out = append(out, []seg{{fmt.Sprintf("   … and %d more", len(s.Files)-i), t.Dim}})
			break
		}
		line := append([]seg{{"   ", plain}}, m.fileCode(fc.Code)...)
		line = append(line, seg{" " + fc.Path, plain})
		if fc.Code == "??" && strings.HasSuffix(fc.Path, "/") {
			// git lists a new folder as one entry, without its files, so the
			// CHANGES count (?n) counts it once.
			line = append(line, seg{"  (new folder, counted once)", t.Dim})
		}
		out = append(out, line)
	}
	return out
}

// fileCode renders a porcelain XY code as two coloured characters:
// the left is the index (staged) state, the right the working tree state.
func (m model) fileCode(xy string) []seg {
	t := m.theme
	if xy == "??" {
		return []seg{{"??", t.Muted}}
	}
	if len(xy) != 2 {
		return []seg{{xy, lipgloss.NewStyle()}}
	}
	x, y := strings.ReplaceAll(xy[:1], ".", " "), strings.ReplaceAll(xy[1:], ".", " ")
	if xy[0] == 'U' || xy[1] == 'U' || xy == "AA" || xy == "DD" {
		return []seg{{x + y, t.Bad}}
	}
	return []seg{{x, t.Staged}, {y, t.Unstaged}}
}

func (m model) footer() string {
	t := m.theme
	// Most important first: on a narrow terminal the end is cut off.
	keys := []struct{ k, d string }{
		{prefixLabel, "menu"},
		{"↑↓", "move"},
		{"←→", "up/in"},
		{"enter", "shell"},
		{"b", "branches"},
		{"t", "terminal"},
		{"/", "search"},
		{"f", "filter"},
		{"F", "fetch"},
		{"S", "sort"},
		{"r", "refresh"},
		{"q", "quit"},
		{"?", "help"},
		{"c", "colours"},
		{"a", "hidden"},
		{"^f", "fetch all"},
		{"w", "what's new"},
	}
	if m.searching {
		keys = []struct{ k, d string }{
			{"type", "to search"},
			{"enter", "done"},
			{"esc", "clear"},
			{"↑↓", "move"},
		}
	}
	segs := []seg{{" ", lipgloss.NewStyle()}}
	for i, k := range keys {
		if i > 0 {
			segs = append(segs, seg{"  ", t.BarDim})
		}
		segs = append(segs, seg{k.k, t.BarAccent}, seg{" " + k.d, t.BarDim})
	}
	return m.line(t.Bar, segs...)
}

// ago describes how long before now t was, briefly: "just now", "5m ago",
// "3h ago", "2d ago".
func ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
}
