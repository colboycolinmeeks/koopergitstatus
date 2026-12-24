# Kooper Git Status — implementation notes

This document describes how Kooper Git Status is built: the source layout, its
dependencies, the data flow from the file system to the screen, and the
decisions behind it. For how to *use* the program see [README.md](../README.md); for building,
testing and releasing see [development.md](development.md).

## Overview

Kooper Git Status is a single Go binary, `kgs`, built from `cmd/kgs` and the
packages under `internal/`. It does three things:

1. **Scan**: list the subdirectories of a root folder (one level by default,
   more with `-depth`) and decide which are git repositories.
2. **Query**: for each repository, run `git status` (and `git log`) and parse
   the output into a `RepoStatus`.
3. **Present**: show the results either as an interactive full-screen UI
   (Bubble Tea), or on stdout as a plain-text table (`-p`) or JSON (`-json`).

From the interactive UI the user can also search, filter and sort the list,
fetch repos, see their branches and check one out, open a shell in a folder (handing the terminal over and taking
it back), or launch a new terminal window there.

It deliberately shells out to the `git` executable rather than using a Go git
library: the output matches exactly what the user would see from `git status`,
it honours the user's git config, and it supports every repository feature git
itself does (worktrees, sparse checkouts, `fsmonitor`, and so on).

## Source layout

```
cmd/kgs/main.go          one line: os.Exit(app.Run(os.Args[1:], os.Stdout, os.Stderr))
internal/
  app/                   the command line
    app.go               Run: flags, argument checks, exit codes, --version, starting the UI
    report.go            the -p table (writeTable) and -json output (writeJSON)
  gitstatus/             everything that touches the disk or runs git
    status.go            Folder, RepoStatus, FileChange
    folders.go           ListFolders (with depth), IsRepo, gitDir, lastFetch
    git.go               runGit (timeouts, fsmonitor off, no prompts), LoadStatus, LoadAll, Fetch, Limiter
    branches.go          Branches (git for-each-ref) and Switch (git switch)
    parse.go             ParseStatus: git status --porcelain=v2
    labels.go            Label (the STATUS text), NeedsAttention, BranchName, SyncText, ChangesText
    proc_unix.go         detachFromTerminal: run git without a controlling terminal (Unix)
    proc_other.go        the same, a no-op elsewhere
  ui/                    the interactive screen (Bubble Tea)
    model.go             New, the model's state, messages, scanning and refiltering
    update.go            Update: messages and keys
    view.go              View: title bar, columns, rows, detail pane, footer
    filter.go            filter and sort modes
    menu.go              the menu (ctrl+\): groups, layout, keys and clicks
    branches.go          the box listing a repo's branches (b)
    box.go               drawing a framed box over the list
    viewer.go            the help (?) and What's new (w) screens
    theme.go             the Theme struct and the two built-in themes (blue, bw)
  terminal/terminal.go   opening a new terminal window per OS; running a shell in this one
  textutil/textutil.go   Clean (control characters out) and Pad (fit to a column)
  version/version.go     Version, the release notes, --version output, CHANGELOG.md generation
  testutil/testutil.go   test helpers: run git, make a repo with an unfetched commit
scripts/third-party-licenses.sh   writes THIRD_PARTY_LICENSES.md
```

Dependencies only point downwards: `app` uses `ui`, `gitstatus`, `version`
and `terminal`; `ui` uses `gitstatus`, `terminal`, `textutil` and `version`;
`gitstatus`, `textutil` and `version` use nothing else in the project.

## Dependencies

### Runtime

- **`git`** on the `PATH`. It needs `git status --porcelain=v2` (git 2.11+)
  and `--show-stash` (git 2.14+). git only includes the stash count in
  porcelain v2 output from 2.35, so on older versions the stash count is
  simply never shown. Checking out a branch uses `git switch` (git 2.23+).

### Go modules (direct)

| Module                              | Version  | Used for                                                       |
|-------------------------------------|----------|----------------------------------------------------------------|
| `github.com/charmbracelet/bubbletea` | v1.3.11 | the Elm-style TUI runtime: event loop, alt screen, key input, `tea.Exec` to suspend for a shell |
| `github.com/charmbracelet/lipgloss`  | v1.1.1  | styles (foreground/background colours, bold, reverse, underline) |
| `github.com/mattn/go-runewidth`      | v0.0.31 | display width of strings, so CJK and emoji folder names line up and truncate correctly |

`github.com/charmbracelet/x/ansi` (v0.10.1, already pulled in by Bubble Tea)
cuts styled lines, to draw a box over the list; the tests use it to measure
and strip them.

Everything else in `go.mod` is indirect: terminal capability detection
(`termenv`, `colorprofile`, `go-isatty`), input handling (`cancelreader`,
`coninput` on Windows), Unicode segmentation (`uniseg`, `uax29`) and
`golang.org/x/sys`.

The standard library covers the rest: `os/exec` for git and terminals,
`context` for timeouts, `bufio` for parsing, `flag` for the CLI.

