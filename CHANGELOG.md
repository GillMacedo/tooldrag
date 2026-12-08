# Changelog

All notable changes are documented here, in [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) format. This project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-08
### Added
- Reports modules that a Go module's binaries or tests build at a version only a tool requires, from `go mod edit -json`, `go list -m -json all`, `go mod graph` and `go list -deps`, run read-only with `GOWORK=off` and `-mod=readonly`
- Reads `tool` directives in go.mod and tools.go files: blank imports behind a build tag whose name contains "tool"
- `RAISED` and `RAISED-IN-TESTS` when another module in the build requires a lower version, with the chain from the tool's module and the go.mod line
- `HELD` when only go.mod's own line and a tool require the module, and `TOOL-ONLY` for modules in the graph only for the tools
- `-save` and `-load` snapshots with a SHA-256 manifest, so a cut or edited snapshot is refused
- Exit code 3 for input that can't be trusted: a failed go command, a module with no packages, empty, binary or cut-off output, or outputs that disagree
- `-fail` and `-json` options
- Claude Code plugin with the `checking-go-tool-dependencies` skill
