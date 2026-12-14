# Changelog

All notable changes are documented here, in [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) format. This project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-14

### Added
- `fixturegap` CLI and the `finding-unread-go-testdata` skill: runs a Go module's tests with `-test.testlogfile` and lists the files under `testdata` that no test opened or embedded.
- Findings: `never-read` (grouped by directory when a whole directory is unread), `stat-only` and `named-not-read`, with the skipped tests of the owning package.
- `--dir`, package patterns, `--tags`, `--short`, `--bench`, `--timeout`, `--ignore`, `--format json` and `--fail-on error|warn|never`.
- Refuses with exit 2 on a tree that doesn't load, a failed build or test, a `TestMain` that exits before `m.Run`, a missing or malformed test log, and nothing to check.
