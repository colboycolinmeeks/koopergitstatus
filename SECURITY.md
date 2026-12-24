# Security policy

## Supported versions

Security fixes are made for the latest release. Please upgrade to it before
reporting a problem.

| Version | Supported |
|---|---|
| 1.0.x (latest) | Yes |
| Earlier development builds | No |

## Reporting a vulnerability

Please **do not report security problems in public issues**. Instead, report
them privately, either way:

- with GitHub's **[Report a vulnerability](https://github.com/colboycolinmeeks/koopergitstatus/security/advisories/new)**
  form (the repository's **Security** tab), or
- by email to [support@colinmeeks.com](mailto:support@colinmeeks.com), with
  "Kooper Git Status security" in the subject.

Please include:

- the version (`kgs --version`), `git --version` and operating system;
- what the problem is and what an attacker could do with it;
- steps, or a folder layout, that reproduces it.

Kooper Git Status is maintained by one person in their own time, so there is
no guaranteed response time. You should hear back within a week. Once the
problem is confirmed, a fix will be released as soon as practical, and you
will be credited in the release notes unless you would rather not be.

## What counts as a vulnerability

Kooper Git Status runs `git` in every repository it lists, before you press
a key, so it is built to be safe to point at folders you didn't create.
Examples of things to report privately:

- listing a folder (without pressing `F`, `ctrl+f`, `enter` or `t`) causing a
  program to run that the folder's contents chose, other than through the
  git filters described below;
- text from a repository (a folder name, commit subject, branch, file path or
  git message) reaching the terminal as an escape sequence;
- a folder name causing `t` (new terminal window) to run a different command;
- Kooper Git Status changing a repository, its index or its config, other than
  by the fetch or checkout you asked for;
- checking out a branch losing uncommitted changes;
- release downloads that don't match `SHA256SUMS`.

### By design

These are documented in the README's **Safety** section and are not
vulnerabilities:

- **git filters run.** If a file may have changed, `git status` can run a
  repository's clean filter (git-lfs, for example), as any git command does.
- **Fetching uses the repository's settings.** `F` and `ctrl+f` run
  `git fetch`, which uses the remote, `core.sshCommand` and credential
  helper the repository's config names.
- **Checking out runs hooks and filters.** Choosing a branch (`b`, `enter`)
  runs `git switch`, which runs the repository's `post-checkout` hook and
  filters.
- **`KOOPERGITSTATUS_FSMONITOR=1`** lets git run each repository's
  `core.fsmonitor` command again, as you asked.
- **Your shell is yours.** `enter` starts your own shell in the folder, and
  `KOOPERGITSTATUS_TERMINAL` runs the command you set.