### Toolchain

`go.mod` declares Go 1.27.4. The code uses the `min`/`max` built-ins (Go 1.21+).
Release builds set `CGO_ENABLED=0`, so binaries are fully static and need no C
toolchain to cross-compile.

## Startup (`internal/app`)

`main` is one line: `os.Exit(app.Run(os.Args[1:], os.Stdout, os.Stderr))`.
All the logic is in `Run`, which takes its arguments and output streams as
parameters and returns the exit code, so tests can call it directly. It uses
its own `flag.FlagSet` with `ContinueOnError` (rather than the global flag set,
which calls `os.Exit` itself) and maps a parse error to exit code 2, or 0 for
`-h`. Go's flag package accepts one dash or two, so `-version` and
`--version` are the same flag.

1. `--release-notes [VERSION]` and `--changelog` are checked first. They are
   used by the Makefile and aren't listed in the help.
2. Parse flags: `-a`, `-depth` (default 1), `-p`, `-json`, `-version`,
   `-theme` (default from `$KOOPERGITSTATUS_THEME`, else `blue`).
3. `--version` prints `version.Report`: the version and release name, the
   release date, the git commit and build date, the Go version and the
   platform, in the same format as KooperEdit's `ke --version`.
4. More than one positional argument prints usage and exits with status 2,
   and so does a `-depth` below 1.
5. Resolve the theme; an unknown name exits with status 2. This happens
   before `-p` is handled, so a mistyped theme is reported in print mode
   too, even though print mode doesn't use colours.
6. The directory (default `.`) is made absolute with `filepath.Abs` and must
   exist and be a directory, else exit 1.
7. With `-p` or `-json`, `collect` the statuses, write them with `writeTable`
   or `writeJSON`, and exit. `-json` wins if both are given.
8. Otherwise build the model with `ui.New` and run it with
   `tea.NewProgram(…, tea.WithAltScreen())`, so the terminal's previous
   contents come back on exit.

## Version and release notes (`internal/version`)

`Version` is a constant, and `Releases` lists every release, newest first,
with a name, a date and notes. The notes are written once and used four
ways:

- **What's new** (`w`) shows them in the program, with `{braces}`
  highlighted;
- `CHANGELOG.md` is generated from them (`make docs`), and a test fails if
  it is out of date;
- `kgs --release-notes` renders one release as Markdown for the GitHub
  release description;
- the title bar, the opening message, the help screen (`?`) and
  `kgs --version` show the version and release name.

The git commit isn't stamped by the Makefile: Go records it in the binary
(`debug.ReadBuildInfo`, `vcs.revision`). The Makefile only sets `BuildDate`
with `-X`.

## Scanning and git (`internal/gitstatus`)

### Data types

```go
type Folder struct {
    Name       string // relative to the root: "repo", or "org/repo" with -depth
    Path       string
    IsRepo     bool
    Loaded     bool   // status fetched (always true for non-repos)
    Err        string // git's error, if status could not be read
    Status     RepoStatus
}

type RepoStatus struct {
    Branch       string // "" when detached
    Detached     bool
    OID          string // "" when there are no commits yet
    Upstream     string // e.g. "origin/main"
    UpstreamGone bool
    Ahead, Behind                          int
    Staged, Modified, Untracked, Conflicts int
    Stashes      int
    Files        []FileChange // {Code: "M.", Path: "x.go"}
    LastCommit   string       // "abc1234 subject (2 days ago)"; only when asked for
    CommitTime   time.Time    // when the last commit was made; only when asked for
    LastFetch    time.Time    // FETCH_HEAD's modification time; zero if never fetched
}
```

`RepoStatus.Dirty()` is true when any of `Staged`, `Modified`, `Untracked` or
`Conflicts` is non-zero.

### `ListFolders(root, showHidden, depth)`

- `os.ReadDir(root)`, skipping names starting with `.` unless `showHidden`.
- `os.Stat` (not `Lstat`) each entry, so symlinks to directories are followed
  and everything that isn't a directory is dropped.
- `IsRepo(path)` is just "does `path/.git` exist". It matches both a `.git`
  directory (normal clone) and a `.git` file (worktrees, submodules). It is a
  single `stat`, so the list can be shown before any git process runs. It
  does not detect bare repositories, or folders that are *inside* a work tree
  without being its top.
- Non-repos are marked `Loaded` immediately; repos are not.
- With `depth` above 1, each folder that is *not* a repository is read
  again, recursively, down to `depth` levels. Below the top level only
  repositories are kept, named by their path relative to the root with `/`
  between levels (`org/repo`). A repository is never looked inside, so
  submodules and vendored repos aren't reported. Symlinks are still followed,
  and `depth` bounds any loop. An error reading `root` is returned; folders
  further down that can't be read are skipped.
- The result is sorted by `lessName`: level by level and ignoring case, so
  `org/a` comes straight after `org` and before `org-tools`. (A plain string
  sort would put `org-tools` first, because `-` sorts before `/`.)

