// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package ui is the interactive screen: a Bubble Tea model that lists the
// folders, loads their statuses in the background and reacts to keys.
package ui

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/colboycolinmeeks/koopergitstatus/internal/gitstatus"
	"github.com/colboycolinmeeks/koopergitstatus/internal/version"
)

// ---------------------------------------------------------------- messages

type foldersMsg struct {
	gen     int
	folders []gitstatus.Folder
	err     error
}

type statusMsg struct {
	gen    int
	path   string
	isRepo bool
	status gitstatus.RepoStatus
	err    error
}

type shellDoneMsg struct {
	path string
	err  error
}

type fetchDoneMsg struct {
	path, name string
	all        bool // part of a ctrl+f "fetch all"
	err        error
}

type branchesMsg struct {
	path     string
	branches []gitstatus.Branch
	err      error
}

type switchDoneMsg struct {
	path, name string
	branch     gitstatus.Branch
	err        error
}

// ---------------------------------------------------------------- model

type fetchProgress struct {
	total, done, failed int
	firstErr            string // the first failure, "name: message"
}

type model struct {
	theme      Theme
	root       string
	showHidden bool
	depth      int // levels of folders to look in for repos; see ListFolders
	filter     filterMode
	sortBy     sortMode
	search     string // only folders whose name contains this are shown
	searching  bool   // keys are going to the search box

	folders []gitstatus.Folder
	visible []int // indices into folders that pass the filter
	cursor  int   // index into visible
	offset  int   // first visible row shown

	gen      int               // bumped on every rescan; results from older scans are dropped
	shownGen int               // gen of the folder list currently shown
	pending  int               // repos whose status is still loading
	lim      gitstatus.Limiter // limits concurrent git processes

	fetching map[string]bool   // paths with a git fetch running
	fetchLim gitstatus.Limiter // limits fetches; separate, so status loads don't wait on the network
	fetchAll fetchProgress     // progress of a ctrl+f "fetch all"

	switching map[string]bool // paths with a git switch running

	selectAfter string // folder to select once the next scan arrives

	width, height int
	viewer        *textView     // help or what's new, shown over the list; nil if none
	menu          bool          // the menu (ctrl+\) is open over the list
	menuMiss      string        // the last key pressed that isn't in the menu
	branches      *branchesView // a repo's branches, shown over the list; nil if none
	err           error
	flash         string
	flashErr      bool
}

// New returns the interactive model listing the folders in root, looking
// depth levels deep for repositories (see gitstatus.ListFolders). Run it
// with tea.NewProgram.
func New(root string, showHidden bool, depth int, theme Theme) tea.Model {
	m := newModel(root, showHidden, theme)
	m.depth = max(1, depth)
	return m
}

func newModel(root string, showHidden bool, theme Theme) model {
	return model{
		theme:      theme,
		root:       root,
		showHidden: showHidden,
		depth:      1,
		lim:        gitstatus.NewLimiter(),
		fetching:   map[string]bool{},
		fetchLim:   gitstatus.NewLimiter(),
		switching:  map[string]bool{},
		gen:        1,
		width:      80,
		height:     24,
		// The opening screen says which version is running, and how to
		// see what's new in it. Any key clears it.
		flash: version.AppName + " " + version.String() + " · ctrl+\\ menu · w what's new · ? help",
	}
}

// Init starts the first scan. It must not change the model: Bubble Tea
// discards any change made here, so the scan uses the gen set in newModel.
func (m model) Init() tea.Cmd { return m.scanCmd() }

// scan starts a new scan, invalidating any results still in flight.
func (m *model) scan() tea.Cmd {
	m.gen++
	return m.scanCmd()
}

func (m model) scanCmd() tea.Cmd {
	gen, root, hidden, depth := m.gen, m.root, m.showHidden, m.depth
	return func() tea.Msg {
		f, err := gitstatus.ListFolders(root, hidden, depth)
		return foldersMsg{gen: gen, folders: f, err: err}
	}
}

func (m model) loadStatus(gen int, path string) tea.Cmd {
	lim := m.lim
	return func() tea.Msg {
		var msg statusMsg
		lim.Do(func() {
			msg = statusMsg{gen: gen, path: path, isRepo: gitstatus.IsRepo(path)}
			if msg.isRepo {
				msg.status, msg.err = gitstatus.LoadStatus(path, true)
			}
		})
		return msg
	}
}

func (m model) fetchCmd(path, name string, all bool) tea.Cmd {
	lim := m.fetchLim
	return func() tea.Msg {
		var err error
		lim.Do(func() { err = gitstatus.Fetch(path) })
		return fetchDoneMsg{path: path, name: name, all: all, err: err}
	}
}

// reload marks the folder at path as loading and returns the command that
// reads its status again, or nil if it isn't in the current listing.
func (m *model) reload(path string) tea.Cmd {
	for i := range m.folders {
		if m.folders[i].Path == path {
			if m.folders[i].Loaded {
				m.folders[i].Loaded = false
				m.pending++
			}
			return m.loadStatus(m.gen, path)
		}
	}
	return nil
}

// matches reports whether f's name contains the search text, ignoring case.
func (m model) matches(f gitstatus.Folder) bool {
	return m.search == "" || strings.Contains(strings.ToLower(f.Name), strings.ToLower(m.search))
}

func (m model) selected() (gitstatus.Folder, bool) {
	if m.cursor < 0 || m.cursor >= len(m.visible) {
		return gitstatus.Folder{}, false
	}
	return m.folders[m.visible[m.cursor]], true
}

// refilter rebuilds the visible list (filtered, searched and sorted),
// keeping the same folder selected if it is still shown. If it is now
// hidden (in "needs attention" mode, a repo that turned out clean), the
// folder that takes its place is selected: the next one down, or the last
// one if it was at the bottom. The cursor stays where the user was working
// instead of jumping to the top.
func (m *model) refilter() {
	cur := -1 // index into m.folders of the selected folder
	if m.cursor >= 0 && m.cursor < len(m.visible) {
		cur = m.visible[m.cursor]
	}
	m.visible = m.visible[:0]
	for i, f := range m.folders {
		if m.filter.keep(f) && m.matches(f) {
			m.visible = append(m.visible, i)
		}
	}
	sort.Slice(m.visible, func(i, j int) bool { return m.less(m.visible[i], m.visible[j]) })
	m.cursor = 0
	if cur >= 0 {
		// The selected folder if it is still shown, else the first one
		// that sorts after it: exactly where it would be.
		m.cursor = sort.Search(len(m.visible), func(k int) bool { return !m.less(m.visible[k], cur) })
	}
	m.clamp()
}

func (m *model) selectPath(path string) {
	for vi, fi := range m.visible {
		if m.folders[fi].Path == path {
			m.cursor = vi
			return
		}
	}
}

func (m *model) clamp() {
	if m.cursor >= len(m.visible) {
		m.cursor = len(m.visible) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	rows := m.listRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	if maxOff := len(m.visible) - rows; m.offset > maxOff {
		m.offset = max(0, maxOff)
	}
}

// changeDir makes dir the folder being listed and selects the child
// called selectPath (if any) once it has been scanned.
func (m *model) changeDir(dir, selectPath string) tea.Cmd {
	m.root = dir
	m.selectAfter = selectPath
	m.folders, m.visible = nil, nil
	m.cursor, m.offset, m.pending = 0, 0, 0
	m.err = nil
	m.search, m.searching = "", false // names differ in the new folder
	return m.scan()
}

func (m *model) setFlash(msg string, isErr bool) {
	m.flash, m.flashErr = msg, isErr
}
