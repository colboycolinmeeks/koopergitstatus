// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gitstatus

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// switchTimeout bounds `git switch`. It is long because killing git half
// way through writing files leaves the work tree in a mess and index.lock
// behind; it is only there so that a hung filter can't run for ever.
const switchTimeout = 10 * time.Minute

// Branch is a local branch, or a remote one with no local branch of the
// same name yet.
type Branch struct {
	Name         string // the local name: "main", also for origin/main
	Remote       string // "origin" for a remote branch, "" for a local one
	Current      bool   // checked out now
	Upstream     string // local branches: "origin/main", "" if none
	UpstreamGone bool
	Ahead        int
	Behind       int
	When         string // when its last commit was made, "2 days ago"
	Subject      string // its last commit's subject
}

// Display is the branch as git names it: "main", or "origin/main".
func (b Branch) Display() string {
	if b.Remote != "" {
		return b.Remote + "/" + b.Name
	}
	return b.Name
}

// SyncText is how the branch compares with its upstream, as in the list's
// SYNC column, or "remote" for a remote branch.
func (b Branch) SyncText() string {
	if b.Remote != "" {
		return "remote"
	}
	return RepoStatus{Upstream: b.Upstream, UpstreamGone: b.UpstreamGone,
		Ahead: b.Ahead, Behind: b.Behind}.SyncText()
}

// branchFormat is one line per ref, its fields separated by NULs.
const branchFormat = "%(refname)%00%(HEAD)%00%(symref)%00%(upstream:short)%00" +
	"%(upstream:track,nobracket)%00%(committerdate:relative)%00%(contents:subject)"

// Branches lists the branches of the repository at dir: the local ones,
// then the remote ones that have no local branch of the same name, each
// with the most recent commit first. Remote branches are those the last
// fetch or pull brought in.
func Branches(dir string) ([]Branch, error) {
	out, err := runGit(dir, "for-each-ref", "--sort=-committerdate",
		"--format="+branchFormat, "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	return parseBranches(string(out)), nil
}

func parseBranches(out string) []Branch {
	var local, remote []Branch
	have := map[string]bool{} // local branch names
	for _, line := range strings.Split(out, "\n") {
		f := strings.SplitN(line, "\x00", 7)
		if len(f) != 7 {
			continue
		}
		b := Branch{Current: f[1] == "*", When: f[5], Subject: f[6]}
		if name, ok := strings.CutPrefix(f[0], "refs/heads/"); ok {
			b.Name, b.Upstream = name, f[3]
			b.UpstreamGone, b.Ahead, b.Behind = parseTrack(f[4])
			have[name] = true
			local = append(local, b)
			continue
		}
		name, ok := strings.CutPrefix(f[0], "refs/remotes/")
		if !ok || f[2] != "" { // origin/HEAD only points to another branch
			continue
		}
		if b.Remote, b.Name, ok = strings.Cut(name, "/"); ok {
			remote = append(remote, b)
		}
	}
	for _, b := range remote {
		if !have[b.Name] {
			local = append(local, b)
		}
	}
	return local
}

// parseTrack parses %(upstream:track,nobracket): "", "gone", "ahead 1",
// "behind 2" or "ahead 1, behind 2".
func parseTrack(s string) (gone bool, ahead, behind int) {
	for _, p := range strings.Split(s, ", ") {
		word, n, _ := strings.Cut(p, " ")
		switch word {
		case "gone":
			gone = true
		case "ahead":
			ahead, _ = strconv.Atoi(n)
		case "behind":
			behind, _ = strconv.Atoi(n)
		}
	}
	return gone, ahead, behind
}

// Switch checks out b in the repository at dir. For a remote branch it
// makes a local branch of the same name that tracks it. It never forces:
// git refuses if uncommitted changes would be overwritten, and that is the
// error returned.
func Switch(dir string, b Branch) error {
	// git won't create such a name, but a crafted .git folder can hold one,
	// and git would read it as an option: `git switch -f` drops changes.
	if b.Name == "" || strings.HasPrefix(b.Name, "-") {
		return errors.New("not a valid branch name: " + b.Name)
	}
	args := []string{"switch", "--quiet", "--no-guess", b.Name}
	if b.Remote != "" {
		args = []string{"switch", "--quiet", "-c", b.Name, "--track", "refs/remotes/" + b.Display()}
	}
	_, err := runGitWith(dir, switchTimeout, true, args...)
	if err != nil {
		return errors.New(strings.TrimPrefix(err.Error(), "error: "))
	}
	return nil
}
