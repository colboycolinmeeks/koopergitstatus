// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gitstatus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/colboycolinmeeks/koopergitstatus/internal/testutil"
)

func TestParseBranches(t *testing.T) {
	line := func(f ...string) string { return strings.Join(f, "\x00") + "\n" }
	got := parseBranches(
		line("refs/remotes/origin/feature/x", " ", "", "", "", "1 hour ago", "new") +
			line("refs/heads/main", "*", "", "origin/main", "ahead 1, behind 2", "2 days ago", "sub, ject") +
			line("refs/remotes/origin/HEAD", " ", "refs/remotes/origin/main", "", "", "2 days ago", "s") +
			line("refs/remotes/origin/main", " ", "", "", "", "2 days ago", "s") +
			line("refs/heads/old", " ", "", "origin/old", "gone", "3 weeks ago", "s") +
			line("refs/heads/mine", " ", "", "", "", "4 weeks ago", "s"))
	var s []string
	for _, b := range got {
		s = append(s, b.Display()+"="+b.SyncText())
	}
	want := "main=↑1 ↓2|old=gone|mine=no remote|origin/feature/x=remote"
	if strings.Join(s, "|") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(s, "|"), want)
	}
	if !got[0].Current || got[1].Current || got[0].Subject != "sub, ject" || got[3].Name != "feature/x" {
		t.Errorf("%+v", got)
	}
}

func TestSwitch(t *testing.T) {
	_, local := testutil.RemoteWithNewCommit(t)
	git := func(args ...string) string { return strings.TrimSpace(testutil.Git(t, local, args...)) }
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(local, "f"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A branch that is only on the remote, with a file main doesn't have.
	git("switch", "-q", "-c", "feature/x")
	write("theirs")
	git("add", "f")
	git("commit", "-q", "-m", "add f")
	git("push", "-q", "-u", "origin", "feature/x")
	git("switch", "-q", "main")
	git("branch", "-q", "-D", "feature/x")

	bs, err := Branches(local)
	if err != nil || len(bs) != 2 || bs[0].Name != "main" || !bs[0].Current || bs[1].Display() != "origin/feature/x" {
		t.Fatalf("branches %+v, %v", bs, err)
	}
	remote := bs[1]

	// git refuses rather than overwrite a file that isn't committed.
	write("mine")
	if err := Switch(local, remote); err == nil || !strings.Contains(err.Error(), "overwritten") {
		t.Errorf("switch over an uncommitted file: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(local, "f")); string(b) != "mine" || git("branch", "--show-current") != "main" {
		t.Errorf("a refused switch changed something: f=%q", b)
	}
	if err := os.Remove(filepath.Join(local, "f")); err != nil {
		t.Fatal(err)
	}

	if err := Switch(local, remote); err != nil {
		t.Fatal(err)
	}
	st, err := LoadStatus(local, false)
	if err != nil || st.Branch != "feature/x" || st.Upstream != "origin/feature/x" {
		t.Errorf("after switching to a remote branch: %+v, %v", st, err)
	}
	if err := Switch(local, Branch{Name: "main"}); err != nil {
		t.Fatal(err)
	}

	// A name git would read as an option is refused, and drops nothing.
	git("update-ref", "refs/heads/-f", "HEAD")
	git("switch", "-q", "feature/x")
	write("edited")
	if err := Switch(local, Branch{Name: "-f"}); err == nil {
		t.Error("switched to a branch called -f")
	}
	if b, _ := os.ReadFile(filepath.Join(local, "f")); string(b) != "edited" {
		t.Errorf("changes lost: %q", b)
	}
}
