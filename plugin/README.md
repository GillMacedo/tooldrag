# tooldrag plugin

This plugin adds the `checking-go-tool-dependencies` skill to Claude Code. When you ask whether `go get -tool`, a `tool` directive or a tools.go file changed the versions your Go program builds, or why a dependency is newer than anything you use needs, Claude runs the bundled `scripts/run.sh`, which builds the tool from the Go files next to it. It runs `go mod edit -json`, `go list -m -json all`, `go mod graph` and `go list -deps` read-only, and reports the modules in your binaries and tests whose version a tool sets, and the modules in the graph only for the tools. It needs Go 1.22 or newer. See the repository README for examples and limits.

Install it with:

    claude plugin marketplace add GillMacedo/tooldrag
    claude plugin install tooldrag@tooldrag-marketplace
