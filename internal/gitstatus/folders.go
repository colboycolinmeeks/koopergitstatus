// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gitstatus

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ListFolders returns the subdirectories of root, sorted by name.
//
// With depth 1 that is every folder directly inside root. A larger depth
// also looks inside the folders that aren't repositories, down to that many
// levels, and adds the repositories it finds there, named by their relative
// path ("org/repo"). Folders below the top level that aren't repositories
// aren't listed, and Kooper Git Status never looks inside a repository.
//
// Symlinks to directories are followed; depth bounds any symlink loop.
// Hidden folders are skipped unless showHidden is set. Only an error
// reading root itself is returned; unreadable folders further down are
// skipped.
func ListFolders(root string, showHidden bool, depth int) ([]Folder, error) {
	var out []Folder
	var walk func(dir, rel string, level int) error
	walk = func(dir, rel string, level int) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := e.Name()
			if !showHidden && strings.HasPrefix(name, ".") {
				continue
			}
			path := filepath.Join(dir, name)
			info, err := os.Stat(path) // follows symlinks
			if err != nil || !info.IsDir() {
				continue
			}
			f := Folder{Name: rel + name, Path: path, IsRepo: IsRepo(path)}
			f.Loaded = !f.IsRepo
			if level == 1 || f.IsRepo {
				out = append(out, f)
			}
			if !f.IsRepo && level < depth {
				walk(path, f.Name+"/", level+1) // errors below the top are skipped
			}
		}
		return nil
	}
	if err := walk(root, "", 1); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return lessName(out[i].Name, out[j].Name) })
	return out, nil
}

// lessName orders relative names level by level, ignoring case, so that
// "org/a" sorts straight after "org" and before "org-tools".
func lessName(a, b string) bool {
	as, bs := strings.Split(strings.ToLower(a), "/"), strings.Split(strings.ToLower(b), "/")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] != bs[i] {
			return as[i] < bs[i]
		}
	}
	return len(as) < len(bs)
}

// IsRepo reports whether dir is the top of a git work tree. A `.git` file
// (rather than directory) is used by worktrees and submodules.
func IsRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// gitDir returns the git directory of the work tree at dir, without running
// git: dir/.git if that is a directory, or the directory a .git file points
// to (worktrees and submodules use a file containing "gitdir: <path>").
// It returns "" if there is none.
func gitDir(dir string) string {
	p := filepath.Join(dir, ".git")
	info, err := os.Stat(p)
	if err != nil {
		return ""
	}
	if info.IsDir() {
		return p
	}
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return ""
	}
	g, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return ""
	}
	g = strings.TrimSpace(g)
	if !filepath.IsAbs(g) {
		g = filepath.Join(dir, g)
	}
	return g
}

// lastFetch returns when the repository at dir was last fetched, from the
// time git last wrote FETCH_HEAD (it does on every fetch, whoever runs it).
// FETCH_HEAD is per worktree, so it lives in the worktree's own git dir.
func lastFetch(dir string) time.Time {
	g := gitDir(dir)
	if g == "" {
		return time.Time{}
	}
	info, err := os.Stat(filepath.Join(g, "FETCH_HEAD"))
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