With the default depth of 1, nested repositories are never reported (the
end-to-end test checks this; `TestListFoldersDepth` covers depths 1 to 3).

### `LoadStatus(dir, withLastCommit)`

Runs:

```sh
git -C <dir> status --porcelain=v2 --branch --show-stash
```

and, if `withLastCommit` is set and the repo has at least one commit:

```sh
git -C <dir> log -1 --format='%ct %h %s (%cr)'
```

`parseLastCommit` splits off the leading Unix time (`%ct`) into
`CommitTime`, which sort by last commit uses, and keeps the rest as
`LastCommit`.

`LastFetch` is read without running git: `gitDir` finds the repository's git
directory (`.git` itself, or the directory named by a `.git` file's
`gitdir:` line, read up to 4 KB), and `lastFetch` takes the modification time
of `FETCH_HEAD` there. git rewrites `FETCH_HEAD` on every fetch, whoever runs
it. It is a per-worktree file, so a linked worktree's lives in its own git
directory, which is the one its `.git` file points to;
`TestLastFetchInWorktree` checks this.

The interactive UI passes `withLastCommit = true` because the detail pane
shows the last commit. `-p` passes `false`: its table has no last-commit
column, and skipping the second process roughly halves the time a scan
takes (0.91s → 0.49s over 46 repos).

A failure of the `log` call is ignored (the detail pane just omits the last
commit); a failure of `status` is returned as the folder's error.

### `runGit`

Every git invocation goes through `runGitWith(dir, timeout, noTerminal, args…)`;
`runGit` is the usual form, with `gitTimeout` and a terminal. It:

- uses `exec.CommandContext` with a timeout: **15 seconds** (`gitTimeout`) for
  status and log, so a
  huge or broken repository (or a hung network filesystem) can't stall the
  list; a timeout is reported as `git timed out`;
- sets **`cmd.WaitDelay`** (`gitWaitDelay`, 2 seconds). When the timeout kills
  git, a process git started (a git-lfs filter, an fsmonitor hook) may still
  hold the output pipes open, and by default Go waits for them to close
  however long that takes. With `WaitDelay` Go stops waiting for them 2
  seconds after the kill, so a timed-out repo is reported within about 17
  seconds;
- sets **`GIT_OPTIONAL_LOCKS=0`**, so `git status` does not take
  `.git/index.lock` to refresh the index. Without this, Kooper Git Status could make
  a concurrent `git commit` in another terminal fail with "index.lock exists";
- sets **`GIT_TERMINAL_PROMPT=0`**, so git never blocks waiting for
  credentials;
- passes **`-c core.fsmonitor=false`**, unless `KOOPERGITSTATUS_FSMONITOR=1`.
  `git status` runs whatever command a repository's config names in
  `core.fsmonitor`, and Kooper Git Status runs it in every folder it lists before any
  key is pressed, so a `.git` folder from an unpacked archive could otherwise
  run a program just by being listed. `-c` settings are passed on to the git
  processes git starts, so this covers submodules too. Clean filters
  (`filter.<name>.clean`/`.process`, e.g. git-lfs) can still run; disabling
  them would make filtered files look modified. The README's Safety section
  says so;
- on failure, returns only the first line of stderr with any `fatal: ` prefix
  removed, which keeps the message short enough for the detail pane.

### `Fetch(dir)`

Runs `git fetch --quiet` through `runGitWith` with `fetchTimeout` (60 seconds)
and `noTerminal`. That calls `detachFromTerminal`, which on Unix starts git in
a new session (`Setsid`), so it has no controlling terminal. git's own
prompts are already off (`GIT_TERMINAL_PROMPT=0`), but ssh asks for a
passphrase by opening `/dev/tty` directly, and under the full-screen UI that
prompt would take over the screen and compete for keystrokes. Without a
terminal, ssh fails instead (or uses `SSH_ASKPASS` or an agent). This
approach was chosen over setting `GIT_SSH_COMMAND="ssh -o BatchMode=yes"`,
which would override the user's own `GIT_SSH_COMMAND` or a repo's
`core.sshCommand`. On other systems (Windows) `detachFromTerminal` does
nothing.

The fetch uses the repo's own configuration (remote, refspecs, `fetch.prune`,
credential helper, SSH command), as `git fetch` run by the user would.

### `ParseStatus` — porcelain v2

Porcelain v2 is git's stable machine-readable format. Lines are dispatched on
their first character:

