# Security

Report vulnerabilities through [GitHub's private vulnerability reporting](https://github.com/GillMacedo/fixturegap/security/advisories/new), not in a public issue.

`fixturegap` runs `go list` and `go test` in the directory you give it, so it runs that module's tests and build steps, as `go test` would. Only run it on code you would run `go test` on. It writes test logs to a temporary directory and deletes them, and doesn't connect to the network itself; the go command may download modules if your settings allow it. File paths, package names and `t.Skip` messages are printed in findings, so don't share its output if those hold anything private.

A missed or wrong finding is a normal bug. If `fixturegap` writes outside its temporary directory, opens a network connection of its own, or reports a clean result for a run it couldn't trust, report it privately. `fixturegap` is a diagnostic aid and doesn't enforce anything.
