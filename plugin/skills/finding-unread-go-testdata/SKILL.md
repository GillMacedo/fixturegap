---
name: finding-unread-go-testdata
description: Lists the files under a Go module's testdata directories that no test opens or embeds, by running go test with the testing package's own file log (-test.testlogfile). Finds orphaned golden files left after a test case was deleted or renamed, table or golden tests whose filepath.Glob pattern no longer matches the fixtures (so they pass with zero cases), files a filepath.Walk filter skips, and fixtures only a skipped test would read. Use when someone asks which testdata files are unused or safe to delete, whether table tests still load their cases, after renaming or moving fixtures, or when a green test suite seems to check less than it should.
---

# Finding Go testdata no test reads

fixturegap runs the module's tests once (`go test -json -count=1`) with each test binary's `-test.testlogfile` turned on, and compares the files the tests opened, plus the files test code embeds with `//go:embed`, with the files under `testdata` directories. It needs Go 1.22 or newer. It runs the user's tests, so it needs what they need, and takes as long as they do.

## Run it

Build it once, then run it in the module root:

    go build -o "${TMPDIR:-/tmp}/fixturegap" $(ls "${CLAUDE_PLUGIN_ROOT}"/scripts/*.go | grep -v _test.go)
    "${TMPDIR:-/tmp}/fixturegap" --dir .

Match how CI runs the tests: ask the user, or read the workflow files and Makefile, for `-tags`, `-short` and environment variables, and pass `--tags`, `--short` and the variables. Add `--bench` if benchmarks read fixtures. Package patterns go after the flags (default `./...`); keep `./...` so files one package reads from another package's testdata count. Add `--format json` for machine-readable output, `--fail-on warn` to fail on warnings, and `--ignore 'REGEXP'` (matched against the slash path relative to `--dir`) for files the user says are read by scripts or tools outside Go tests.

## Read the exit code first

- **0:** nothing at or above `--fail-on` (default `error`). With no findings the last line starts with `No problems:`.
- **1:** findings at or above `--fail-on`.
- **2:** nothing was reported. The message on stderr says why: the tree didn't load (`go.mod`, a test file, a missing import), the build or a test failed, a test panicked or timed out, a `TestMain` exited before `m.Run`, or there was nothing to check. Fix that first. Never describe exit 2 as a clean result.

## Check each finding

- **ERROR `never-read`:** no test opened, stat'd or embedded the file, and no Go string names it. Look for the test that should read it: a glob or extension that no longer matches (`*.json` when the files are `.yaml`), a table case that was deleted (its `.golden` file stayed), a renamed test whose golden file name is built from the test name. Also check non-Go readers before suggesting deletion: shell scripts, Makefiles, CI workflows, `go test -modfile` runs on the testdata directory, and testscript `exec` steps, with `grep -rn` on the file and directory names.
- **WARN `stat-only`:** a test stat'd the file but never opened it. Usually a `filepath.Walk` callback that filters by extension or name, such as `.csv` against `march.CSV`.
- **WARN `named-not-read`:** the Go source names the file at the position given, but this run didn't read it. The message lists skipped tests in the package with their `t.Skip` reasons. Other causes: a read in a package-level variable or in `TestMain` before `m.Run` (the log starts in `m.Run`), or a subprocess.

## Report

1. Errors first: which files, the test that was meant to read them if you found it, and whether the fix is in the test or the file should go.
2. Then warnings, with the skip reasons and how to give those tests what they need.
3. Say which command you ran, with which tags, flags and environment.

## Don't

Don't delete fixtures on your own: ask the user, because scripts and tools outside Go tests may read them. Don't say the tests are good because fixturegap found nothing: it checks that each file was opened, not what the test did with it. Don't run it on a module whose tests touch production systems without asking.