| Line                         | Meaning                    | Handling                                            |
|------------------------------|----------------------------|-----------------------------------------------------|
| `# branch.oid <sha>`         | current commit             | `OID`, unless `(initial)` (no commits yet)          |
| `# branch.head <name>`       | current branch             | `Branch`, or `Detached` if `(detached)`             |
| `# branch.upstream <ref>`    | upstream                   | `Upstream`                                          |
| `# branch.ab +A -B`          | ahead / behind counts      | `Ahead`, `Behind`                                   |
| `# stash <n>`                | stash count                | `Stashes`                                           |
| `1 XY sub mH mI mW hH hI path` | ordinary change          | split into 9 fields; the path is the rest of the line, so spaces survive |
| `2 XY … Xscore path\torig`   | rename or copy             | 10 fields; shown as `orig → path`                   |
| `u XY sub m1 m2 m3 mW h1 h2 h3 path` | unmerged (conflict) | 11 fields; counts as a conflict                    |
| `? path`                     | untracked                  | counts as untracked                                 |

For `1` and `2` lines, `XY` is the two-letter status. `X` (index) not `.`
counts the file as **staged**; `Y` (work tree) not `.` counts it as
**modified**. A file changed in both places counts towards both.

**Upstream gone.** git prints `branch.upstream` whenever an upstream is
configured, but omits `branch.ab` when the upstream ref doesn't exist locally
(the branch was deleted on the remote and pruned, or was never pushed). The
parser records whether it saw `branch.ab`; `UpstreamGone` is
`Upstream != "" && !sawAB`.

The scanner buffer is raised to 1 MiB per line so very long paths don't abort
parsing.

Ignored files (`!` lines) are never requested, and paths are not
NUL-terminated (`-z` is not used), so git may quote paths that contain unusual
characters; they are shown as git prints them.

### `Branches(dir)` and `Switch(dir, branch)`

`Branches` runs one `git for-each-ref` over `refs/heads` and `refs/remotes`,
with NUL-separated fields. Remote branches with a local branch of the same
name are left out, since checking those out means the local one, and so are
symbolic refs (`origin/HEAD`).

`Switch` runs `git switch`, with `-c name --track` for a remote branch. It
never passes `--force` or `--merge`, so git refuses when uncommitted changes
would be overwritten. Names starting with `-` are refused: git doesn't create
them, but a crafted `.git` folder can hold a branch called `-f`, which
`git switch` would read as an option to drop changes. The timeout is 10
minutes, because killing git while it writes files leaves the work tree half
switched and `index.lock` behind. Like a fetch, it runs without a terminal.

## The interactive UI (`internal/ui`)

### Bubble Tea in brief

Bubble Tea follows the Elm architecture. A `model` value holds all state.
`Init` returns the first command; `Update(msg)` returns a new model and
optionally a command; `View()` renders the model to a string. A **command**
(`tea.Cmd`) is a function the runtime runs on its own goroutine; whatever it
returns is delivered back to `Update` as a message. All I/O therefore happens
in commands, and the model is only ever touched from `Update`.

### State

```go
type model struct {
    theme      Theme
    root       string     // folder being listed
    showHidden bool
    depth      int        // see ListFolders
    filter     filterMode // all / repos / attention
    sortBy     sortMode   // name / status / last commit
    search     string     // only names containing this are shown
    searching  bool       // keys go to the search box

    folders []Folder
    visible []int // indices into folders that pass the filter
    cursor  int   // index into visible
    offset  int   // first visible row on screen

    gen      int           // bumped on every rescan
    shownGen int           // gen of the list currently shown
    pending  int           // repos still loading
    lim      gitstatus.Limiter // limits concurrent git processes

    fetching map[string]bool // paths with a fetch running
    fetchLim gitstatus.Limiter // limits fetches, separately from lim
    fetchAll fetchProgress   // total/done/failed of a ctrl+f

    switching map[string]bool // paths with a git switch running

    menu     bool          // the menu is open
    menuMiss string        // the last key pressed that isn't in it
    branches *branchesView // the branches box; nil if closed

    selectAfter string // folder to select when the next scan arrives
    width, height int
    err      error  // error listing the root
    flash    string // one-line message above the footer
    flashErr bool
}
```

### Messages

| Message          | Produced by                         | Effect in `Update`                                        |
|------------------|-------------------------------------|-----------------------------------------------------------|
| `tea.WindowSizeMsg` | the runtime                      | store size, re-clamp the scroll position                  |
| `foldersMsg`     | `scanCmd` (`ListFolders`)           | replace the list, restore the selection, start one `loadStatus` per repo |
| `statusMsg`      | `loadStatus` (`LoadStatus`)         | fill in that folder's status, decrement `pending`, refilter |
| `shellDoneMsg`   | `tea.Exec` callback after the shell exits | flash any error, reload that one folder's status   |
| `fetchDoneMsg`   | `fetchCmd` (`Fetch`)                | clear the folder's `fetching` mark, report the result (or count it towards the `ctrl+f` summary), reload its status |
| `branchesMsg`    | `branchesCmd` (`Branches`)          | fill the branches box, if it is still open for that repo  |
| `switchDoneMsg`  | `switchCmd` (`Switch`)              | clear the `switching` mark, report the result, reload the folder's status |
| `tea.MouseMsg`   | the runtime, while the menu is open | run the action clicked, or close the menu                 |
| `tea.KeyMsg`     | the runtime                         | clear the flash, then `handleKey`                         |

