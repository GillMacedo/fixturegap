# fixturegap

Claude Code skill and Go CLI that runs a Go module's tests with the `testing` package's file log (`-test.testlogfile`) turned on, and lists the files under `testdata` directories that no test opened or embedded.

## Architecture
`plugin/scripts/fixturegap.go` holds the CLI, `analyze` and the text report. `plugin/scripts/golist.go` runs `go list -test -json` and refuses packages that don't load (`listPackages`, `decodePackages`). `plugin/scripts/gotest.go` runs `go test -json -count=1 -exec <itself>`, holds the `-exec` wrapper that adds the log flag (`execWrapper`), and reads the event stream strictly (`readEvents`, `checkRun`). `plugin/scripts/testlog.go` parses the logs (`parseTestLog`). `plugin/scripts/tree.go` finds the fixtures (`findFixtures`) and the string literals that name them (`readLiterals`, `namedAt`). `plugin/scripts/check.go` makes the findings (`check`, `groupNever`). `plugin/skills/finding-unread-go-testdata/SKILL.md` tells Claude how to use it. See `docs/architecture.md`.

## Commands
- `make test`: gofmt, vet and tests, including `tests/`, which run the real go command on `examples/shop` and on modules the tests write
- `make lint`: plugin manifest validation (needs Claude Code)
- `make demo`: run on the example

## Conventions
- Standard library only.
- Anything it can't fully trust exits 2 with nothing on stdout, whatever `--fail-on` says: a tree that doesn't load, a failed build or test, a missing or malformed test log, nothing to check. Add a case to `badTrees` in `tests/inputs_test.go` for each new kind of input, and to the parser tests in `plugin/scripts/fixturegap_test.go`.
- What counts as a read must follow the `testing` package and `os` (`testing/internal/testdeps`, `internal/testlog` callers in `os`). Check new rules against a real test binary's log.
- Tests must not assume the machine they run on: use `go env` or `runtime` for anything platform-specific.

## Do and don't
- Do run `make test` on Go 1.22 and on the current Go release before calling a change done. `GOTOOLCHAIN=go1.22.12 make test` works.
- Don't add `go.mod` requirements to the root module: the installed plugin has no module.
- Don't print "No problems" for a run that checked nothing.
- Don't change `examples/shop` without updating the README output; `tests/readme_test.go` compares them.

## Definition of done
`make test` and `make lint` pass, README output matches a real run, and `ROADMAP.md` and docs are updated when relevant.
