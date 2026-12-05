// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package testutil holds helpers shared by the tests of several packages.
package testutil

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// Git runs git in dir with a throwaway identity, failing the test on error.
func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t",
		"-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// NeedGit skips the test if git isn't installed.
func NeedGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
}

// RemoteWithNewCommit returns a root folder holding a clone, "local", of
// a bare remote that has since gained a commit "local" hasn't fetched.
func RemoteWithNewCommit(t *testing.T) (root, local string) {
	t.Helper()
	NeedGit(t)
	root = t.TempDir()
	remotes := t.TempDir()
	bare := filepath.Join(remotes, "remote.git")
	Git(t, remotes, "init", "-q", "--bare", "-b", "main", bare)
	local = filepath.Join(root, "local")
	other := filepath.Join(remotes, "other")
	Git(t, remotes, "clone", "-q", bare, local)
	Git(t, local, "commit", "-q", "--allow-empty", "-m", "first")
	Git(t, local, "push", "-q", "-u", "origin", "main")
	Git(t, remotes, "clone", "-q", bare, other)
	Git(t, other, "commit", "-q", "--allow-empty", "-m", "second")
	Git(t, other, "push", "-q")
	return root, local
}
