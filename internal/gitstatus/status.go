// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package gitstatus finds the folders inside a directory, tells which are
// git repositories, and reads each repository's status by running git.
package gitstatus

import "time"

// Folder is one subdirectory of the scanned root.
type Folder struct {
	Name   string // path relative to the root, with "/" between levels
	Path   string
	IsRepo bool
	Loaded bool   // status has been fetched (always true for non-repos)
	Err    string // git error, if the status could not be read
	Status RepoStatus
}

// FileChange is one entry from `git status`.
type FileChange struct {
	Code string // two-letter XY code, e.g. "M.", ".M", "??", "UU"
	Path string
}

// RepoStatus is the parsed result of `git status --porcelain=v2 --branch`.
type RepoStatus struct {
	Branch       string // branch name, or "" when detached
	Detached     bool
	OID          string // current commit, or "" when there are no commits yet
	Upstream     string // e.g. "origin/main", "" if none
	UpstreamGone bool   // upstream configured, but the remote branch does not exist
	Ahead        int
	Behind       int
	Staged       int
	Modified     int
	Untracked    int
	Conflicts    int
	Stashes      int
	Files        []FileChange
	LastCommit   string    // "abc1234 subject (2 days ago)"; only when asked for
	CommitTime   time.Time // when the last commit was made; only when asked for
	LastFetch    time.Time // when the repo was last fetched; zero if never
}

// SetStatus records the result of LoadStatus.
func (f *Folder) SetStatus(st RepoStatus, err error) {
	f.Loaded, f.Status, f.Err = true, st, ""
	if err != nil {
		f.Err = err.Error()
	}
}

// Dirty reports whether the working tree or index has any changes.
func (s RepoStatus) Dirty() bool {
	return s.Staged+s.Modified+s.Untracked+s.Conflicts > 0
}
