# 0003: Refuse failed and partial runs

## Context
Two earlier tools in this family passed their own tests and still reported a failed build, or an unreadable report, as all clear. Here a failed test may stop before the test that reads a fixture, and a `TestMain` that exits before `m.Run` prints `ok` with no log.

## Decision
Exit 2 with nothing on stdout, whatever `--fail-on` says, when the tree doesn't load, the build or any test fails, `go test` exits non-zero, a package has no result or no log, a log is malformed, or there is nothing to check.

## Consequences
fixturegap can't be used on a failing test suite; fix the failure first. Each case is a test in `tests/inputs_test.go`.