### Scan lifecycle and stale results

The listing appears in two phases: the folder list first (cheap, one
`ReadDir` plus a `stat` per entry), then each repository's status as it
arrives. Rows show `checking…` until then, and the title bar counts the
outstanding ones.

Because commands run asynchronously, results from an old scan can arrive after
the user has moved to another folder or pressed `r`. Every scan is tagged with
a **generation number**:

- `scan()` increments `m.gen` and starts `scanCmd`, which captures the gen.
- `foldersMsg` and `statusMsg` carry the gen they were started under.
- `Update` drops any message whose gen isn't the current one.

`shownGen` records which gen the list on screen came from; while it lags
behind `gen` and there is no list yet, the view shows `Scanning…`.

One subtlety: Bubble Tea discards any change `Init` makes to the model, so
`Init` must not call `scan()` (which would bump `gen` on a copy and make the
first results look stale). Instead `newModel` starts at `gen: 1` and `Init`
calls `scanCmd()` directly. `TestStartupAndNavigation` is the regression test
for this.

`statusMsg` re-checks `IsRepo`, so a folder whose `.git` vanished between the
two phases is shown as `not a repo` rather than an error.

### Concurrency

Both modes share the same limit on git processes, defined once in `gitstatus` (`Limiter`):

```go
type Limiter chan struct{}               // buffered: one slot per git process
func NewLimiter() Limiter                // max(4, runtime.NumCPU()) slots
func (l Limiter) Do(fn func())           // run fn once a slot is free
func (f *Folder) SetStatus(RepoStatus, error) // record a LoadStatus result
func LoadAll(folders []Folder, withLastCommit bool, lim Limiter)
```

This keeps a folder with hundreds of repos from forking hundreds of processes
at once, while still loading a typical folder in roughly the time of its
slowest repository.

**Interactive.** `foldersMsg` returns a `tea.Batch` with one command per
repository, so the runtime starts them all at once. Each command runs its
`LoadStatus` inside `m.lim.do`, and returns a `statusMsg` as soon as it is
done, so rows fill in one by one. `Update` records the result with
`SetStatus`. The model itself is never shared between goroutines: commands
receive only plain values (path, gen, the limiter) and return messages.

**`-p`.** `LoadAll` starts one goroutine per repository under a
`sync.WaitGroup`, each running inside the limiter and writing only its own
`Folder` element, and returns when all are done.

### Selection, filtering and navigation

- `visible` holds the indices of the folders shown, in display order;
  `cursor` indexes `visible`. `refilter()` rebuilds it: it keeps the folders
  that pass the filter *and* the search (`matches`: the name contains the
  search text, ignoring case), then sorts them with `less`.
- `less(a, b)` compares by the sort key (`statusRank` for status, newest
  `CommitTime` first for last commit) and breaks ties by index into
  `folders`, which is name order. That makes it a strict total order, which
  the next step relies on.
- To keep the selection, `refilter` binary-searches the new list for the
  first folder that doesn't sort before the old selection. If the old
  selection is still shown, that finds it exactly. If it has gone (in "needs
  attention" mode, a repo that turned out clean), that finds the folder that
  would have followed it; if there is none, `clamp` moves the cursor to the
  last row. Either way the cursor stays where the user was rather than
  jumping to the top, and changing the sort keeps the same folder selected.
  This compares indices into `folders`, which is safe because `refilter`
  never runs across a change of `folders`; a new listing (`foldersMsg`)
  restores the selection by path instead.
- In status order, rows move as statuses arrive, since each `statusMsg`
  refilters.
- `filterAttention` keeps repos for which `Folder.NeedsAttention` is true: an error,
  `Dirty()`, ahead or behind. Rows not yet loaded count as needing attention,
  so they don't disappear and reappear as statuses arrive.
- `clamp()` keeps `cursor` in range and adjusts `offset` so the cursor row is
  on screen, without scrolling past the end.
- **Going up** (`←`) calls `changeDir(parent, oldRoot)`: the old root is put in
  `selectAfter`, so when the parent's listing arrives the folder you came from
  is selected. **Going in** (`→`) calls `changeDir(child, "")`.
- On a plain rescan (`r`, `a`), the currently selected folder is reselected.
- `changeDir` clears the search, since names differ in the new folder; the
  filter, sort and depth carry over.

### Search

`/` sets `searching`. While it is set, `handleKey` hands every key to
`handleSearchKey`: printable keys and space append to `search`, backspace
removes the last rune (or closes the box when the search is empty), the
arrow and page keys still move, `enter` closes the box but keeps the search,
`esc` clears it, and `ctrl+c` still quits. Every key refilters, so the list
narrows as you type. The line above the footer shows the box (`/text▏  2 of
4`), or a summary while a search is kept (`Search: text  2 of 4 · / to change
· esc to clear`). A flash message takes that line over until the next key.
In normal mode `esc` clears a kept search before doing anything else.

### Fetching

`F` marks the selected repo in `fetching` and returns `fetchCmd`, which runs
`Fetch` inside `fetchLim`. That is a second limiter, separate from `lim`, so
that status loads (and a rescan) don't queue behind slow network fetches.
`ctrl+f` does the same for every repo in the listing (not only the visible
ones) that isn't already being fetched, and records the total in `fetchAll`.

While a path is in `fetching`, its row's STATUS shows `fetching…`, and the
title bar counts the fetches running. When `fetchDoneMsg` arrives the mark
is removed and the result reported. A single fetch flashes
`Fetched <name>` or the error. For `ctrl+f`, results are counted and a
summary is flashed when the last one arrives. Then `reload` reads that
folder's status again, even after a failure, since a partial fetch may still
have updated refs. `fetching` is keyed by path and isn't cleared by
`changeDir`, so fetches started before moving to another folder still finish
cleanly.

The detail pane's branch line ends with `· fetched 3h ago` (`ago` formats
it) from `LastFetch`, or `· never fetched` for a repo with an upstream and
no `FETCH_HEAD`.

