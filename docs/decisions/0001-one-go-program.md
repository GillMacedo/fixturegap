# 0001: One Go program, run as a skill

## Context
The tool needs Go anyway, since it runs `go test`. An agent can call a CLI from a skill.

## Decision
Ship a skill with one standard-library Go program in `plugin/scripts`, buildable without a module download. No MCP server: the agent needs no tool it can't get from running a command.

## Consequences
Users without Claude Code run it with `go run`. The root `go.mod` must stay free of requirements.
