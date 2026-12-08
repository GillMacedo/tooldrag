# Architecture

    module dir --> go.mod tool directives, and tools.go files found by parsing Go files
               --> go mod edit -json             (require and tool lines as the go command reads them)
               --> go list -m -json all          (selected version of each module, and replacements)
               --> go mod graph                  (who requires which version)
               --> go list -deps ./...           (modules your binaries build)
               --> go list -deps -test ./...     (modules your tests build)
               --> go list -deps TOOL_PACKAGES   (modules the tools build)
               (or -load: the same files plus snapshot.json with their SHA-256)
          --> parseSnapshot --> problems, or a snapshot the outputs agree on
          --> analyze --> raised, held and tool-only modules

- **Why the go command.** Minimal version selection, graph pruning and replacements are applied by the go command. Reading its output means the tool reports what the build does, not a reimplementation of it. The tool only walks the graph and compares versions, with `semver.go`.
- **Read-only.** `GOFLAGS=-mod=readonly` makes the go command fail rather than edit go.mod or go.sum. `GOWORK=off` reads the module on its own. Both replace whatever the user set.
- **Two walks.** Tool-only modules are the modules the tools build and your packages don't. The build's walk starts from every require edge of the main module except those, and the tools' walk starts from the tools' own modules, then from the other tool-only edges. Both walks follow `go mod graph` edges from each module version.
- **Raised and held.** For each module your packages build, the tools' floor is the highest version any node in the tools' walk requires, and the build's floor is the same for the build's walk, without the main module's own line. If the tools' floor is the selected version and the build's floor is lower, the module is raised. If only the main module's line requires it, it is held, since the line may be a choice or a tool's doing, and only history can tell.
- **Lower bounds.** The build's walk follows the main module's require lines as they are, and they may already be raised. So a module that a raised module requires is not reported, and tool-only modules reachable from a raised version are not listed. The tool can miss findings this way, but every one it reports holds.
- **Trust.** Each output must be non-empty text and parse. Then they must agree: one main module, the same in all; the copy of go.mod has the same module, go line, require and tool lines; every selected module is the target of a graph edge; every edge target is selected at a version at least as high; every require line is selected at a version at least as high; the graph has the main module's go edge and its toolchain line; every package's module is selected at the version the package list says; the main module's own packages are the same with and without `-test`; every tool package is in the tools' package list. A graph or package list cut exactly at a line or object boundary can still agree with the rest, so `-load` only accepts snapshots whose files match the SHA-256 sums `-save` wrote.
- **Exit codes.** 0 done, 1 with `-fail` when a module in the binaries is raised, 2 usage, 3 any input that can't be trusted.

Key choices are in `decisions/`.