### The menu and the branches box

Both are framed boxes that `View` draws over the finished list with
`overlay`, which cuts each styled line around the box with `x/ansi`.

`menuGroups` lists the menu's actions as keys and labels only. `runMenu`
closes the menu and hands the key to `handleKey`, so an action is the same
with and without the menu. `menuBox` returns where each action is on screen
as well as the drawing, for clicks. Opening the menu turns mouse reporting on
and closing it turns it off, so the terminal's own text selection works the
rest of the time; `tea.Sequence` makes sure it is off before a shell starts.

`branchesView` is replaced by a changed copy on every key, since the model is
a value. When a fetch of its repo finishes the branches are read again and
the same one stays selected.

### Opening a shell

`enter` returns `tea.Exec(&terminal.ShellCommand{Dir: dir}, callback)`. `ShellCommand`
implements Bubble Tea's `ExecCommand` interface (`SetStdin`, `SetStdout`,
`SetStderr`, `Run`). Bubble Tea leaves the alt screen, restores the terminal
to normal mode, runs the shell attached to the real terminal, and when it
exits restores the UI and delivers the callback's `shellDoneMsg`. The model
then marks that folder unloaded and runs `loadStatus` for it alone, so
changes made in the shell show up at once.

`userShell()` picks the shell: `$SHELL`, else `/bin/sh`; on Windows `pwsh.exe`
if found, else `%COMSPEC%`, else `cmd.exe`. The child gets
`KOOPERGITSTATUS_SUBSHELL=1` in its environment.

### Layout

The screen is built line by line and always has exactly `height` lines, each
exactly `width` cells wide. Anything else makes the terminal scroll and the
UI jitter, so `TestViewFitsWindow` checks this for several sizes and both
themes.

```
title bar                          1
blank                              1
column header                      1
folder rows                        listRows()
rule (═ or ─)                      1
detail pane                        detailRows()
flash message / blank              1
footer bar                         1
```

- `detailRows() = max(0, min(10, max(4, height/3), height-7))`: about a third
  of the screen, between 4 and 10 lines, but never so many that no list row is
  left.
- `listRows() = max(1, height - 6 - detailRows())`.
- A status note (`Scanning…`, an error, an empty folder, nothing matching the
  filter) takes one of the list rows.

Column widths are fixed for BRANCH (18), SYNC (10), CHANGES (16) and
STATUS (12) with a gap of 2; FOLDER gets whatever is left (at least
`minNameWidth`, 12).

FOLDER and STATUS are always shown. `columns()` decides which of the other
three fit: when the window is too narrow for all of them it drops CHANGES
first (below 78 columns), then SYNC (below 60), then BRANCH (below 48). The
STATUS label already summarises what those columns say, and the detail pane
shows everything for the selected folder. `cells()` pads the text of each
shown column to its width, and `joinCells()` puts the gaps between them.
The header and every row are built from these, so the columns always line
up. `-p` is unaffected: scripts get the full table whatever the terminal
width.

**Rendering lines.** A line is a list of `seg{text, style}` drawn on a *base*
style (`Body`, `Bar` or `Selected`). `model.line` renders each segment with
`seg.style.Inherit(base)`, so a segment only has to set a foreground and the
line's background shows through. It measures each segment with
`runewidth.StringWidth`, truncates with `…` at the right edge, and pads the
rest of the line with spaces in the base style so the background fills the
whole width. `textutil.Pad(s, w)` does the same for a single cell.

**Control characters.** Both `model.line` and `textutil.Pad` first pass text through
`textutil.Clean`, which replaces C0 control characters, DEL, C1 control characters
(U+0080–U+009F) and invalid UTF-8 bytes with `?`. Folder names, commit
subjects, file paths and git's error messages all come from repositories,
and an escape sequence in any of them could otherwise change the window
title, rewrite the screen or set the clipboard (OSC 52). Because every
on-screen string goes through `line`, this needs no care at each call site.
`-p` gets the same through `textutil.Pad`, plus an explicit `textutil.Clean` on its unpadded
STATUS cell, and the "Opening a shell in…" banner cleans its path. `textutil.Clean`
returns its argument unchanged, without allocating, when there is nothing to
replace. Only the displayed text is cleaned: `Folder.Path` keeps the real
name, so opening a shell or terminal still works for such folders.

