// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"

	"github.com/colboycolinmeeks/koopergitstatus/internal/textutil"
)

// boxExtra is how many lines a box has besides its rows: the borders, the
// line above the note, and the note.
const boxExtra = 4

// box draws rows in a frame inner cells wide inside its borders, with a
// title in the top border and a note under the rows.
func (m model) box(title string, rows []string, note []seg, inner int) []string {
	t := m.theme
	border := func(s string) string { return t.Rule.Inherit(t.Body).Render(s) }
	title = runewidth.Truncate(textutil.Clean(title), max(0, inner-1), "…")
	fill := strings.Repeat("─", max(0, inner-1-runewidth.StringWidth(title)))
	out := []string{border("┌─") + t.Header.Inherit(t.Body).Render(title) + border(fill+"┐")}
	for _, r := range rows {
		out = append(out, border("│")+r+border("│"))
	}
	return append(out,
		border("├"+strings.Repeat("─", inner)+"┤"),
		border("│")+renderLine(t.Body, inner, note...)+border("│"),
		border("└"+strings.Repeat("─", inner)+"┘"))
}

// overlay draws box over screen, with its top left corner at column x, row
// y. What doesn't fit in the window is cut off.
func (m model) overlay(screen, box []string, x, y int) string {
	out := append([]string(nil), screen...)
	pad := func(n int) string { return m.theme.Body.Render(strings.Repeat(" ", max(0, n))) }
	for i, b := range box {
		if y+i >= len(out) {
			break
		}
		b = ansi.Truncate(b, max(0, m.width-x), "")
		left := ansi.Truncate(out[y+i], x, "")
		end := x + ansi.StringWidth(b)
		// A wide character cut in two by the box's edge becomes a space.
		right := ""
		if room := m.width - end; room > 0 {
			right = ansi.TruncateLeft(out[y+i], end, "")
			if ansi.StringWidth(right) > room {
				right = ansi.TruncateLeft(out[y+i], end+1, "")
			}
			right = pad(room-ansi.StringWidth(right)) + right
		}
		out[y+i] = left + pad(x-ansi.StringWidth(left)) + b + right
	}
	return strings.Join(out, "\n")
}

// centre is where a box w by h goes in the window.
func (m model) centre(w, h int) (x, y int) {
	return max(0, (m.width-w)/2), max(0, (m.height-h)/2)
}

func segsWidth(segs []seg) int {
	n := 0
	for _, s := range segs {
		n += runewidth.StringWidth(s.text)
	}
	return n
}

// keyNote is a line of keys and what they do, for the bottom of a box.
func (m model) keyNote(pairs ...string) []seg {
	segs := []seg{{" ", lipgloss.NewStyle()}}
	for i := 0; i+1 < len(pairs); i += 2 {
		if i > 0 {
			segs = append(segs, seg{" · ", m.theme.Dim})
		}
		segs = append(segs, seg{pairs[i], m.theme.Label}, seg{" " + pairs[i+1], m.theme.Dim})
	}
	return append(segs, seg{" ", lipgloss.NewStyle()})
}
