// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/colboycolinmeeks/koopergitstatus/internal/terminal"
	"github.com/colboycolinmeeks/koopergitstatus/internal/version"
)

// ---------------------------------------------------------------- update

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clamp()

	case foldersMsg:
		if msg.gen != m.gen {
			return m, nil
		}
		m.err = msg.err
		m.shownGen = msg.gen
		target := m.selectAfter
		if cur, ok := m.selected(); ok && target == "" {
			target = cur.Path
		}
		m.selectAfter = ""
		m.folders = msg.folders
		m.visible = nil
		m.cursor = 0
		m.refilter()
		m.selectPath(target)
		m.clamp()
		var cmds []tea.Cmd
		m.pending = 0
		for _, f := range m.folders {
			if f.IsRepo {
				m.pending++
				cmds = append(cmds, m.loadStatus(m.gen, f.Path))
			}
		}
		return m, tea.Batch(cmds...)

	case statusMsg:
		if msg.gen != m.gen {
			return m, nil
		}
		for i := range m.folders {
			f := &m.folders[i]
			if f.Path != msg.path {
				continue
			}
			if !f.Loaded && m.pending > 0 {
				m.pending--
			}
			f.IsRepo = msg.isRepo
			f.SetStatus(msg.status, msg.err)
			break
		}
		m.refilter()

	case shellDoneMsg:
		if msg.err != nil {
			m.setFlash("shell: "+msg.err.Error(), true)
		}
		// The user may have committed, pulled, etc. Reload that folder.
		return m, m.reload(msg.path)

	case fetchDoneMsg:
		delete(m.fetching, msg.path)
		if msg.all {
			fa := &m.fetchAll
			fa.done++
			if msg.err != nil {
				fa.failed++
				if fa.firstErr == "" {
					fa.firstErr = msg.name + ": " + msg.err.Error()
				}
			}
			if fa.done == fa.total {
				if fa.failed == 0 {
					m.setFlash(fmt.Sprintf("Fetched %d repos", fa.total), false)
				} else {
					m.setFlash(fmt.Sprintf("Fetched %d repos; %d failed (%s)",
						fa.total, fa.failed, fa.firstErr), true)
				}
				m.fetchAll = fetchProgress{}
			}
		} else if msg.err != nil {
			m.setFlash("Fetch failed for "+msg.name+": "+msg.err.Error(), true)
		} else {
			m.setFlash("Fetched "+msg.name, false)
		}
		// Even after a failure: a partial fetch may still have updated refs.
		cmd := m.reload(msg.path)
		if m.branches != nil && m.branches.path == msg.path {
			cmd = tea.Batch(cmd, branchesCmd(msg.path))
		}
		return m, cmd

	case branchesMsg:
		if m.branches != nil && m.branches.path == msg.path {
			m.branches = m.branches.with(msg)
		}

	case switchDoneMsg:
		delete(m.switching, msg.path)
		if msg.err != nil {
			m.setFlash("Could not switch "+msg.name+" to "+msg.branch.Name+": "+msg.err.Error(), true)
		} else {
			m.setFlash(msg.name+" is now on "+msg.branch.Name, false)
		}
		// Even after a failure: a hook can fail once the branch is checked out.
		return m, m.reload(msg.path)

	case tea.MouseMsg:
		// The mouse is only on while the menu is open.
		if m.menu && msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			return m.clickMenu(msg.X, msg.Y)
		}

	case tea.KeyMsg:
		m.flash = ""
		return m.handleKey(msg)
	}
	return m, nil
}

// handleSearchKey handles a key while the search box is open: typing edits
// the search and the list narrows as you type.
func (m model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEsc:
		m.search, m.searching = "", false
	case tea.KeyEnter:
		m.searching = false // keep the search, go back to normal keys
	case tea.KeyBackspace:
		if m.search == "" {
			m.searching = false
		} else {
			r := []rune(m.search)
			m.search = string(r[:len(r)-1])
		}
	case tea.KeyUp:
		m.cursor--
	case tea.KeyDown:
		m.cursor++
	case tea.KeyPgUp:
		m.cursor -= m.listRows()
	case tea.KeyPgDown:
		m.cursor += m.listRows()
	case tea.KeySpace:
		m.search += " "
	case tea.KeyRunes:
		m.search += string(msg.Runes)
	}
	m.refilter()
	return m, nil
}