The **selected row** is rendered as a single segment on the `Selected` style,
without per-column colours, so it reads as one solid bar.

In the **detail pane**, file changes are listed until the pane is full; the
last line then becomes `… and N more`. `fileCode` colours the two letters of
each XY code separately (staged and unstaged colours), and conflict codes
(`U?`, `?U`, `AA`, `DD`) as errors. git lists a new untracked folder as one
`?? dir/` entry without its files (and counts it once in CHANGES), so such
entries are marked `(new folder, counted once)`.

The **footer** lists keys most-important-first, because on a narrow terminal
the end of the line is truncated.

### Status label

`Folder.Label` turns a `Folder` into the STATUS text and a `gitstatus.Kind`
(muted, clean, dirty, ahead, behind, bad) that the theme maps to a style. The
checks run in a fixed order and the first match wins: not a repo, checking,
error, conflicts, uncommitted, diverged, unpushed, behind, no commits, clean.
The same function is used by `-p` mode, so both outputs agree.

## Themes (`internal/ui/theme.go`)

A `Theme` is a struct of named `lipgloss.Style`s (body, bars, header, label,
selected row, accent, dim, rule, message, error, changes, one per status kind,
and staged/unstaged), plus the rule character. Themes are registered in the
`themes` map by name; `ThemeNames()` returns them sorted, `LookupTheme` is
case-insensitive, and `nextTheme` (`c`) cycles through them in name order.

- **`blue`** uses colours 16–255 of the xterm 256-colour palette (for example
  21 blue, 30 cyan, 28 green, 227 yellow). Terminal colour schemes only remap
  colours 0–15, so this theme looks the same in every terminal. It uses `═`
  for the rule. Every foreground has a contrast ratio of at least 4.5:1
  against the background it is drawn on (WCAG AA for normal text).
  `TestBlueThemeContrast` computes this from the palette, so a new colour that
  is too faint fails the tests. Keys in the bars are bold black (4.8:1)
  rather than maroon (2.4:1), and orange is colour 215 (4.7:1) rather
  than 208 (3.6:1).
- **`bw`** sets no backgrounds and uses only ANSI colours 1–8, so it follows
  the terminal's own scheme (light or dark). The current row is reverse video
  and the rule is `─`.

lipgloss (via termenv) detects the terminal's colour support and downgrades
colours when needed.

To add a theme, write a `func() Theme` and add it to the `themes` map; it is
then accepted by `-theme`, `KOOPERGITSTATUS_THEME` and the `c` key, and covered by
`TestViewFitsWindow` automatically.

## Opening a terminal window (`internal/terminal`)

`terminal.OpenWindow(dir)` launches a terminal and returns without waiting for
it. `startDetached` sets `cmd.Dir = dir`, calls `Start`, and reaps the child
with `go cmd.Wait()` so it doesn't linger as a zombie.

| OS        | Behaviour                                                                 |
|-----------|---------------------------------------------------------------------------|
| macOS     | `open -a <App> <dir>`. The app is `$KOOPERGITSTATUS_TERMINAL`, else derived from `$TERM_PROGRAM` (`iTerm.app` → iTerm, `ghostty` → Ghostty, `WezTerm`, `WarpTerminal` → Warp), else Terminal. |
| Windows   | `wt.exe -d .` if Windows Terminal is installed, else `cmd /c start "" cmd`, in both cases started in the folder. |
| Linux/BSD | the first of x-terminal-emulator, gnome-terminal, konsole, xfce4-terminal, kitty, alacritty, wezterm, foot, xterm found on `PATH`, each with its own working-directory flag where it has one. |

On every OS but macOS, `$KOOPERGITSTATUS_TERMINAL` is a command template: it is
split on whitespace and `{dir}` in each word is replaced with the folder path.
Because the split happens before substitution, a path with spaces stays one
argument; but the template itself can't contain quoted arguments with spaces.
If it has no `{dir}`, the working directory set by `startDetached` is what puts
the terminal in the right place.

**Why the Windows commands contain no path.** `cmd.exe` treats `&`, `|`, `<`,
`>` and `^` as operators, and `wt.exe` splits its command line at `;`. Neither
follows the quoting rules Go uses when it builds a Windows command line, and
Go only quotes an argument that contains a space or tab. So a folder named
`x&calc` or `x;calc` in a path would run `calc`. `windowsTerminalCommand`
therefore returns a fixed command that takes no folder, and the folder is
given only as the working directory. Both `start` and `wt -d .` open the new
window there. A `KOOPERGITSTATUS_TERMINAL` template that uses `{dir}` puts the
path back on the command line, so on Windows the README recommends leaving
it out.

