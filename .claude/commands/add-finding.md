Add a finding to fixturegap for: $ARGUMENTS

1. Make the case with the real go command: write a small module in a test in `tests/inputs_test.go`, run fixturegap on it, and look at the test log the `testing` package writes. Link the `testing` or `os` source behind the behavior in the PR.
2. Add it to `plugin/scripts/check.go` with a code in kebab case, a message that says which files weren't read and why, and a fix line.
3. Add the healthy module of the same case, which must stay quiet.
4. Add the code to the table in `README.md` and to the skill's list in `plugin/skills/finding-unread-go-testdata/SKILL.md`.
5. Run `make test`.
