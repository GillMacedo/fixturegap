# Roadmap

## 0.1.0 (this release)
- Run a Go module's tests with the `testing` package's file log and list the `testdata` files no test opened or embedded, with `stat-only` and `named-not-read` warnings.

## Next
- Read `.github/workflows` and the Makefile to suggest the `--tags`, `--short` and environment that match CI.
- Merge several runs (for example with and without `-tags integration`), so a file read in any of them counts.
- Report which test opened each file, by running each top-level test with `-run` when the user asks for it.
- A `--golden` mode that only checks files named `*.golden`, for large repositories with other fixtures read by scripts.
- Detect `testscript` and `txtar` archives and count the files their `exec` steps name.

## Not planned
- Deleting files. fixturegap reports; the user decides.
- Coverage of what a test does with a file it opened.
