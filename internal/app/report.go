// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/colboycolinmeeks/koopergitstatus/internal/gitstatus"
	"github.com/colboycolinmeeks/koopergitstatus/internal/textutil"
	"github.com/colboycolinmeeks/koopergitstatus/internal/ui"
)

// collect scans root and loads every repository's status, for -p and
// -json.
func collect(root string, showHidden bool, depth int) ([]gitstatus.Folder, error) {
	folders, err := gitstatus.ListFolders(root, showHidden, depth)
	if err != nil {
		return nil, err
	}
	gitstatus.LoadAll(folders, false, gitstatus.NewLimiter()) // neither output shows the last commit
	return folders, nil
}

// jsonFolder is one element of the -json output. The field names are part
// of what scripts rely on, so TestWriteJSON pins them.
type jsonFolder struct {
	Name   string    `json:"name"` // relative to the directory scanned
	Path   string    `json:"path"`
	IsRepo bool      `json:"is_repo"`
	Status string    `json:"status"`          // the STATUS label, e.g. "uncommitted"
	Error  string    `json:"error,omitempty"` // git's message when status is "error"
	Repo   *jsonRepo `json:"repo,omitempty"`  // only for repos whose status was read
}

type jsonRepo struct {
	Branch       string     `json:"branch"` // "" when detached
	Detached     bool       `json:"detached"`
	Commit       string     `json:"commit"`   // "" when there are no commits
	Upstream     string     `json:"upstream"` // "" when none is set
	UpstreamGone bool       `json:"upstream_gone"`
	Ahead        int        `json:"ahead"`
	Behind       int        `json:"behind"`
	Staged       int        `json:"staged"`
	Modified     int        `json:"modified"`
	Untracked    int        `json:"untracked"`
	Conflicts    int        `json:"conflicts"`
	Stashes      int        `json:"stashes"`
	LastFetch    string     `json:"last_fetch,omitempty"` // RFC 3339; absent if never fetched
	Files        []jsonFile `json:"files"`
}

type jsonFile struct {
	Code string `json:"code"` // git's two-letter XY code, e.g. ".M", "??"
	Path string `json:"path"`
}

// writeJSON writes folders as a JSON array, one object per folder. Control
// characters in names are escaped by the encoder, so the output is safe to
// print as well as to parse.
func writeJSON(w io.Writer, folders []gitstatus.Folder) error {
	out := make([]jsonFolder, 0, len(folders))
	for _, f := range folders {
		label, _ := f.Label()
		jf := jsonFolder{Name: f.Name, Path: f.Path, IsRepo: f.IsRepo, Status: label, Error: f.Err}
		if f.IsRepo && f.Loaded && f.Err == "" {
			s := f.Status
			r := &jsonRepo{Branch: s.Branch, Detached: s.Detached, Commit: s.OID,
				Upstream: s.Upstream, UpstreamGone: s.UpstreamGone, Ahead: s.Ahead,
				Behind: s.Behind, Staged: s.Staged, Modified: s.Modified,
				Untracked: s.Untracked, Conflicts: s.Conflicts, Stashes: s.Stashes,
				Files: []jsonFile{}}
			if !s.LastFetch.IsZero() {
				r.LastFetch = s.LastFetch.UTC().Format(time.RFC3339)
			}
			for _, fc := range s.Files {
				r.Files = append(r.Files, jsonFile{Code: fc.Code, Path: fc.Path})
			}
			jf.Repo = r
		}
		out = append(out, jf)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

// writeTable formats folders as the -p table. Scripts parse this output,
// so changes to it are tested against a fixed expected table.
func writeTable(w io.Writer, folders []gitstatus.Folder) error {
	nameW := len("FOLDER")
	for _, f := range folders {
		nameW = max(nameW, len(f.Name))
	}
	nameW = min(nameW, 40)

	bw := bufio.NewWriter(w)
	writeRow := func(cells ...string) {
		line := strings.Join(cells, "  ")
		fmt.Fprintln(bw, strings.TrimRight(line, " "))
	}
	writeRow(textutil.Pad("FOLDER", nameW), textutil.Pad("BRANCH", ui.ColBranch),
		textutil.Pad("SYNC", ui.ColSync), textutil.Pad("CHANGES", ui.ColChanges), "STATUS")
	for _, f := range folders {
		label, _ := f.Label()
		var branch, sync, changes string
		if f.IsRepo && f.Err == "" {
			branch, sync, changes = f.Status.BranchName(), f.Status.SyncText(), f.Status.ChangesText()
		}
		if f.Err != "" {
			label += ": " + f.Err
		}
		// pad cleans the other cells; the label isn't padded, so clean it here.
		writeRow(textutil.Pad(f.Name, nameW), textutil.Pad(branch, ui.ColBranch),
			textutil.Pad(sync, ui.ColSync), textutil.Pad(changes, ui.ColChanges), textutil.Clean(label))
	}
	return bw.Flush()
}
