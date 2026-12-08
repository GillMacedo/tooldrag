---
name: checking-go-tool-dependencies
description: Finds the Go dependencies that a module's binaries and tests build at a newer version only because a go.mod tool directive or a tools.go import requires it, and the modules that are in go.mod only for tools. Use when the user asks whether `go get -tool` or a tools.go file changed their dependency versions, why a dependency is newer than anything they use needs, whether to move tools to a separate go.mod, or reviews a go.mod change that adds or upgrades a tool such as golangci-lint.
---

# Checking Go tool dependencies

Tools tracked in go.mod (`tool` directives since Go 1.24, or blank imports in a tools.go file behind a `tools` build tag) share the main module's dependency graph. Go selects one version of each module for the whole graph, so when a tool requires a newer version of a module your program also uses, your binaries build that newer version. `go get -tool` prints `upgraded` lines once and then nothing; `go build` and `go mod tidy` never mention it. The bundled tool shows which modules in the build a tool sets today.

## Run the tool

From the module directory, or with the directory as an argument:

    sh "${CLAUDE_PLUGIN_ROOT}/scripts/run.sh" path/to/module

It runs `go mod edit -json`, `go list -m -json all`, `go mod graph` and `go list -deps` (with and without `-test`, and for the tool packages) with `GOWORK=off` and `-mod=readonly`, so it never edits go.mod or go.sum. The go command may download modules through the user's GOPROXY. Add `-json` for structured output.

Exit codes: 0 done, 1 with `-fail` when a tool raises a module in the binaries, 2 bad usage, 3 the module or snapshot can't be trusted. With exit 3, show the user the go command's error (a go.mod that doesn't parse, a missing go.sum entry, no network for downloads) and stop. Never report a clean result from an exit 3 run.

## Read the result

- `RAISED`: the binaries build version V because a tool requires V. Another module in the build requires a lower version (shown), and nothing else in the build requires V. The chain shows which tool module requires it.
- `RAISED-IN-TESTS`: the same, for a module only tests build.
- `HELD`: only go.mod's own require line and a tool require the module, at the version the build uses. The tool keeps it from going lower. Whether a person chose that version or a tool change raised the line is in go.mod's history.
- `TOOL-ONLY`: modules in the module graph only because of the tools. Your packages don't build them, but `go mod download` fetches them and update bots open pull requests for them.

## Then

1. For each RAISED or HELD module, find when the version changed: `git log -L '/MODULE /,+1:go.mod'` or `git log -S 'MODULE vX.Y.Z' -- go.mod`. Say whether that commit added or upgraded a tool.
2. If the user wants the build to stop following the tools, suggest a separate go.mod for tools, for example `tools/go.mod` with `go get -tool -modfile=tools/go.mod TOOL` and `go tool -modfile=tools/go.mod NAME`. Lowering a require line alone doesn't work while the tool stays, because the tool still requires the higher version.
3. Before suggesting a downgrade, check the module's changelog between the two versions. A raised version may include fixes the program now relies on. To check an edit, make it in a copy and run `go build ./... && go test ./...`.

## Don't

- Don't edit go.mod or go.sum, or run `go get` or `go mod tidy`, unless the user asks.
- Don't call a RAISED or HELD module wrong. Newer is often fine; the point is that a tool, not the program, decided it.
- Don't say tools change nothing because tooldrag reported no RAISED module. It reports direct requirements only: if a tool raises module A and the newer A requires a newer B, only A is reported.
