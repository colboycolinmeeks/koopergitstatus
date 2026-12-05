// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gitstatus

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/colboycolinmeeks/koopergitstatus/internal/testutil"
)

func TestListFoldersDepth(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{
		"repo1/.git", "repo1/sub", // a repo: never looked inside
		"plain/inner-repo/.git",   // a repo one level down
		"plain/deeper/repo2/.git", // two levels down
		"plain/notrepo",           // a plain folder one level down: not listed
		"Org-tools", "org/a/.git", // sorting: org/a groups under org
		".hidden/repo/.git", // hidden: skipped
	} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cases := map[int]string{
		1: "org,Org-tools,plain,repo1",
		2: "org,org/a,Org-tools,plain,plain/inner-repo,repo1",
		3: "org,org/a,Org-tools,plain,plain/deeper/repo2,plain/inner-repo,repo1",
	}
	for depth, want := range cases {
		fs, err := ListFolders(root, false, depth)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range fs {
			got = append(got, f.Name)
			if f.Name == "plain/inner-repo" && (!f.IsRepo || f.Path != filepath.Join(root, "plain", "inner-repo")) {
				t.Errorf("depth %d: %+v", depth, f)
			}
		}
		if strings.Join(got, ",") != want {
			t.Errorf("depth %d: got %s, want %s", depth, strings.Join(got, ","), want)
		}
	}
}

func TestFetchUpdatesBehind(t *testing.T) {
	_, local := testutil.RemoteWithNewCommit(t)
	st, err := LoadStatus(local, true)
	if err != nil {
		t.Fatal(err)
	}
	if st.Behind != 0 {
		t.Fatalf("before fetch: behind %d, want 0", st.Behind)
	}
	if st.CommitTime.IsZero() || !strings.Contains(st.LastCommit, " first (") {
		t.Errorf("last commit: %q at %v", st.LastCommit, st.CommitTime)
	}
	if err := Fetch(local); err != nil {
		t.Fatal(err)
	}
	st, err = LoadStatus(local, true)
	if err != nil {
		t.Fatal(err)
	}
	if st.Behind != 1 {
		t.Errorf("after fetch: behind %d, want 1", st.Behind)
	}
	if time.Since(st.LastFetch) > time.Minute {
		t.Errorf("LastFetch = %v, want just now", st.LastFetch)
	}
}

// FETCH_HEAD is per worktree, so a linked worktree's last fetch is read
// from its own git dir (its .git is a file pointing there).
func TestLastFetchInWorktree(t *testing.T) {
	_, local := testutil.RemoteWithNewCommit(t)
	wt := filepath.Join(t.TempDir(), "wt")
	testutil.Git(t, local, "worktree", "add", "-q", "-b", "feature", wt)
	if !lastFetch(wt).IsZero() {
		t.Fatal("worktree reported a fetch before any")
	}
	if err := Fetch(wt); err != nil {
		t.Fatal(err)
	}
	if lf := lastFetch(wt); time.Since(lf) > time.Minute {
		t.Errorf("worktree LastFetch = %v, want just now", lf)
	}
}

// Regression test: git status runs the command named by a repository's
// core.fsmonitor setting, so scanning a folder with an untrusted .git could
// run arbitrary code. runGit must turn fsmonitor off.
func TestFsmonitorHookNotRun(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the hook")
	}
	t.Setenv(fsmonitorEnv, "")
	repo := t.TempDir()
	marker := filepath.Join(t.TempDir(), "hook-ran")
	hook := filepath.Join(t.TempDir(), "hook.sh")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "core.fsmonitor", hook}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	if _, err := LoadStatus(repo, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("git status ran the repository's core.fsmonitor command")
	}

	// With the opt-in set, the repository's own setting applies again.
	t.Setenv(fsmonitorEnv, "1")
	LoadStatus(repo, true)
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("with %s=1 the fsmonitor hook should run (sanity check that the test works): %v", fsmonitorEnv, err)
	}
}
