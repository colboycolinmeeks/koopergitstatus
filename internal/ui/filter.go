// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import "github.com/colboycolinmeeks/koopergitstatus/internal/gitstatus"

// ---------------------------------------------------------------- filters

type filterMode int

const (
	filterAll filterMode = iota
	filterRepos
	filterAttention
	filterCount
)

func (f filterMode) String() string {
	return [...]string{"all folders", "repos only", "needs attention"}[f]
}

func (f filterMode) keep(fd gitstatus.Folder) bool {
	switch f {
	case filterRepos:
		return fd.IsRepo
	case filterAttention:
		return fd.IsRepo && fd.NeedsAttention()
	}
	return true
}

// ---------------------------------------------------------------- sorting

type sortMode int

const (
	sortName   sortMode = iota
	sortStatus          // most in need of attention first
	sortCommit          // most recent commit first
	sortCount
)

func (s sortMode) String() string {
	return [...]string{"name", "status", "last commit"}[s]
}

// statusRank orders folders for sortStatus: what most needs doing first,
// then repos still loading, then the ones with nothing to do.
func statusRank(f gitstatus.Folder) int {
	label, _ := f.Label()
	switch label {
	case "error", "conflicts":
		return 0
	case "uncommitted":
		return 1
	case "diverged":
		return 2
	case "unpushed":
		return 3
	case "behind":
		return 4
	case "checking…":
		return 5
	case "no commits":
		return 6
	case "clean":
		return 7
	}
	return 8 // not a repo
}

// less orders two folders (indices into m.folders) for display. Ties fall
// back to name order, which is the order of m.folders, so this is a strict
// total order and refilter can binary-search it.
func (m model) less(a, b int) bool {
	fa, fb := m.folders[a], m.folders[b]
	switch m.sortBy {
	case sortStatus:
		if ra, rb := statusRank(fa), statusRank(fb); ra != rb {
			return ra < rb
		}
	case sortCommit:
		// Newest first; no commit time (not a repo, no commits, not
		// loaded yet) sorts last.
		if ta, tb := fa.Status.CommitTime, fb.Status.CommitTime; !ta.Equal(tb) {
			return ta.After(tb)
		}
	}
	return a < b
}
