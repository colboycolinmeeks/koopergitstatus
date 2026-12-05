// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gitstatus

import (
	"bufio"
	"bytes"
	"strconv"
	"strings"
)

// ParseStatus parses the output of
// `git status --porcelain=v2 --branch --show-stash`.
func ParseStatus(out []byte) RepoStatus {
	var st RepoStatus
	sawAB := false
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		switch line[0] {
		case '#':
			if strings.HasPrefix(line, "# branch.ab ") {
				sawAB = true
			}
			parseHeader(&st, line)
		case '1': // ordinary change: 1 XY sub mH mI mW hH hI path
			if f := strings.SplitN(line, " ", 9); len(f) == 9 {
				st.addChange(f[1], f[8])
			}
		case '2': // rename/copy: 2 XY sub mH mI mW hH hI Xscore path\torig
			if f := strings.SplitN(line, " ", 10); len(f) == 10 {
				path := f[9]
				if i := strings.IndexByte(path, '\t'); i >= 0 {
					path = path[i+1:] + " → " + path[:i]
				}
				st.addChange(f[1], path)
			}
		case 'u': // unmerged: u XY sub m1 m2 m3 mW h1 h2 h3 path
			if f := strings.SplitN(line, " ", 11); len(f) == 11 {
				st.Conflicts++
				st.Files = append(st.Files, FileChange{Code: f[1], Path: f[10]})
			}
		case '?':
			st.Untracked++
			st.Files = append(st.Files, FileChange{Code: "??", Path: strings.TrimPrefix(line, "? ")})
		}
	}
	// git omits branch.ab when the upstream branch doesn't exist (deleted
	// on the remote, or never pushed).
	st.UpstreamGone = st.Upstream != "" && !sawAB
	return st
}

func (st *RepoStatus) addChange(xy, path string) {
	if len(xy) != 2 {
		return
	}
	if xy[0] != '.' {
		st.Staged++
	}
	if xy[1] != '.' {
		st.Modified++
	}
	st.Files = append(st.Files, FileChange{Code: xy, Path: path})
}

func parseHeader(st *RepoStatus, line string) {
	f := strings.Fields(line)
	if len(f) < 3 {
		return
	}
	switch f[1] {
	case "branch.oid":
		if f[2] != "(initial)" {
			st.OID = f[2]
		}
	case "branch.head":
		if f[2] == "(detached)" {
			st.Detached = true
		} else {
			st.Branch = f[2]
		}
	case "branch.upstream":
		st.Upstream = f[2]
	case "branch.ab":
		if len(f) >= 4 {
			st.Ahead, _ = strconv.Atoi(strings.TrimPrefix(f[2], "+"))
			st.Behind, _ = strconv.Atoi(strings.TrimPrefix(f[3], "-"))
		}
	case "stash":
		st.Stashes, _ = strconv.Atoi(f[2])
	}
}
