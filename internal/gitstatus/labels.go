// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gitstatus

import (
	"fmt"
	"strings"
)

// Kind is what a status label means, so each colour theme can colour it.
type Kind int

const (
	KindMuted Kind = iota
	KindClean
	KindDirty
	KindAhead
	KindBehind
	KindBad
)

// Label is the STATUS text for f, shown in the list and in -p and -json
// output, and what kind of state it describes.
func (f Folder) Label() (string, Kind) {
	s := f.Status
	switch {
	case !f.IsRepo:
		return "not a repo", KindMuted
	case !f.Loaded:
		return "checking…", KindMuted
	case f.Err != "":
		return "error", KindBad
	case s.Conflicts > 0:
		return "conflicts", KindBad
	case s.Dirty():
		return "uncommitted", KindDirty
	case s.Ahead > 0 && s.Behind > 0:
		return "diverged", KindBehind
	case s.Ahead > 0:
		return "unpushed", KindAhead
	case s.Behind > 0:
		return "behind", KindBehind
	case s.OID == "":
		return "no commits", KindMuted
	}
	return "clean", KindClean
}

// NeedsAttention reports whether f is a repository with something to do:
// changes, commits to push or pull, or an error. Repositories whose status
// hasn't loaded yet count, so they aren't hidden before it is known.
func (f Folder) NeedsAttention() bool {
	if !f.Loaded {
		return true
	}
	s := f.Status
	return f.Err != "" || s.Dirty() || s.Ahead > 0 || s.Behind > 0
}

// BranchName is the branch, or "@" and the short commit when detached.
func (s RepoStatus) BranchName() string {
	if s.Detached {
		if len(s.OID) >= 7 {
			return "@" + s.OID[:7]
		}
		return "(detached)"
	}
	return s.Branch
}

// SyncText is the SYNC column: how the branch compares with its upstream.
func (s RepoStatus) SyncText() string {
	if s.Upstream == "" {
		return "no remote"
	}
	if s.UpstreamGone {
		return "gone"
	}
	if s.Ahead == 0 && s.Behind == 0 {
		return "✓ synced"
	}
	var parts []string
	if s.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("↑%d", s.Ahead))
	}
	if s.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d", s.Behind))
	}
	return strings.Join(parts, " ")
}

// ChangesText is the CHANGES column: +staged ~modified ?untracked !conflicts.
func (s RepoStatus) ChangesText() string {
	var parts []string
	if s.Staged > 0 {
		parts = append(parts, fmt.Sprintf("+%d", s.Staged))
	}
	if s.Modified > 0 {
		parts = append(parts, fmt.Sprintf("~%d", s.Modified))
	}
	if s.Untracked > 0 {
		parts = append(parts, fmt.Sprintf("?%d", s.Untracked))
	}
	if s.Conflicts > 0 {
		parts = append(parts, fmt.Sprintf("!%d", s.Conflicts))
	}
	return strings.Join(parts, " ")
}
