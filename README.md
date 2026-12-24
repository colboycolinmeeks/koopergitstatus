# Kooper Git Status

[![CI](https://github.com/colboycolinmeeks/koopergitstatus/actions/workflows/ci.yml/badge.svg)](https://github.com/colboycolinmeeks/koopergitstatus/actions/workflows/ci.yml)
[![Release](https://img.shields.io/badge/release-v1.1.0-blue)](https://github.com/colboycolinmeeks/koopergitstatus/releases/latest)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

A terminal UI that lists every folder directly inside a directory, shows
whether each one is a git repository and, if so, what state it is in. Select a
folder to open a shell there, or a new terminal window.

It is meant for the folder where you keep all your checkouts (`~/git`,
`~/src`, `~/projects`, …): one glance tells you which repos have uncommitted
work, which have commits you haven't pushed, and which are behind their
upstream.

Runs on macOS, Linux, Windows and FreeBSD. Requires `git` on your `PATH`.

The current version is **1.1.0 "Branches"**: see
[what's new](CHANGELOG.md), or press `w` in the program.

## Install

**Download** the archive for your system from the
[latest release](https://github.com/colboycolinmeeks/koopergitstatus/releases/latest),
unpack it and put `kgs` (`kgs.exe` on Windows) somewhere on your `PATH`:

| System | File |
|---|---|
| Linux (x86-64 / ARM) | `kgs-1.1.0-linux-amd64.tar.gz` / `kgs-1.1.0-linux-arm64.tar.gz` |
| macOS (Intel / Apple silicon) | `kgs-1.1.0-darwin-amd64.tar.gz` / `kgs-1.1.0-darwin-arm64.tar.gz` |
| Windows (x86-64 / ARM) | `kgs-1.1.0-windows-amd64.zip` / `kgs-1.1.0-windows-arm64.zip` |
| FreeBSD (x86-64) | `kgs-1.1.0-freebsd-amd64.tar.gz` |

```sh
tar -xzf kgs-1.1.0-linux-amd64.tar.gz
sudo install kgs-1.1.0-linux-amd64/kgs /usr/local/bin/
kgs --version
```

`SHA256SUMS` on the release page lists the checksum of every archive
(`sha256sum -c SHA256SUMS --ignore-missing`). The binaries aren't signed, so
macOS may refuse to open one downloaded with a browser; allow it under
**System Settings → Privacy & Security**, or run
`xattr -d com.apple.quarantine kgs`.

**With Go** (1.27 or later):

```sh
go install github.com/colboycolinmeeks/koopergitstatus/cmd/kgs@latest
```

**From source:**

```sh
git clone https://github.com/colboycolinmeeks/koopergitstatus.git
cd koopergitstatus
make                 # builds bin/kgs
./bin/kgs ~/git
make install         # or install it into $GOBIN (or $GOPATH/bin)
```

## Usage

```
kgs [flags] [directory]     # directory defaults to the current one
```

| Flag       | Meaning                                             |
|------------|-----------------------------------------------------|
| `-a`       | include hidden folders (names starting with `.`)    |
| `-depth N` | also look for repos inside plain folders, N levels deep (default 1) |
| `-p`       | print the table and exit (for scripts and pipes)    |
| `-json`    | print the status as JSON and exit                   |
| `-theme`   | `blue` (default) or `bw`; or set `KOOPERGITSTATUS_THEME`  |
| `-version` | print the version, release, commit and build details (`--version` works too) |

Flags may be written with one dash or two (`-json` or `--json`).

By default only the folders *directly* inside the directory are listed. A
folder counts as a repository when it has a `.git` directory or file at its
top (so worktrees and submodules count too). Symlinks to folders are
followed.

If your checkouts are grouped (`~/git/<org>/<repo>`), use `-depth 2`. Each
folder that isn't a repository is then searched too, and the repos found
inside are listed under their path, such as `org/repo`, straight after their
folder. Kooper Git Status never looks inside a repository, and plain folders below
the top level aren't listed.

## The screen

```
 Kooper Git Status 1.1.0  /Users/you/git   4 folders · 3 repos · 2 need attention · showing all folders

  FOLDER        BRANCH              SYNC        CHANGES           STATUS
  api           main                ✓ synced                      clean
  docs          main                ↑2                            unpushed
  notes                                                           not a repo
▶ website       main                no remote   +1 ~1             uncommitted
═══════════════════════════════════════════════════════════════════════════════════
 website  /Users/you/git/website
 Branch: main  (no upstream)
 Last commit: 3f9c2a1 initial import (2 hours ago)
 Changes:  (1st column = staged, 2nd = not staged)
   A  b
    M a

 ^\ menu  ↑↓ move  ←→ up/in  enter shell  b branches  t terminal  / search  f filter  F fetch  S sort  …
```

- The **title bar** shows the version, the folder being listed and running
  totals. While
  statuses are still loading it also shows `checking n…`.
- The **list** has one row per folder. Rows appear straight away and fill in
  as each repository's status arrives.
- The **detail pane** shows more about the selected folder: its full path,
  branch and upstream, number of stashes, the last commit and the changed
  files.
- The **footer** lists the main keys.

When it starts, the bottom line shows the version and release name, with a
reminder that `ctrl+\` opens the menu, `w` shows what's new and `?` shows help. It goes at the first
key you press; the version stays in the title bar.

### Columns

- **BRANCH**: the current branch, or `@abc1234` when the HEAD is detached.
- **SYNC**: `✓ synced`, `↑n` commits to push, `↓n` commits to pull, `no remote`
  (no upstream set) or `gone` (upstream branch missing on the remote). This
  uses the last fetch, so it may be out of date: press `F` to fetch the
  selected repo, or `ctrl+f` to fetch them all. The detail pane shows when
  the repo was last fetched (by Kooper Git Status or anything else).
- **CHANGES**: `+` staged, `~` modified but not staged, `?` untracked, `!` conflicts.
  git lists a new folder as one untracked entry without its files, so `?1`
  can be a whole folder of new files. The detail pane marks such entries
  `(new folder, counted once)`.
- **STATUS**: a one-word summary, the first of these that applies:

  | Status        | Meaning                                              |
  |---------------|------------------------------------------------------|
  | `not a repo`  | the folder isn't a git repository                    |
  | `checking…`   | status still loading                                 |
  | `error`       | git failed; the detail pane shows its message        |
  | `conflicts`   | there are unmerged files                             |
  | `uncommitted` | staged, modified or untracked files                  |
  | `diverged`    | both ahead of and behind the upstream                |
  | `unpushed`    | ahead of the upstream                                |
  | `behind`      | behind the upstream                                  |
  | `no commits`  | a freshly initialised repo with no commits yet       |
  | `clean`       | none of the above                                    |

On a narrow terminal, columns are hidden so that STATUS always fits: below
78 columns CHANGES goes, below 60 SYNC, and below 48 BRANCH. The detail pane
still shows all of it for the selected folder.

### Detail pane file codes

Each changed file is shown with git's two-letter status code. The first
letter is the staged (index) state, the second the working-tree state:
`M` modified, `A` added, `D` deleted, `R` renamed, `C` copied, `T` type
changed. `??` is an untracked file, and codes such as `UU`, `AA` or `DD` mark
a merge conflict. Renames are shown as `old → new`.

## Keys

| Key                     | Action                                                    |
|-------------------------|-----------------------------------------------------------|
| `ctrl+\`                | the menu: every action, with its key (see below)          |
| `↑`/`↓`, `j`/`k`        | move                                                      |
| `PgUp`/`PgDn`, `ctrl+u`/`ctrl+d` | page up / down                                   |
| `Home`/`End`, `g`/`G`   | jump to top / bottom                                      |
| `←`, `h`, `u`, `Backspace` | go up a level (the folder you came from stays selected) |
| `→`, `l`                | go into the selected folder                               |
| `enter` or `s`          | open your shell in the folder; `exit` returns to the list |
| `t` or `o`              | open a **new terminal window** in the folder              |
| `b`                     | see the repo's branches, and check one out (see below)    |
| `/`                     | search by name (see below)                                |
| `f`                     | cycle filter: all folders → repos only → needs attention  |
| `S`                     | cycle sort: name → status → last commit                   |
| `F`                     | fetch the selected repo                                   |
| `ctrl+f`                | fetch every repo in the list                              |
| `a`                     | toggle hidden folders                                     |
| `c`                     | switch colour theme                                       |
| `r`                     | rescan                                                    |
| `q`, `ctrl+c`           | quit                                                      |
| `esc`                   | clear the search, or dismiss a message (it doesn't quit)  |
| `?`                     | help: every key, plus the version and build details       |
| `w`                     | what's new: the release notes for every version           |

The help and What's new screens scroll with `↑`/`↓`, `PgUp`/`PgDn` and
`g`/`G`; `esc`, `q` or the same key again closes them.

### The menu

`ctrl+\` (shown as `^\`) opens a menu of every action, from any screen. Press
the key beside an action, or click it, and the menu closes; `esc` closes it
without doing anything. The keys are the same ones that work without the
menu.

```
┌─ ^\ Kooper Git Status menu ─────────────────────────────────────────────┐
│ Folder                       List                     kgs               │
│ enter  open a shell              /  search                c  colours    │
│     t  new terminal window       f  filter                w  what's new │
│     b  branches / check out      S  sort                  ?  help       │
│     F  fetch                     a  hidden folders        q  quit       │
│     →  go into it               ^f  fetch every repo                    │
│     ←  up a level                r  refresh                             │
├─────────────────────────────────────────────────────────────────────────┤
│ press a key or click · esc closes                                       │
└─────────────────────────────────────────────────────────────────────────┘
```

It works like [Kooper Console](https://github.com/colboycolinmeeks/kooperconsole)'s
menu, on a different key: Kooper Console keeps `ctrl+]` for itself, so
`ctrl+\` reaches Kooper Git Status when it runs inside it. The mouse is only
used while the menu is open, so selecting text works as usual the rest of
the time.

### Branches

`b` lists the branches of the selected repo: the local ones first, then those
that are only on the remote, each group with the latest commit first. `●`
marks the current branch. Each line shows how the branch compares with its
upstream (as in SYNC, or `remote`), when its last commit was made, and its
subject.

Type to search, move with `↑`/`↓`, and press `enter` to check the branch out.
For a remote branch such as `origin/feature` that makes a local branch,
`feature`, that tracks it. Remote branches are the ones your last fetch or
pull brought in; `ctrl+f` in the box fetches the repo and lists them again.
`esc` clears the search, then closes the box.

Checking out runs `git switch`, and never forces. Uncommitted changes come
along if they don't clash with the other branch; if they would be
overwritten, git refuses, nothing changes, and the reason is shown.
Checking out doesn't pull: if the branch is `behind`, pull it in a shell
(`enter`).

### Filters

`f` cycles through three views:

- **all folders**: everything.
- **repos only**: hides folders that aren't git repositories.
- **needs attention**: only repos that are dirty, ahead, behind or failed.
  Repos still loading stay visible until their status is known. When the
  selected repo turns out clean and leaves the list, the cursor moves to the
  next one down, so you can work through the list from top to bottom.

### Search

`/` opens a search box at the bottom of the screen. Type part of a folder's
name and the list narrows as you type, ignoring case; `↑`/`↓` still move. While
the box is open every letter goes into the search, so `q` or `j` are just
text. `enter` keeps the search and goes back to the normal keys, and `esc`
clears it. The search combines with the filter, so "needs attention" plus
`/api` shows only the API repos that need attention. Going into another
folder clears it.

### Sorting

`S` cycles through three orders, and the title bar shows the current one:

- **name** (the default).
- **status**: what most needs doing first. Errors and conflicts, then
  uncommitted, diverged, unpushed and behind; then repos still loading; then
  no commits, clean, and folders that aren't repos.
- **last commit**: the most recently committed repo first.

The selected folder stays selected when the order changes. With sort by
status, rows move as their statuses arrive.

### Fetching

`F` runs `git fetch` in the selected repo, and `ctrl+f` in every repo in the
list, a few at a time. Each row shows `fetching…` until it's done, the title
bar counts the fetches running, and then the status is read again, so SYNC
shows what's new on the remote. A failed fetch is reported with git's
message, and `ctrl+f` sums up at the end (`Fetched 12 repos; 1 failed …`).

The fetch uses each repo's own remote, credential and SSH settings, just as
running `git fetch` there would. It never prompts: anything that would ask
for a password or SSH passphrase fails instead, so use an SSH agent or a
credential helper for repos that need one. A fetch gives up after 60 seconds.

### Opening a shell

`enter` (or `s`) suspends Kooper Git Status and runs your shell (`$SHELL`, or
`/bin/sh`; on Windows `pwsh`, else `%COMSPEC%`) in the selected folder, in the
same terminal. Type `exit` to come back; that folder's status is then reloaded,
so anything you committed or pulled shows up at once.

The shell is started with `KOOPERGITSTATUS_SUBSHELL=1` set, so you can show it in
your prompt if you want a reminder that you're inside Kooper Git Status:

```sh
# ~/.zshrc
[[ -n $KOOPERGITSTATUS_SUBSHELL ]] && PROMPT="(kgs) $PROMPT"
```

## Colours

- **`blue`** (default): the same palette as [KooperEdit](https://github.com/colboycolinmeeks/kooperedit) — white on blue, black-on-cyan
  bars, white-on-green current row, yellow headings. It uses the fixed part of the
  256-colour palette, so it looks the same whatever your terminal's colour scheme.
  Every text colour has a contrast ratio of at least 4.5:1 against its
  background (the WCAG AA level for normal text), and a test keeps it that way.
- **`bw`**: no colours at all. Everything is in your terminal's own text colour
  on its own background, told apart with bold, underline and reverse video
  (the bars and the current row). Use it if the colours are hard to read, or
  with a light or unusual colour scheme: it is readable on all of them.

Press `c` to switch while running. To always start with one, use `-theme bw` or
`export KOOPERGITSTATUS_THEME=bw`.

## New terminal window

`t` (or `o`) opens a new terminal window in the selected folder and leaves
Kooper Git Status running.

| OS      | Default                                                              |
|---------|----------------------------------------------------------------------|
| macOS   | the terminal you are running in (Terminal, iTerm, Ghostty, WezTerm, Warp) |
| Linux / BSD | first found: x-terminal-emulator, gnome-terminal, konsole, xfce4-terminal, kitty, alacritty, wezterm, foot, xterm |
| Windows | Windows Terminal (`wt.exe`), else a new `cmd` window                 |

Override with `KOOPERGITSTATUS_TERMINAL`:

```sh
export KOOPERGITSTATUS_TERMINAL=iTerm                         # macOS: an app name
export KOOPERGITSTATUS_TERMINAL="kitty --directory {dir}"     # elsewhere: a command; {dir} = folder
```

On Linux, BSD and Windows, if the command has no `{dir}` it is started with
the folder as its working directory instead. On Windows prefer that form:
programs such as `cmd.exe` and `wt.exe` parse their own command line, and may
treat characters in a folder name (`&`, `;`) as operators.

## Scripting: `-p` and `-json`

`-p` prints the table as plain text, without colours, and exits. It waits for
every repository's status first. Errors are appended to the status column.
Both `-p` and `-json` respect `-a` and `-depth`.

```
$ kgs -p ~/git
FOLDER   BRANCH              SYNC        CHANGES           STATUS
api      main                no remote                     clean
docs     main                no remote                     clean
notes                                                      not a repo
website  main                no remote   +1 ~1             uncommitted
```

For example, to list the repos with work still to commit or push:

```sh
kgs -p ~/git | awk 'NR > 1 && $NF ~ /uncommitted|unpushed|diverged|conflicts/ {print $1}'
```

That breaks on folder names with spaces, though. For anything more than a
quick look, use `-json`, which prints an array with one object per folder:

```json
{
  "name": "api",
  "path": "/Users/you/git/api",
  "is_repo": true,
  "status": "unpushed",
  "repo": {
    "branch": "main", "detached": false, "commit": "3f9c2a1…",
    "upstream": "origin/main", "upstream_gone": false,
    "ahead": 2, "behind": 0, "staged": 0, "modified": 0, "untracked": 0,
    "conflicts": 0, "stashes": 0,
    "last_fetch": "2026-12-01T09:30:00Z",
    "files": [{"code": ".M", "path": "main.go"}]
  }
}
```

`status` is the STATUS label. `error` holds git's message when the status
is `error`, and `repo` is left out for folders that aren't repositories and
for repos whose status couldn't be read. `last_fetch` is left out if the repo
has never been fetched.

```sh
# repos with work to commit, push or pull
kgs -json ~/git | jq -r '.[] | select(.status | test("uncommitted|unpushed|diverged|behind|conflicts")) | .name'
# repos that have never been fetched
kgs -json ~/git | jq -r '.[] | select(.is_repo and .repo.last_fetch == null) | .name'
```

## Environment variables

| Variable             | Effect                                                         |
|----------------------|----------------------------------------------------------------|
| `KOOPERGITSTATUS_THEME`    | default colour theme (`blue` or `bw`); `-theme` overrides it   |
| `KOOPERGITSTATUS_TERMINAL` | the terminal opened by `t` (see above)                         |
| `KOOPERGITSTATUS_SUBSHELL` | set to `1` inside a shell opened with `enter`                  |
| `KOOPERGITSTATUS_FSMONITOR`| `1` lets git use each repo's `core.fsmonitor` setting (see Safety) |

## Safety

Kooper Git Status only changes a repository when you ask it to: `F` and
`ctrl+f` fetch, and `enter` in the list of branches checks one out, without
ever overwriting uncommitted changes. To show statuses it runs `git status` and
`git log` with `GIT_OPTIONAL_LOCKS=0`, so it never takes the index lock and
cannot get in the way of a git command you run at the same time. It only
fetches when you press `F` or `ctrl+f`, never asks for credentials, and gives
up on any repo whose status takes more than 15 seconds.

Running git in a folder can still run programs that folder's own
`.git/config` names. Kooper Git Status runs git in every repository it lists, before
you press a key, so it guards against the main case:

- **fsmonitor is turned off.** `git status` runs whatever command a repo names
  in `core.fsmonitor`. Kooper Git Status passes `-c core.fsmonitor=false`, so a `.git`
  folder from an unpacked archive can't use that to run a program. If you rely
  on fsmonitor to make `git status` fast in a very large repo, set
  `KOOPERGITSTATUS_FSMONITOR=1` to let git use the repo's setting again.
- **Filters still run.** If a file's contents may have changed, git can run
  a repo's clean filter (git-lfs is the common one) to compare it. Turning
  filters off would break repos that need them, so Kooper Git Status leaves them on.
  As with any git command, a shell prompt that shows git status, or an
  editor's git integration: don't point it at folders containing `.git`
  directories you don't trust.
- **Checking out runs the repo's hooks and filters.** As with any
  `git switch`, that includes its `post-checkout` hook, so only check out
  branches in repos you trust.
- **Fetching uses the repo's settings.** `F` and `ctrl+f` run `git fetch`,
  which uses whatever remote, `core.sshCommand` and credential helper the
  repo's config names, so only fetch repos you trust. Kooper Git Status never
  fetches on its own.

Text that comes from repositories (folder names, commit subjects, file paths,
git's error messages) is shown with any control characters replaced by `?`,
so a crafted commit message can't send escape sequences to your terminal.

## Building

Requires Go 1.27 or later.

```sh
make            # build bin/kgs for this machine
make run ARGS=~/git
make test       # tests
make check      # gofmt check, go vet, tests: what CI runs
make install    # install kgs into $GOBIN (or $GOPATH/bin)
make package    # archives for every platform, SHA256SUMS and release notes in dist/
make help       # all targets
```

The version is set in `internal/version/version.go`; the git commit and
build date are recorded in the binary and shown by `kgs --version`. See
[docs/development.md](docs/development.md) for the code layout, the tests and
how a release is made, and [docs/implementation.md](docs/implementation.md)
for how it works inside.

## Contributing

Bug reports, ideas and pull requests are welcome: see
[CONTRIBUTING.md](CONTRIBUTING.md). Please report security problems
privately, as described in [SECURITY.md](SECURITY.md).

## Licence

Copyright 2026 Colin Meeks. Kooper Git Status is licensed under the
[Apache License 2.0](LICENSE); see [NOTICE](NOTICE). The `kgs` binary
includes open source Go modules under their own licences (MIT and BSD),
listed in [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
