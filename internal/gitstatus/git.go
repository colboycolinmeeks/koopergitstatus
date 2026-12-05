// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gitstatus

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// gitTimeout bounds how long a single git invocation may take, so one
// broken or huge repository cannot stall the whole listing. It is a
// variable so tests can shorten it.
var gitTimeout = 15 * time.Second

// fetchTimeout bounds `git fetch`, which talks to a remote and so may
// reasonably take longer than a local status.
var fetchTimeout = 60 * time.Second

// gitWaitDelay is how long to keep reading git's output after it has been
// killed. A process git started (a git-lfs filter, an fsmonitor hook) can
// keep the output pipes open after git itself is gone; without a limit the
// call would wait for that process however long it runs.
const gitWaitDelay = 2 * time.Second

// fsmonitorEnv, when set to 1, lets git use each repository's own
// core.fsmonitor setting. By default Kooper Git Status turns it off; see runGit.
const fsmonitorEnv = "KOOPERGITSTATUS_FSMONITOR"

// Limiter caps how many git processes run at once, so a folder with
// hundreds of repositories doesn't fork hundreds of processes together.
// One Limiter is shared by everything that loads statuses in a run.
type Limiter chan struct{}

func NewLimiter() Limiter { return make(Limiter, max(4, runtime.NumCPU())) }

// Do runs fn once a slot is free.
func (l Limiter) Do(fn func()) {
	l <- struct{}{}
	defer func() { <-l }()
	fn()
}

// LoadAll loads the status of every repository in folders, in parallel
// within lim, and returns once all of them are done. Each goroutine writes
// only its own element of folders.
func LoadAll(folders []Folder, withLastCommit bool, lim Limiter) {
	var wg sync.WaitGroup
	for i := range folders {
		f := &folders[i]
		if !f.IsRepo {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			lim.Do(func() { f.SetStatus(LoadStatus(f.Path, withLastCommit)) })
		}()
	}
	wg.Wait()
}

// LoadStatus runs git in dir and returns its parsed status. With
// withLastCommit it also runs `git log` to fill in LastCommit; callers
// that don't show the last commit should pass false to save a process.
func LoadStatus(dir string, withLastCommit bool) (RepoStatus, error) {
	out, err := runGit(dir, "status", "--porcelain=v2", "--branch", "--show-stash")
	if err != nil {
		return RepoStatus{}, err
	}
	st := ParseStatus(out)
	st.LastFetch = lastFetch(dir)
	if withLastCommit && st.OID != "" {
		if lc, err := runGit(dir, "log", "-1", "--format=%ct %h %s (%cr)"); err == nil {
			st.CommitTime, st.LastCommit = parseLastCommit(string(lc))
		}
	}
	return st, nil
}

// parseLastCommit splits `git log --format="%ct %h %s (%cr)"` output into
// the commit time and the "abc1234 subject (2 days ago)" text.
func parseLastCommit(out string) (time.Time, string) {
	out = strings.TrimSpace(out)
	secs, rest, ok := strings.Cut(out, " ")
	n, err := strconv.ParseInt(secs, 10, 64)
	if !ok || err != nil {
		return time.Time{}, out
	}
	return time.Unix(n, 0), rest
}

// Fetch runs `git fetch` in dir, so the ahead/behind counts that the next
// LoadStatus reads are up to date. It uses the repository's own remote,
// fetch and credential settings, like running `git fetch` there yourself.
func Fetch(dir string) error {
	_, err := runGitWith(dir, fetchTimeout, true, "fetch", "--quiet")
	return err
}

func runGit(dir string, args ...string) ([]byte, error) {
	return runGitWith(dir, gitTimeout, false, args...)
}

// runGitWith runs git in dir with the given timeout. With noTerminal, git
// and everything it starts run without a controlling terminal, so nothing
// (ssh asking for a passphrase, say) can take over the screen; it fails
// instead. GIT_TERMINAL_PROMPT=0 covers git's own prompts, but ssh opens
// the terminal directly.
func runGitWith(dir string, timeout time.Duration, noTerminal bool, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	gitArgs := []string{"-C", dir}
	if os.Getenv(fsmonitorEnv) != "1" {
		// git status runs the command a repository names in core.fsmonitor.
		// A .git folder that came from somewhere else (an unpacked archive,
		// a copied disk) could name anything, and Kooper Git Status runs git in
		// every folder it lists, before any key is pressed. Turn it off.
		// It reaches submodules too, since -c settings are passed to the
		// git processes git starts.
		gitArgs = append(gitArgs, "-c", "core.fsmonitor=false")
	}
	cmd := exec.CommandContext(ctx, "git", append(gitArgs, args...)...)
	// Don't take the index lock (so we never interfere with another git
	// process) and never block waiting for credentials.
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	cmd.WaitDelay = gitWaitDelay
	if noTerminal {
		detachFromTerminal(cmd)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, errors.New("git timed out")
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("%s", strings.TrimPrefix(msg, "fatal: "))
	}
	return out, nil
}
