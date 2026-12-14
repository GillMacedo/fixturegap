# Architecture

fixturegap is one Go program in `plugin/scripts`, using only the standard library, so the installed plugin builds with `go build` and no module download.

## Flow

1. **Packages (`golist.go`).** `listPackages` runs `go list -e -test -json` on the patterns (default `./...`) in `--dir`. `-test` is needed because `TestEmbedFiles` is only filled in then. Test variants and test mains are dropped after their errors are checked. Any package error or dependency error, a package outside the main modules, output that isn't JSON, or no packages at all is a refusal.
2. **Fixtures (`tree.go`).** `findFixtures` lists every regular file under `<package dir>/testdata`, and under `testdata` in each parent directory up to the module root, inside `--dir`. `.gitkeep`, `.keep`, `.gitignore`, `.gitattributes`, `README*` and `--ignore` matches are left out and counted. `readLiterals` scans every Go file of the packages with `go/scanner` and keeps each string literal split into path parts.
3. **Run (`gotest.go`).** `goTest` runs `go test -json -count=1 -exec '<self> --exec-test-binary'` with `FIXTUREGAP_LOGDIR` set. `-count=1` keeps cached results from skipping the run. For each test binary, `execWrapper` creates a log file, records the working directory next to it, and runs the binary with `-test.testlogfile=<log>` first in its arguments. `readEvents` reads the JSON stream strictly; `checkRun` refuses any build failure (a `build-fail` event, or `[build failed]` output before Go 1.24), failed test or package, non-zero exit, or package with test files and no result.
4. **Logs (`testlog.go`).** `parseTestLog` needs the `# test log` header and a final newline, and knows `getenv`, `chdir`, `open` and `stat`. Relative paths are joined with the working directory, following `chdir`, as `cmd/go` does in `computeTestInputsID`. An empty log means the binary ended before `m.Run`; `checkLogs` refuses any package with test files and no log, quoting what it printed.
5. **Findings (`check.go`).** Paths are compared after resolving symlinks. A fixture opened by any test, or embedded by any package, is read. Otherwise: `stat-only` if a test stat'd it, `named-not-read` if a literal names it (a path part equal to its name, or a glob with fixed text in a string that contains a separator), else `never-read`. `groupNever` reports a directory once when every fixture under it is `never-read`.
6. **Report (`fixturegap.go`).** Text or JSON, errors first. Exit 0, 1 or 2 by `--fail-on`, and 2 for every refusal.

## What the log sees

The `testing` package starts the log in `m.Run` and stops it after the tests. `os` reports `Open`, `OpenFile`, `ReadFile`, `ReadDir` (as an open of the directory), `Stat`, `Lstat`, `Chdir`, `DirFS` and `Root` operations. Reads before `m.Run`, from subprocesses, from cgo, or by raw syscalls are not logged.
