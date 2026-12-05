// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/colboycolinmeeks/koopergitstatus/internal/gitstatus"
)

// Theme holds every style used on screen. Styles applied to a piece of a
// line only need a foreground: the background comes from the line's base
// style (Body, Bar or Selected).
type Theme struct {
	Name string

	Body      lipgloss.Style // list and detail lines
	Bar       lipgloss.Style // title bar and footer bar
	BarAccent lipgloss.Style // program name in the title, hot keys in the footer
	BarDim    lipgloss.Style // secondary text in the bars
	Header    lipgloss.Style // column headings
	Label     lipgloss.Style // "Branch:", "Last commit:" in the detail pane
	Selected  lipgloss.Style // the whole current row
	Accent    lipgloss.Style // folder name in the detail pane
	Dim       lipgloss.Style // paths, hints, folders that aren't repos
	Rule      lipgloss.Style // line between the list and the detail pane
	RuleChar  string
	Message   lipgloss.Style // flash messages
	Error     lipgloss.Style // errors
	Changes   lipgloss.Style // CHANGES column

	// Status labels.
	Clean, Dirty, Ahead, Behind, Bad, Muted lipgloss.Style

	// The two columns of a file's XY status code.
	Staged, Unstaged lipgloss.Style
}

func (t Theme) status(k gitstatus.Kind) lipgloss.Style {
	return [...]lipgloss.Style{t.Muted, t.Clean, t.Dirty, t.Ahead, t.Behind, t.Bad}[k]
}

const DefaultTheme = "blue"

var themes = map[string]func() Theme{
	"blue": blueTheme,
	"bw":   bwTheme,
}

func ThemeNames() []string {
	var names []string
	for n := range themes {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func LookupTheme(name string) (Theme, error) {
	if name == "" {
		name = DefaultTheme
	}
	f, ok := themes[strings.ToLower(name)]
	if !ok {
		return Theme{}, fmt.Errorf("unknown theme %q (have: %s)", name, strings.Join(ThemeNames(), ", "))
	}
	return f(), nil
}

// nextTheme returns the theme after t, in name order.
func nextTheme(t Theme) Theme {
	names := ThemeNames()
	for i, n := range names {
		if n == t.Name {
			return themes[names[(i+1)%len(names)]]()
		}
	}
	return themes[DefaultTheme]()
}

// blueTheme uses kooperedit's palette, after QEdit's classic DOS look:
// white on blue, black-on-cyan bars, white-on-green selection, yellow
// titles. Colours come from the fixed part of the 256-colour palette
// (16-255), which terminal colour schemes don't remap.
func blueTheme() Theme {
	c := func(n int) lipgloss.Color { return lipgloss.Color(fmt.Sprint(n)) }
	var (
		black     = c(16)
		white     = c(231)
		blue      = c(21)
		green     = c(28)
		cyan      = c(30)
		lightcyan = c(123)
		maroon    = c(88)
		yellow    = c(227)
		silver    = c(250)
		lime      = c(46)
		orange    = c(215) // 208 is only 3.6:1 on blue; 215 is 4.7:1
	)
	fg := func(col lipgloss.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(col) }
	alert := lipgloss.NewStyle().Foreground(white).Background(maroon).Bold(true)
	return Theme{
		Name:      "blue",
		Body:      lipgloss.NewStyle().Foreground(white).Background(blue),
		Bar:       lipgloss.NewStyle().Foreground(black).Background(cyan),
		BarAccent: fg(black).Bold(true), // maroon on cyan was 2.4:1; bold black is 4.8:1
		BarDim:    fg(black),
		Header:    fg(yellow).Bold(true),
		Label:     fg(yellow).Bold(true),
		Selected:  lipgloss.NewStyle().Foreground(white).Background(green).Bold(true),
		Accent:    fg(yellow).Bold(true),
		Dim:       fg(silver),
		Rule:      fg(white),
		RuleChar:  "═",
		Message:   fg(white).Bold(true),
		Error:     alert,
		Changes:   fg(yellow),
		Clean:     fg(lime),
		Dirty:     fg(yellow).Bold(true),
		Ahead:     fg(lightcyan),
		Behind:    fg(orange),
		Bad:       alert,
		Muted:     fg(silver),
		Staged:    fg(lime),
		Unstaged:  fg(orange),
	}
}

// bwTheme sets no colours at all: everything is drawn in the terminal's own
// text colour on its own background, told apart with bold, underline and
// reverse video. The 16 basic colours can't be used: colour schemes remap
// them freely, and in many "bright black" (gray) is the background colour
// and yellow or cyan vanish on a light background, which hid text. Without
// colours the text is readable on every scheme, light or dark.
func bwTheme() Theme {
	plain := lipgloss.NewStyle()
	bold := plain.Bold(true)
	bar := plain.Reverse(true)
	return Theme{
		Name:      "bw",
		Body:      plain,
		Bar:       bar,
		BarAccent: bold,
		BarDim:    plain,
		Header:    bold.Underline(true),
		Label:     bold,
		Selected:  bar.Bold(true),
		Accent:    bold.Underline(true),
		Dim:       plain,
		Rule:      plain,
		RuleChar:  "─",
		Message:   bold,
		Error:     bar.Bold(true),
		Changes:   plain,
		Clean:     plain,
		Dirty:     bold,
		Ahead:     bold,
		Behind:    bold,
		Bad:       bold.Underline(true),
		Muted:     plain,
		Staged:    bold,
		Unstaged:  plain,
	}
}
