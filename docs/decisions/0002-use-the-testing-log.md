# 0002: Use the testing package's file log

## Context
Which files a test reads is decided at run time: paths are built with `filepath.Join`, `fmt.Sprintf` and globs. Static analysis of test source can't tell an orphaned golden file from a used one. Tracing system calls needs `strace` or similar, which isn't portable.

## Decision
Run the tests with `-test.testlogfile`, the log every Go test binary can write for `cmd/go`'s test cache. Pass it through `go test -exec` pointing at fixturegap itself, so `go test` still builds, runs and reports packages as usual. Use string literals in the source only to soften a finding to a warning.

## Consequences
fixturegap runs the tests, and costs as much as one `go test` run. Reads before `m.Run` and by subprocesses are missed; the README lists them as limits, and `--ignore` covers them. The flag is documented as "for use only by cmd/go", so a future Go release could change the format; the parser refuses anything it doesn't know instead of guessing.
