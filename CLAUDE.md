# tooldrag

Claude Code skill and Go CLI that reports the modules a Go module's binaries and tests build at a version only a tool dependency requires: a `tool` directive in go.mod or a blank import in a tools.go file.

## Architecture
`plugin/scripts/` holds the tool, standard library only, built by `run.sh` or `go run ./plugin/scripts`. `gocmd.go` finds the tool packages (go.mod tool directives and tools.go files), runs `go mod edit -json`, `go list -m -json all`, `go mod graph` and `go list -deps` read-only, and saves or loads snapshots with a SHA-256 manifest. `snapshot.go` parses the outputs and cross-checks them, recording every reason the input can't be trusted. `analyze.go` walks the module graph twice, once from the build's requirements and once from the tools', and compares the versions each side requires. `semver.go` compares versions as the go command does. `main.go` has flags, exit codes and text output. `plugin/skills/checking-go-tool-dependencies/SKILL.md` tells Claude how to use it. See `docs/architecture.md`.

## Commands
- `make test`: gofmt, vet, unit tests and integration tests in `tests/` (offline, through a file-based GOPROXY built from `examples/modules`)
- `make lint`: plugin and marketplace validation
- `make demo`: run on the saved snapshots

## Conventions
- Standard library only. The tool itself never uses the network. The go commands it runs may, through the user's GOPROXY.
- Never edit go.mod or go.sum: go commands run with `GOFLAGS=-mod=readonly` and `GOWORK=off`.
- Unknown is never clean: a failed go command, a module with no packages, an empty, binary or cut-off output, outputs that disagree, or a snapshot that doesn't match its manifest exits 3 with no result. Every new input needs tests for these cases.
- Snapshots in `examples/snapshots/` are real go command output made with `-save`. Don't edit them by hand; their SHA-256 sums are checked. Say in `examples/README.md` where each came from.
- Never reuse a version number in `examples/modules` with different content: the go build cache keeps package data per module version and will serve the old files.
- Exit codes are part of the interface: 0, 1 with `-fail`, 2 usage, 3 untrusted.

## Do and don't
- Do say what the build selects and who requires it, from the go command's own output.
- Don't call a raised version wrong. Newer is often fine; say that a tool decided it and let the user judge.

## Definition of done
`make test` and `make lint` pass, and `ROADMAP.md`, `CHANGELOG.md` and docs are updated when relevant.
