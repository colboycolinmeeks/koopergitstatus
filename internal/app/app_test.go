// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/colboycolinmeeks/koopergitstatus/internal/gitstatus"
	"github.com/colboycolinmeeks/koopergitstatus/internal/version"
)

// The -p table is parsed by scripts, so its exact layout is pinned here.
// If this test fails because the format changed on purpose, update the
// expected table and mention the change in the release notes.
func TestWriteTable(t *testing.T) {
	folders := []gitstatus.Folder{
		{Name: "api", IsRepo: true, Loaded: true, Status: gitstatus.RepoStatus{
			Branch: "main", OID: "abc", Upstream: "origin/main"}},
		{Name: "docs", IsRepo: true, Loaded: true, Status: gitstatus.RepoStatus{
			Branch: "main", OID: "abc", Upstream: "origin/main", Ahead: 2, Behind: 1}},
		{Name: "a-folder-name-longer-than-forty-characters-in-all", IsRepo: false, Loaded: true},
		{Name: "broken", IsRepo: true, Loaded: true, Err: "not a git repository"},
		{Name: "website", IsRepo: true, Loaded: true, Status: gitstatus.RepoStatus{
			Detached: true, OID: "1234567890abcdef", Staged: 1, Modified: 2, Untracked: 3}},
		{Name: "fresh", IsRepo: true, Loaded: true, Status: gitstatus.RepoStatus{Branch: "main"}},
	}
	want := `FOLDER                                    BRANCH              SYNC        CHANGES           STATUS
api                                       main                ✓ synced                      clean
docs                                      main                ↑2 ↓1                         diverged
a-folder-name-longer-than-forty-charact…                                                    not a repo
broken                                                                                      error: not a git repository
website                                   @1234567            no remote   +1 ~2 ?3          uncommitted
fresh                                     main                no remote                     no commits
`
	var buf bytes.Buffer
	if err := writeTable(&buf, folders); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != want {
		t.Errorf("table changed.\ngot:\n%s\nwant:\n%s", got, want)
	}
}

// runArgs calls run and returns its exit code and output.
func runArgs(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestRunExitCodes(t *testing.T) {
	t.Setenv("KOOPERGITSTATUS_THEME", "")
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		args   []string
		code   int
		stdout string // substring expected on stdout
		stderr string // substring expected on stderr
	}{
		{"version", []string{"-version"}, exitOK, "Kooper Git Status " + version.Version, ""},
		{"--version", []string{"--version"}, exitOK, "  Release:     " + version.ReleaseName(), ""},
		{"help", []string{"-h"}, exitOK, "", "Usage: kgs"},
		{"unknown flag", []string{"-nope"}, exitUsage, "", "flag provided but not defined"},
		{"too many args", []string{"a", "b"}, exitUsage, "", "Usage: kgs"},
		// Regression test: -p used to return before the theme was checked.
		{"bad theme with -p", []string{"-p", "-theme", "nope", dir}, exitUsage, "", `unknown theme "nope"`},
		{"missing dir", []string{"-p", filepath.Join(dir, "missing")}, exitError, "", "no such file"},
		{"not a dir", []string{"-p", file}, exitError, "", "is not a directory"},
		{"print empty dir", []string{"-p", dir}, exitOK, "FOLDER", ""},
	}
	for _, c := range cases {
		code, out, errOut := runArgs(c.args...)
		if code != c.code {
			t.Errorf("%s: exit code %d, want %d (stderr: %q)", c.name, code, c.code, errOut)
		}
		if !strings.Contains(out, c.stdout) {
			t.Errorf("%s: stdout %q does not contain %q", c.name, out, c.stdout)
		}
		if !strings.Contains(errOut, c.stderr) {
			t.Errorf("%s: stderr %q does not contain %q", c.name, errOut, c.stderr)
		}
	}
}

// End to end: -p against real repositories.
func TestRunPrintRealRepos(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("KOOPERGITSTATUS_THEME", "")
	root := t.TempDir()
	for _, d := range []string{"plain", "repo"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	repo := filepath.Join(root, "repo")
	if out, err := exec.Command("git", "-C", repo, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(repo, "new.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := runArgs("-p", root)
	if code != exitOK {
		t.Fatalf("exit code %d, stderr: %s", code, errOut)
	}
	want := `FOLDER  BRANCH              SYNC        CHANGES           STATUS
plain                                                     not a repo
repo    main                no remote   ?1                uncommitted
`
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}
