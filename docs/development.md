# Development

## Building and testing

You need Go (see `go.mod`; Go downloads a newer toolchain automatically if
needed), `git` and `make`. Run `make help` for every target.

| Target | What it does |
|---|---|
| `make` / `make build` | Build `bin/kgs`, stamping the build date (the version comes from `internal/version/version.go`) |
| `make run ARGS=~/git` | Build and run (default: the parent folder) |
| `make debug` | Build with debug symbols and the race detector |
| `make test` / `make test-race` | Run the tests |
| `make cover` | Coverage summary, plus `coverage.html` |
| `make check` | Format check, `go vet` and the tests, as CI runs them |
| `make fmt` / `make lint` | `gofmt`; `golangci-lint` or `staticcheck` if installed, otherwise `go vet` |
| `make docs` | Regenerate `CHANGELOG.md` and `THIRD_PARTY_LICENSES.md` |
| `make licenses` | Regenerate just `THIRD_PARTY_LICENSES.md` (run it after changing dependencies) |
| `make version` | Print the version that will be built |
| `make release` | Cross-compile into `dist/` for Linux, macOS, Windows and FreeBSD |
| `make package` | `make release`, then archives, `SHA256SUMS` and `RELEASE_NOTES.md` in `dist/` (what GitHub releases publish) |
| `make install` | Install `kgs` into `$GOBIN` (or `$GOPATH/bin`) |
| `make clean` | Remove build output |

`CHANGELOG.md` and `THIRD_PARTY_LICENSES.md` are generated. Tests (and CI)
fail if they don't match the code, so run `make docs` after changing release
notes or dependencies. Every Go file must start with the licence header (see
[CONTRIBUTING.md](../CONTRIBUTING.md#code-style)).

## Layout

```
cmd/kgs/main.go        entry point: calls app.Run
internal/app/          flags, --version, exit codes, -p and -json output
internal/gitstatus/    listing folders, running and parsing git, fetching, branches, status labels
internal/ui/           the Bubble Tea screen: model, keys, drawing, themes, the menu, branches, help and What's new
internal/terminal/     opening a terminal window; running a shell in this one
internal/textutil/     making text safe for the terminal; fitting it to columns
internal/version/      the version, release notes, --version text, CHANGELOG generation
internal/testutil/     helpers shared by tests
scripts/               third-party licence generation
docs/                  this file and the implementation notes
```

[implementation.md](implementation.md) describes each package and the
design decisions in detail.

## Testing

Each package has its own tests, next to the code. Tests that need git skip
themselves if it isn't installed.

The interactive screen is a Bubble Tea model, so it can be tested without a
terminal: build one with `newModel`, send it a `tea.WindowSizeMsg` and keys
(`press(m, "down", "F")` in the `ui` tests), and check what `View()` returns,
with `ansi.Strip` to remove the colours. `drive` runs a command the way Bubble
Tea would and feeds the messages it produces back into the model, so a scan
or a fetch can be played through to the end.

Output that scripts rely on, the `-p` table and the `-json` fields, is
pinned exactly by `TestWriteTable` and `TestWriteJSON`. If you change either
on purpose, update the test and say so in the release notes.

## Versions and releases

The version is `Version` in [internal/version/version.go](../internal/version/version.go),
and `Releases` in the same file holds the notes for every release, newest
first. Those notes are shown by **What's new** (`w`), and generate
`CHANGELOG.md` and the GitHub release description. `kgs --version` prints the
version with the commit and date the binary was built from:

```
$ kgs --version
Kooper Git Status 1.1.0 "Branches"
The git status of every repository in a folder, in your terminal.

  Version:     1.1.0
  Release:     Branches
  Released:    2026-12-24
  Commit:      0123456789ab
  Built:       2026-12-24T12:00:00Z
  Go:          go1.27.4
  Platform:    linux/amd64

Copyright 2026 Colin Meeks. Licensed under the Apache License 2.0.
Source, releases and issues: https://github.com/colboycolinmeeks/koopergitstatus
```

To make a release:

1. Set `Version` and add an entry at the top of `Releases` (version, name,
   date, notes).
2. Update the version in `README.md`: the release badge, the current
   version line and the download file names (a test checks the first two).
3. Run `make docs` and `make check`, and commit.
4. Tag and push:

   ```sh
   git tag -a v1.1.1 -m "Kooper Git Status 1.1.1"
   git push origin main v1.1.1
   ```

The [release workflow](../.github/workflows/release.yml) checks that the tag
matches `Version`, runs the tests, builds the archives for Linux, macOS,
Windows (amd64 and arm64) and FreeBSD (amd64), with
`SHA256SUMS`, and publishes the GitHub release with the notes for that
version. To build the same files locally, run `make package`.
