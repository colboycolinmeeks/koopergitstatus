// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/colboycolinmeeks/koopergitstatus/internal/gitstatus"
)

func TestWriteJSON(t *testing.T) {
	fetched := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	folders := []gitstatus.Folder{
		{Name: "api", Path: "/x/api", IsRepo: true, Loaded: true, Status: gitstatus.RepoStatus{
			Branch: "main", OID: "abc123", Upstream: "origin/main", Ahead: 2, Modified: 1,
			LastFetch: fetched, Files: []gitstatus.FileChange{{Code: ".M", Path: "main.go"}}}},
		{Name: "notes", Path: "/x/notes", Loaded: true},
		{Name: "broken", Path: "/x/broken", IsRepo: true, Loaded: true, Err: "bad \x1b[31m"},
	}
	want := `[
  {
    "name": "api",
    "path": "/x/api",
    "is_repo": true,
    "status": "uncommitted",
    "repo": {
      "branch": "main",
      "detached": false,
      "commit": "abc123",
      "upstream": "origin/main",
      "upstream_gone": false,
      "ahead": 2,
      "behind": 0,
      "staged": 0,
      "modified": 1,
      "untracked": 0,
      "conflicts": 0,
      "stashes": 0,
      "last_fetch": "2026-12-01T09:30:00Z",
      "files": [
        {
          "code": ".M",
          "path": "main.go"
        }
      ]
    }
  },
  {
    "name": "notes",
    "path": "/x/notes",
    "is_repo": false,
    "status": "not a repo"
  },
  {
    "name": "broken",
    "path": "/x/broken",
    "is_repo": true,
    "status": "error",
    "error": "bad \u001b[31m"
  }
]
`
	var buf bytes.Buffer
	if err := writeJSON(&buf, folders); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != want {
		t.Errorf("JSON changed.\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestRunJSONAndDepthFlags(t *testing.T) {
	t.Setenv("KOOPERGITSTATUS_THEME", "")
	root := t.TempDir()
	for _, d := range []string{"one", "group/two/.git"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	code, out, errOut := runArgs("-json", "-depth", "2", root)
	if code != exitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	var got []jsonFolder
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, out)
	}
	var ns []string
	for _, f := range got {
		ns = append(ns, f.Name)
	}
	if strings.Join(ns, ",") != "group,group/two,one" {
		t.Errorf("names: %v", ns)
	}
	if code, _, errOut := runArgs("-depth", "0", root); code != exitUsage || !strings.Contains(errOut, "-depth must be 1 or more") {
		t.Errorf("-depth 0: exit %d, %q", code, errOut)
	}
}

// Text from repositories must not reach the terminal as control characters
// in the -p table, which is often printed straight to one.
func TestTableHasNoControlChars(t *testing.T) {
	const evil = "x\x1b]0;PWNED\x07y"
	folders := []gitstatus.Folder{
		{Name: "repo" + evil, IsRepo: true, Loaded: true, Status: gitstatus.RepoStatus{Branch: "main" + evil, OID: "abc"}},
		{Name: "broken", IsRepo: true, Loaded: true, Err: "git says" + evil},
	}
	var buf bytes.Buffer
	if err := writeTable(&buf, folders); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(buf.String(), "\x1b\x07") {
		t.Errorf("-p table contains control characters: %q", buf.String())
	}
}
