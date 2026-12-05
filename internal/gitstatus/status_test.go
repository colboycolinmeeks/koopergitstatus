// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gitstatus

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestParseStatus(t *testing.T) {
	out := []byte(`# branch.oid 1234567890abcdef1234567890abcdef12345678
# branch.head main
# branch.upstream origin/main
# branch.ab +2 -1
# stash 3
1 M. N... 100644 100644 100644 aaa bbb staged.go
1 .M N... 100644 100644 100644 aaa bbb modified file.go
1 MM N... 100644 100644 100644 aaa bbb both.go
2 R. N... 100644 100644 100644 aaa bbb R100 new.go	old.go
u UU N... 100644 100644 100644 100644 aaa bbb ccc conflict.go
? untracked.txt
`)
	s := ParseStatus(out)

	checks := []struct {
		name      string
		got, want any
	}{
		{"branch", s.Branch, "main"},
		{"upstream", s.Upstream, "origin/main"},
		{"ahead", s.Ahead, 2},
		{"behind", s.Behind, 1},
		{"stashes", s.Stashes, 3},
		{"staged", s.Staged, 3},     // staged.go, both.go, rename
		{"modified", s.Modified, 2}, // modified file.go, both.go
		{"untracked", s.Untracked, 1},
		{"conflicts", s.Conflicts, 1},
		{"files", len(s.Files), 6},
		{"path with space", s.Files[1].Path, "modified file.go"},
		{"rename", s.Files[3].Path, "old.go → new.go"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestParseStatusDetachedAndInitial(t *testing.T) {
	s := ParseStatus([]byte("# branch.oid (initial)\n# branch.head (detached)\n"))
	if !s.Detached || s.OID != "" || s.Dirty() {
		t.Errorf("unexpected status: %+v", s)
	}
}

func TestScanRealRepos(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	mkdir := func(name string) string {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	git := func(dir string, args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir,
			"-c", "user.name=t", "-c", "user.email=t@example.com",
			"-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	mkdir("plain")
	mkdir(".hidden")
	clean := mkdir("clean")
	git(clean, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(clean, "a.txt"), []byte("a"), 0o644)
	git(clean, "add", ".")
	git(clean, "commit", "-q", "-m", "first")

	dirty := mkdir("dirty")
	git(dirty, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dirty, "new.txt"), []byte("x"), 0o644)

	// A nested repo two levels down must not be reported.
	nested := mkdir("plain/deeper")
	git(nested, "init", "-q")

	folders, err := ListFolders(root, false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(folders) != 3 {
		t.Fatalf("got %d folders, want 3 (hidden skipped): %+v", len(folders), folders)
	}
	byName := map[string]Folder{}
	for _, f := range folders {
		byName[f.Name] = f
	}
	if byName["plain"].IsRepo {
		t.Error("plain should not be a repo")
	}

	st, err := LoadStatus(clean, true)
	if err != nil {
		t.Fatal(err)
	}
	if st.Dirty() || st.Branch != "main" || st.LastCommit == "" {
		t.Errorf("clean repo: %+v", st)
	}

	// Without the last commit, git log isn't run but the status is the same.
	st, err = LoadStatus(clean, false)
	if err != nil {
		t.Fatal(err)
	}
	if st.Dirty() || st.Branch != "main" || st.OID == "" || st.LastCommit != "" {
		t.Errorf("clean repo without last commit: %+v", st)
	}

	st, err = LoadStatus(dirty, true)
	if err != nil {
		t.Fatal(err)
	}
	if st.Untracked != 1 || st.OID != "" {
		t.Errorf("dirty repo: %+v", st)
	}

	if all, _ := ListFolders(root, true, 1); len(all) != 4 {
		t.Errorf("with hidden: got %d folders, want 4", len(all))
	}
}

func TestParseStatusUpstreamGone(t *testing.T) {
	s := ParseStatus([]byte("# branch.oid (initial)\n# branch.head main\n# branch.upstream origin/main\n"))
	if !s.UpstreamGone {
		t.Errorf("expected UpstreamGone: %+v", s)
	}
}

// Regression test: when git is killed at the timeout but a process it
// started still holds stdout open (a git-lfs filter, an fsmonitor hook),
// runGit must still return promptly instead of waiting for that process.
func TestRunGitTimeoutWithLingeringChild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as a fake git")
	}
	bin := t.TempDir()
	fake := "#!/bin/sh\nsleep 10 &\nsleep 10\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	// Long enough for the script to start its background child (a new
	// executable's first launch can be slow, e.g. macOS checking it).
	old := gitTimeout
	gitTimeout = time.Second
	defer func() { gitTimeout = old }()

	start := time.Now()
	_, err := runGit(t.TempDir(), "status")
	if elapsed := time.Since(start); elapsed > 6*time.Second {
		t.Errorf("runGit took %v; it should give up soon after the timeout", elapsed)
	}
	if err == nil || err.Error() != "git timed out" {
		t.Errorf("got error %v, want \"git timed out\"", err)
	}
}
