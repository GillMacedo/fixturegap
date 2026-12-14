# fixturegap: find Go testdata files that no test reads

[![CI](https://github.com/GillMacedo/fixturegap/actions/workflows/ci.yml/badge.svg)](https://github.com/GillMacedo/fixturegap/actions/workflows/ci.yml) [![MIT license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

**A Claude Code skill and Go CLI for Go developers. It runs your tests with the `testing` package's own file log turned on and lists every file under `testdata/` that no test opened or embedded: orphaned golden files, table cases a `filepath.Glob` pattern no longer matches, and files a `filepath.Walk` filter skips.**

A golden-file or table test that loads its cases from `testdata` passes when it finds no cases. Rename the fixtures from `.json` to `.yaml` and leave the glob as `*.json`, and the test runs zero cases and stays green. Remove a case from the table and its `.golden` file stays in the repository, checked by nothing. Go doesn't warn about either, and `go test` coverage measures the code, not the fixtures. Jest reports obsolete snapshots; Go has no equivalent for plain `testdata` files.

fixturegap runs `go test` once with `-test.testlogfile`, the log `cmd/go` uses for test caching, which records every `os.Open` and `os.Stat` a test makes. It compares that log, and the `//go:embed` files of each test, with the files on disk.

## What you can ask Claude

- "Which files in our testdata directories are never read by any test?"
- "We renamed the fixtures to .yaml. Do the table tests still load them?"
- "Are there orphaned golden files left over from deleted test cases?"
- "Can I delete anything in testdata without breaking a test?"
- "Our tests are green. Are they actually reading the cases in testdata/cases?"

## Install

As a Claude Code plugin:

    claude plugin marketplace add GillMacedo/fixturegap
    claude plugin install fixturegap@fixturegap-marketplace

Or run it with Go 1.22 or newer, from the module you want to check. It has no dependencies outside this repository:

    go run github.com/GillMacedo/fixturegap/plugin/scripts@v0.1.0

## Example

`examples/shop` is a made-up module with four common problems: a `parser` golden file whose test case was deleted, a `render` test whose glob says `*.json` while the cases are `.yaml`, a `report` test whose `filepath.Walk` keeps `.csv` and skips `march.CSV`, and a `config` test that skips without an environment variable. `--fail-on never` keeps the exit code at 0 for this demo; without it, the run exits 1:

    $ go run ./plugin/scripts --fail-on never --dir examples/shop
    fixturegap 0.1.0: examples/shop, 5 packages with tests, 5 tests passed, 1 skipped; 12 testdata files in 5 testdata directories (1 left out)

    ERROR never-read  parser/testdata/legacy_header.golden
      no test opened, stat'd or embedded it, and no string in the Go source names it
      fix: a test whose glob or file list no longer matches passes without these cases: fix the test so it reads them, or delete them if no test should

    ERROR never-read  render/testdata/cases/ (3 files)
      no test opened, stat'd or embedded any of its 3 files, and no string in the Go source names them
      fix: a test whose glob or file list no longer matches passes without these cases: fix the test so it reads them, or delete them if no test should

    WARN stat-only  report/testdata/rows/march.CSV
      a test stat'd it but no test opened it; filepath.Walk stats every file it visits, so a walk that filters by name or extension does this
      fix: check the walk's filter or the test's file list; delete the file if no test should read it

    WARN named-not-read  config/testdata/prod.conf
      named at config/config_test.go:22, but no test opened or embedded it in this run; a skipped test, a read in init or in TestMain before m.Run, or a subprocess may read it; skipped in example.com/shop/config: TestProduction ("SHOP_CONFIG_PROD not set")
      fix: run with what the skipped tests need, or remove the reference and the file if the code is dead

    2 errors, 2 warnings: 6 of 12 testdata files were not opened or embedded

`config/testdata/defaults.conf` doesn't appear: it is embedded with `//go:embed` in a test file. The `README.md` in `report/testdata/rows` is left out by default. The `cart` package reads its one fixture, so checking it alone stays quiet:

    $ go run ./plugin/scripts --dir examples/shop ./cart/...
    fixturegap 0.1.0: examples/shop, 1 package with tests, 1 test passed, 0 skipped; 1 testdata file in 1 testdata directory

    No problems: the tests opened or embedded the one testdata file.

Add `--format json` for machine-readable output. `tests/examples_test.go` fixes each problem in a copy of the example and checks that the result is clean.

## In CI

Run it as its own step, with the same tags, flags and environment as your test step:

    - run: go run github.com/GillMacedo/fixturegap/plugin/scripts@v0.1.0 --short

It runs the tests itself, once, with `-count=1`, so it takes as long as your test suite.

## How it works

1. `go list -test -json` lists the packages (default `./...`), their test files and their `//go:embed` files.
2. It lists every file in each package's `testdata` directory, and in `testdata` directories of parent directories up to the module root, inside `--dir`.
3. It runs `go test -json -count=1 -exec <itself>`. For each test binary, the `-exec` wrapper adds `-test.testlogfile`, so the `testing` package writes a line for every `open`, `stat` and `chdir`. This is the same log `go test` reads to decide whether a cached result is still valid.
4. A fixture counts as read if a test opened it (`os.Open`, `os.ReadFile`, `os.DirFS`, `os.Root` and everything built on them), or a test file embeds it. Otherwise it is reported. Each string literal in the packages' Go files is checked too, so a file that the source names but the run didn't read is a warning, not an error.

## What it reports

| Code | Severity | Meaning |
|---|---|---|
| `never-read` | ERROR | No test opened, stat'd or embedded the file, and no string in the Go source names it. When every file in a directory is unread, the directory is reported once |
| `stat-only` | WARN | A test stat'd the file but never opened it. `filepath.Walk` stats every file it visits, so a walk that filters by name or extension shows up here |
| `named-not-read` | WARN | A string in the Go source names the file (or a path glob matches it), but the run didn't read it: a skipped test, a read in `init` or in `TestMain` before `m.Run`, or a subprocess |

Each finding names the tests skipped in the package that owns the `testdata` directory, with their `t.Skip` messages, because one of them may be the reader.

## Flags

| Flag | Meaning |
|---|---|
| `--dir DIR` | Module directory to test (default `.`) |
| `--tags TAGS` | Build tags for `go list` and `go test` |
| `--short` | Pass `-short` to `go test` |
| `--bench` | Also run every benchmark once (`-bench . -benchtime 1x`), so fixtures only benchmarks read count |
| `--timeout D` | `go test -timeout` |
| `--ignore REGEXP` | Leave out fixtures whose slash path relative to `--dir` matches (repeatable) |
| `--format text\|json` | Output format |
| `--fail-on error\|warn\|never` | Exit 1 on findings at or above this level (default `error`) |

Package patterns go after the flags. `.gitkeep`, `.keep`, `.gitignore`, `.gitattributes` and files whose names start with `README` are left out by default, and the header says how many.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Nothing at or above `--fail-on` |
| 1 | Findings at or above `--fail-on` |
| 2 | Nothing was reported: the tree didn't load, the tests didn't pass, a log couldn't be read, there was nothing to check, or the flags are wrong. Stdout is empty |

## When it refuses

fixturegap exits 2 and prints only the reason on stderr when it can't trust the run, whatever `--fail-on` says. A failing test may have stopped before the test that reads a fixture, so a failing run is never checked. For example, with `TestTotal` in `examples/shop/cart` changed to expect the wrong total, it prints:

    fixturegap: can't trust the result, nothing was reported: the tests didn't pass, so they may have stopped before reading their fixtures: example.com/shop/cart failed (TestTotal)

It does the same for a missing or empty directory, an empty, garbage or cut-off `go.mod`, a test file that is empty, garbage or cut off, a missing import, a build failure, a failing or panicking test, `os.Exit` in a test, a timeout, a `TestMain` that exits 1, and a `TestMain` that returns or exits 0 before `m.Run` (the package prints `ok`, but its test binary never started the log). It also refuses a tree with no test files, no `testdata` files, or nothing left after `--ignore`, and a pattern that matches no packages. Every one of these is a test in `tests/inputs_test.go`, run with and without `--fail-on never`.

## Limits

- **It runs your tests.** That takes as long as `go test`, and needs whatever your tests need. Use `--short`, `--tags` and environment variables to match CI.
- **Reads it can't see are reported as unread.** The log starts when `m.Run` starts, so a read in a package-level variable or in `TestMain` before `m.Run` is missed. Reads by subprocesses (a test that runs `exec.Command`, a testscript `exec`), by cgo code, and by shell scripts or Makefiles aren't logged either. When the Go source names the file, the finding is a warning. Otherwise use `--ignore`.
- **Files read by other packages.** Only the tests of the listed packages count. Run it on `./...` (the default), or a file another package reads may be reported.
- **Skipped tests don't read.** A test that skips in your run reads nothing. The finding lists the skips; run with what they need.
- **Benchmarks and fuzz targets.** Benchmarks run only with `--bench`. Fuzzing isn't run; the seed corpus under `testdata/fuzz` is read by `go test` itself, so it counts as read.
- **A file opened counts as read.** fixturegap doesn't check what the test did with the contents.

## FAQ

**How do I find unused golden files in a Go project?** Run `go run github.com/GillMacedo/fixturegap/plugin/scripts@v0.1.0` in the module. Golden files whose test case was deleted or renamed are reported as `never-read`.

**Why does my table test pass with no cases?** `filepath.Glob` returns no error when nothing matches, so a loop over its result runs zero times. fixturegap reports the files the glob stopped matching as `never-read`.

**Does it count files embedded with `//go:embed`?** Yes. Embedded files are compiled into the test binary and never opened, so fixturegap reads the embed list from `go list -test`.

**What is `-test.testlogfile`?** A flag of every Go test binary, meant for `cmd/go`. The `testing` package writes each file open, stat, `chdir` and `getenv` to it, and `go test` uses the log to decide whether a cached result is still valid. fixturegap reads the same log.

**Does it change my files?** No. It writes test logs to a temporary directory and deletes them. Your tests run as they do under `go test`, so whatever they write, they write.

**Is it an MCP server?** No. It's a skill with one Go program, so `go run` or `go build` is all it needs.

## Tested on

- **Go 1.22.12 and Go 1.27.4 on linux/arm64.** The tests run the real go command on `examples/shop`, on a copy with every problem fixed (which must be clean), and on small modules the tests write: reads through `os.ReadFile`, `os.DirFS`, a shared `testdata` at the module root, `os.Chdir`, `//go:embed`, a read in a package-level variable, a benchmark-only fixture with and without `--bench`, a fixture read only behind `//go:build integration` with and without `--tags`, and a fuzz seed corpus, and a `--dir` reached through a symlink. CI runs them on linux/amd64 with Go 1.22 and the current release.
- **Input it can't trust:** 28 kinds of bad tree, failed run and bad flag, each with and without `--fail-on never`, must exit 2 with nothing on stdout. Unit tests feed empty, garbage, cut-off and HTML test logs, `go test -json` streams and `go list` output to the parsers.
- **Real projects, by hand, with `--short --bench` on Go 1.27.4:** quiet on hashicorp/hcl (71 testdata files), alecthomas/chroma (1,482), yuin/goldmark, pelletier/go-toml, BurntSushi/toml, google/go-cmp and mvdan/sh. On mvdan/sh, `--bench` was needed: without it, the files only a benchmark reads were reported. bufbuild/protocompile's tests failed in this container, and fixturegap refused with exit 2. Findings worth reading: charmbracelet/glamour's `testdata/empty.style` is read by no Go test or script I could find. go-jsonnet's `testdata/cpp-tests-override/` (25 files) is read by `tests.sh`, goccy/go-yaml's `testdata/go_test.mod` by its Makefile, and mvdan/gofumpt's `testdata/gofumpt-external` by a subprocess in a testscript: all reads fixturegap can't see, which `--ignore` is for.

Not tested: macOS and Windows; Go versions between 1.22 and 1.27 other than these two; a fresh Claude Code session using the skill. The `go run ...@v0.1.0` lines work only once the repository is published.

## Contributing

Contributions are welcome, from people and from people working with AI agents. See [CONTRIBUTING.md](CONTRIBUTING.md). Good first issues are [listed here](https://github.com/GillMacedo/fixturegap/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22).

### How pull requests work

1. **Open a PR.** Fork the repo, work on a branch, and keep it to one change. Write a title that says what changes for users, because it becomes the changelog line: `feat:` goes under Added and `fix:` under Fixed.
2. **Automatic check.** Code changes need tests, and `make test` must pass. Changes over 30 lines need a linked open issue (`Closes #<number>`), and a PR can have at most 800 changed lines. If something is missing, a comment tells you what to fix.
3. **Review.** Claude reviews each PR automatically. Code PRs also get a security review and are tested in a sandbox. The review then merges the PR or asks for changes, and a small problem may become a follow-up issue instead. A PR with no new commit 14 days after a change request is closed, and you can reopen it. PRs that change CI, agent settings, npm or Python dependencies, vendored code or build files can't be merged this way, and a comment says so. The same goes for anything the security review doesn't clear.
4. **Release.** A merge that changes what users install becomes a new version within about two hours, with a GitHub Release and, if the project has one, its npm package. Docs and CI changes wait for the next release.

## AI disclosure

This project was largely generated with Claude Code and reviewed by its maintainer.

## About me

I'm Giulliano Macedo, and I build developer tools at GoTech Solutions. Follow along or get in touch:

- GitHub: [GillMacedo](https://github.com/GillMacedo)
- LinkedIn: [giulliano](https://www.linkedin.com/in/giulliano/)
- X: [@giumacedo](https://x.com/giumacedo)

If `fixturegap` saved you some prompts, a star helps others find it.

---

Built by [Giulliano Macedo](https://github.com/GillMacedo), GoTech Solutions · [LinkedIn](https://www.linkedin.com/in/giulliano/) · [X](https://x.com/giumacedo)
