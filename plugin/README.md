# fixturegap plugin

This plugin adds the `finding-unread-go-testdata` skill to Claude Code. It runs a Go module's tests once with the `testing` package's file log turned on, and lists the files under `testdata` directories that no test opened or embedded: orphaned golden files, table cases a glob pattern no longer matches, and files a `filepath.Walk` filter skips. It needs Go 1.22 or newer, and it runs your tests, so it needs whatever they need. See the repository README for the full documentation, the findings and their exit codes.