## Print modes (`-p` and `-json`)

Print mode is split in two so the output format can be tested without git:

- `collect(root, showHidden, depth)` gets the data: it lists the folders and
  calls `LoadAll` without the last commit (see *Concurrency*).
- `writeJSON(w, folders)` writes a JSON array with one object per folder:
  `name`, `path`, `is_repo`, `status` (the STATUS label), `error` (only
  when set) and `repo` (only for repos whose status was read: branch,
  detached, commit, upstream, upstream_gone, the counts, `last_fetch` in RFC
  3339 when known, and `files` with each file's XY code and path). It is
  indented, with HTML escaping off so `→` in rename paths stays readable.
  The encoder escapes control characters (`\u001b`), so the output is safe to
  print as well as to parse. `TestWriteJSON` pins the exact output.
- `writeTable(w, folders)` formats it as an uncoloured table: FOLDER (as wide
  as the longest name, capped at 40), BRANCH, SYNC, CHANGES and STATUS, using
  the same `textutil.Pad`, `BranchName`, `SyncText`, `ChangesText` and `Label` as
  the UI. A git error is appended to the status (`error: <message>`), and
  trailing spaces are trimmed from each line. It writes through a
  `bufio.Writer` and returns the flush error, so a failed write is reported
  rather than lost.

Scripts parse this table, so `TestWriteTable` pins its exact layout. Change
the expected table there only on purpose.

## Exit codes

| Code | When                                                        |
|------|-------------------------------------------------------------|
| 0    | normal exit                                                 |
| 1    | the directory doesn't exist or isn't a directory; listing failed in `-p` or `-json` mode; the UI failed to start |
| 2    | usage error (too many arguments, unknown flag, unknown theme even with `-p`, `-depth` below 1) |

## Tests

Run with `make test` (or `make test-race`). Each package has its own tests:

| Package | What the tests cover |
|---|---|
| `app` | the exact `-p` table and `-json` output; exit codes and messages (`--version`, `-h`, unknown flag, too many arguments, a bad theme with `-p`, a missing directory, a file); `-p` and `-json -depth 2` end to end; no control characters in the table |
| `gitstatus` | the porcelain v2 parser (renames, conflicts, stashes, detached, no commits, upstream gone); real repos in temporary folders; `-depth` 1–3; the git timeout with a lingering child; fetching from a real local remote, including from a linked worktree; listing branches, and switching without losing changes; a repo's `core.fsmonitor` command not run (and run with `KOOPERGITSTATUS_FSMONITOR=1`) |
| `ui` | the view fits the window at every size and theme; startup and `←`/`→` navigation; search; sort modes; filters keeping the selection; narrow terminals keeping STATUS; `blue` theme contrast (WCAG 4.5:1); `esc` not quitting; fetch keys; the menu by key and by click; searching and checking out branches; no control characters on screen; the version on the opening screen; the help and What's new screens |
| `terminal` | the Windows terminal commands contain no folder path; the shell banner is clean |
| `textutil` | `Clean` and `Pad` |
| `version` | `Version` and `Releases` are consistent; `--version` text; release notes Markdown; `CHANGELOG.md` up to date; README mentions the version; every Go file has the licence header; `LICENSE`, `NOTICE` and `THIRD_PARTY_LICENSES.md` are present and complete |

Tests that need git skip themselves if it isn't installed; tests that use a
shell script as a fake git or hook skip on Windows.

The UI tests drive the model without a terminal: `drive()` runs a command,
feeds the resulting message back into `Update`, and recurses (expanding one
level of `tea.BatchMsg`), which is enough to play a scan through to completion.

## Build and release

See [development.md](development.md) for the Makefile targets and how a
release is made. In short: `make package` cross-compiles with
`CGO_ENABLED=0 -trimpath -ldflags '-s -w'` for Linux, macOS, Windows and
FreeBSD, packs each binary with the README, CHANGELOG and licence files
(`.zip` for Windows, `.tar.gz` otherwise), and writes `SHA256SUMS` and the
release notes. Pushing a `v*` tag runs the same on GitHub Actions and
publishes the release.

## Known limitations

- Ahead/behind counts are only as fresh as the last fetch; `F`/`ctrl+f`
  fetch on request, never automatically.
- With `-depth`, plain folders below the top level aren't listed, and
  repositories inside other repositories are never found.
- A fetch can't prompt for a password or passphrase; repos that need one
  must use an SSH agent or a credential helper. On Windows the fetch isn't
  detached from the console.
- Bare repositories, and folders inside a work tree but not at its top, show
  as `not a repo`.
- Stash counts need git 2.35+ (older versions just don't show them).
- `KOOPERGITSTATUS_TERMINAL` templates can't contain quoted arguments with spaces.
- A repository's clean filters can still run during `git status` (see `runGit`).
- The Windows terminal commands have been built and unit-tested, but not yet
  run on Windows.