// fetchOne starts a fetch of one repo, unless one is already running.
func (m *model) fetchOne(path, name string) tea.Cmd {
	if m.fetching[path] {
		m.setFlash("Already fetching "+name, false)
		return nil
	}
	m.fetching[path] = true
	m.setFlash("Fetching "+name+"…", false)
	return m.fetchCmd(path, name, false)
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.menu {
		return m.handleMenuKey(msg)
	}
	if msg.String() == prefixKey { // from every screen
		m.viewer, m.branches, m.searching = nil, nil, false
		m.menu, m.menuMiss = true, ""
		return m, tea.EnableMouseCellMotion
	}
	if m.branches != nil {
		return m.handleBranchesKey(msg)
	}
	if m.viewer != nil {
		return m.handleViewerKey(msg)
	}
	if m.searching {
		return m.handleSearchKey(msg)
	}
	switch msg.String() {
	case "?":
		m.viewer = &textView{title: "Help · " + version.AppName + " " + version.Version, lines: helpLines()}
	case "w":
		m.viewer = &textView{title: "What's new in " + version.AppName + " " + version.Version, lines: version.WhatsNew()}
	case "q", "ctrl+c":
		return m, tea.Quit
	case "esc":
		// Clears the search if there is one; otherwise only dismisses the
		// message (done above for every key). esc means "back" or "cancel"
		// in most terminal programs, so it doesn't quit: pressing it by
		// habit would lose your place.
		if m.search != "" {
			m.search = ""
			m.refilter()
		}
	case "/":
		m.searching = true
	case "S":
		m.sortBy = (m.sortBy + 1) % sortCount
		m.refilter()
		m.setFlash("Sorted by "+m.sortBy.String(), false)
	case "F":
		f, ok := m.selected()
		switch {
		case !ok:
		case !f.IsRepo:
			m.setFlash(f.Name+" is not a git repository", true)
		default:
			cmd := m.fetchOne(f.Path, f.Name)
			return m, cmd
		}
	case "b":
		f, ok := m.selected()
		switch {
		case !ok:
		case !f.IsRepo:
			m.setFlash(f.Name+" is not a git repository", true)
		case m.switching[f.Path]:
			m.setFlash("Still switching "+f.Name, false)
		default:
			m.branches = &branchesView{path: f.Path, name: f.Name}
			return m, branchesCmd(f.Path)
		}
	case "ctrl+f":
		if m.fetchAll.total > 0 {
			m.setFlash("Already fetching all repos", false)
			break
		}
		var cmds []tea.Cmd
		for _, f := range m.folders {
			if f.IsRepo && !m.fetching[f.Path] {
				m.fetching[f.Path] = true
				cmds = append(cmds, m.fetchCmd(f.Path, f.Name, true))
			}
		}
		if len(cmds) == 0 {
			m.setFlash("No repositories to fetch", false)
			break
		}
		m.fetchAll.total = len(cmds)
		m.setFlash(fmt.Sprintf("Fetching %d repos…", len(cmds)), false)
		return m, tea.Batch(cmds...)
	case "up", "k":
		m.cursor--
	case "down", "j":
		m.cursor++
	case "pgup", "ctrl+u":
		m.cursor -= m.listRows()
	case "pgdown", "ctrl+d":
		m.cursor += m.listRows()
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = len(m.visible) - 1
	case "left", "h", "backspace", "u":
		parent := filepath.Dir(m.root)
		if parent == m.root {
			m.setFlash("Already at the top of the filesystem", true)
			break
		}
		return m, m.changeDir(parent, m.root)
	case "right", "l":
		if f, ok := m.selected(); ok {
			return m, m.changeDir(f.Path, "")
		}
	case "r":
		m.setFlash("Refreshing…", false)
		return m, m.scan()
	case "f":
		m.filter = (m.filter + 1) % filterCount
		m.refilter()
	case "c":
		m.theme = nextTheme(m.theme)
		m.setFlash("Colours: "+m.theme.Name+" (start with -theme "+m.theme.Name+" or set KOOPERGITSTATUS_THEME to keep it)", false)
	case "a":
		m.showHidden = !m.showHidden
		return m, m.scan()
	case "enter", "s":
		if f, ok := m.selected(); ok {
			path := f.Path
			return m, tea.Exec(&terminal.ShellCommand{Dir: path}, func(err error) tea.Msg {
				return shellDoneMsg{path: path, err: err}
			})
		}
	case "t", "o":
		if f, ok := m.selected(); ok {
			if err := terminal.OpenWindow(f.Path); err != nil {
				m.setFlash("Could not open terminal: "+err.Error(), true)
			} else {
				m.setFlash("Opened a new terminal in "+f.Name, false)
			}
		}
	}
	m.clamp()
	return m, nil
}
