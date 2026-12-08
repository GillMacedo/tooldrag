# tooldrag: find Go dependencies that tool directives and tools.go raise in your build

[![CI](https://github.com/GillMacedo/tooldrag/actions/workflows/ci.yml/badge.svg)](https://github.com/GillMacedo/tooldrag/actions/workflows/ci.yml) [![MIT license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

**A Claude Code skill and Go CLI for Go teams that track developer tools in go.mod with `go get -tool` (Go 1.24 `tool` directives) or a tools.go file. It reports which modules your binaries and tests build at a newer version only because a tool such as golangci-lint requires it, and which modules are in go.mod only for the tools.**

Tools in go.mod share your module graph. Go picks one version of each module for the whole graph, so when golangci-lint needs `github.com/spf13/cobra v1.10.2`, your program builds v1.10.2 too. `go get -tool` prints `upgraded` lines once. After that, `go build`, `go mod tidy` and `go list` say nothing, and later tool upgrades raise your dependencies the same way. Lowering the require line doesn't help: `go get` downgrades the tool instead, or the tool's requirement wins again.

`tooldrag` runs `go mod edit -json`, `go list -m -json all`, `go mod graph` and `go list -deps` read-only, walks the module graph once from your packages and once from the tools, and reports each module the tools set, with the version the rest of your build needs and the chain from the tool. If a go command fails, or a saved snapshot is cut off or edited, it says so and exits 3 instead of reporting that all is well.

## What you can ask Claude

- "We added golangci-lint with `go get -tool`. Did that change what our service binary builds?"
- "Why is this dependency newer than anything we use requires?"
- "Should we move our tools into a separate tools/go.mod?"
- "Review this go.mod change that upgrades a tool. Which production dependencies moved?"

## Install

As a Claude Code plugin:

    claude plugin marketplace add GillMacedo/tooldrag
    claude plugin install tooldrag@tooldrag-marketplace

Or as a CLI with Go 1.22 or newer. It has no dependencies:

    go run github.com/GillMacedo/tooldrag/plugin/scripts@v0.1.0 path/to/module

From a clone, use `go run ./plugin/scripts`, or `sh plugin/scripts/run.sh` from any folder.

## Example

`examples/orders` is a made-up service. It uses `example.com/payclient`, which requires `example.com/retry v1.0.0`. Its go.mod was at `retry v1.0.0` until `go get -tool example.com/lintkit/cmd/lintkit@v0.9.0` printed `go: upgraded example.com/retry v1.0.0 => v1.4.0`, because the made-up lintkit tool requires v1.4.0. `examples/snapshots/orders` holds the go command's output for it, saved with `-save`, so this runs offline from a clone:

    $ go run ./plugin/scripts -load examples/snapshots/orders
    example.com/orders (examples/snapshots/orders): 1 tool package. Your packages
    build 4 modules, 3 in binaries. Tools raise 1 in binaries and 1 in tests only. 2
    modules are in the graph only for the tools.

    RAISED  example.com/retry v1.4.0  (in binaries, go.mod:9)
      Your binaries build v1.4.0 because a tool requires it. The rest of your module
      graph requires at most v1.0.0 (example.com/payclient@v1.0.0). go.mod says
      v1.4.0 too, so lowering that line changes nothing while the tool stays.
        tool example.com/lintkit/cmd/lintkit (go.mod:17)
        example.com/lintkit@v0.9.0 requires example.com/retry v1.4.0

    RAISED-IN-TESTS  example.com/assert v1.2.0  (in tests only, go.mod:6)
      Your tests build v1.2.0 because a tool requires it. The rest of your module
      graph requires at most v1.0.0 (example.com/payclient@v1.0.0). go.mod says
      v1.2.0 too, so lowering that line changes nothing while the tool stays.
        tool example.com/lintkit/cmd/lintkit (go.mod:17)
        example.com/lintkit@v0.9.0 requires example.com/assert v1.2.0

    TOOL-ONLY: 2 modules are in the module graph only because of the tools. Your
    packages don't build them, but go mod download fetches them and update bots
    watch them.
      example.com/astutil v0.3.0
      example.com/lintkit v0.9.0

The binary really changed: built from `examples/orders` it prints `orders: retry v1.4.0 made 5 calls`, and `examples/orders-split`, the same code with the tool in a separate `tools/go.mod`, prints `retry v1.0.0 made 3 calls`. The integration tests build and run both, and check `go version -m`.

### Real projects

The other snapshots come from open-source projects (see `examples/README.md`). gilt tracks golangci-lint with a `tool` directive:

    $ go run ./plugin/scripts -load examples/snapshots/gilt
    github.com/retr0h/gilt/v2 (examples/snapshots/gilt): 8 tool packages. Your
    packages build 27 modules, 26 in binaries. Tools raise 2 in binaries and 1 in
    tests only, and hold 1 at the version go.mod names. 338 modules are in the graph
    only for the tools.

    RAISED  github.com/go-viper/mapstructure/v2 v2.5.0  (in binaries, go.mod:120)
      Your binaries build v2.5.0 because a tool requires it. The rest of your module
      graph requires at most v2.4.0 (github.com/spf13/viper@v1.21.0). go.mod says
      v2.5.0 too, so lowering that line changes nothing while the tool stays.
        tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint (go.mod:7)
        github.com/golangci/golangci-lint/v2@v2.15.0 requires github.com/go-viper/mapstructure/v2 v2.5.0

    RAISED  github.com/pelletier/go-toml/v2 v2.4.3  (in binaries, go.mod:193)
      Your binaries build v2.4.3 because a tool requires it. The rest of your module
      graph requires at most v2.2.4 (github.com/spf13/viper@v1.21.0). go.mod says
      v2.4.3 too, so lowering that line changes nothing while the tool stays.
        tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint (go.mod:7)
        github.com/golangci/golangci-lint/v2@v2.15.0 requires github.com/pelletier/go-toml/v2 v2.4.3

    RAISED-IN-TESTS  github.com/stretchr/testify v1.12.1  (in tests only, go.mod:25)
      Your tests build v1.12.1 because a tool requires it. The rest of your module
      graph requires at most v1.11.1 (github.com/spf13/viper@v1.21.0). go.mod says
      v1.12.1 too, so lowering that line changes nothing while the tool stays.
        tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint (go.mod:7)
        github.com/golangci/golangci-lint/v2@v2.15.0 requires github.com/stretchr/testify v1.12.1

    HELD: only go.mod's own require line and a tool require these, at the version
    your build uses. The tool keeps them from going lower. Whether someone chose the
    version or a tool change raised it shows in go.mod's history.
      github.com/spf13/cobra v1.10.2 (binaries, go.mod:23): github.com/golangci/golangci-lint/v2@v2.15.0 requires it

    TOOL-ONLY: 338 modules are in the module graph only because of the tools. Your
    packages don't build them, but go mod download fetches them and update bots
    watch them.
      4d63.com/gocheckcompilerdirectives v1.4.0
      4d63.com/gochecknoglobals v0.2.2
      charm.land/lipgloss/v2 v2.0.6
      cloud.google.com/go v0.123.0
      cloud.google.com/go/auth v0.23.2
      cloud.google.com/go/compute/metadata v0.9.0
      codeberg.org/chavacava/garif v0.2.1
      codeberg.org/polyfloyd/go-errorlint v1.9.0
      ... and 330 more (-json lists all)

I checked these with the go command in a copy of gilt. With the tools in place, `go get github.com/go-viper/mapstructure/v2@v2.4.0` also downgraded golangci-lint from v2.15.0 to v2.8.0, and `go get github.com/stretchr/testify@v1.11.1` downgraded golangci-lint and eight other modules. After removing the tool directives and running `go mod tidy`, mapstructure v2.4.0, go-toml v2.2.4, cobra v1.8.0 and testify v1.11.1 were accepted with nothing else changing, and `go build ./...` passed. Whether gilt wants the newer versions is for its maintainers to judge. tooldrag shows that a tool, not gilt's code, decided them.

hydra has tools in go.mod and in tools.go files. Its two findings are `HELD`: only go.mod's own line and a tool require them, so one snapshot can't tell whether someone chose the version:

    $ go run ./plugin/scripts -load examples/snapshots/hydra
    github.com/ory/hydra/v2 (examples/snapshots/hydra): 8 tool packages. Your
    packages build 185 modules, 180 in binaries. Tools raise 0 in binaries and 0 in
    tests only, and hold 2 at the version go.mod names. 46 modules are in the graph
    only for the tools.

    HELD: only go.mod's own require line and a tool require these, at the version
    your build uses. The tool keeps them from going lower. Whether someone chose the
    version or a tool change raised it shows in go.mod's history.
      github.com/magiconair/properties v1.8.9 (tests only, go.mod:28): github.com/mikefarah/yq/v4@v4.45.1 requires it
      github.com/toqueteos/webbrowser v1.2.0 (binaries, go.mod:55): github.com/go-swagger/go-swagger@v0.31.0 requires it

    TOOL-ONLY: 46 modules are in the module graph only because of the tools. Your
    packages don't build them, but go mod download fetches them and update bots
    watch them.
      cloud.google.com/go/firestore v1.14.0
      cloud.google.com/go/longrunning v0.5.4
      github.com/a8m/envsubst v1.4.2
      github.com/alecthomas/assert/v2 v2.3.0
      github.com/alecthomas/participle/v2 v2.1.1
      github.com/alecthomas/repr v0.4.0
      github.com/armon/go-metrics v0.4.1
      github.com/coreos/go-oidc/v3 v3.10.0
      ... and 38 more (-json lists all)

    NOTE: your Go files import 3 modules only under other build tags or platforms,
    so go list didn't load them here. They count as part of your build, but versions
    they need aren't checked: github.com/ThalesGroup/crypto11,
    github.com/cenkalti/backoff/v3, github.com/miekg/pkcs11

    NOTE: not checked because go.mod replaces them, so the replacement decides what
    builds: github.com/ory/hydra-client-go/v2, github.com/ory/x

In a copy of hydra, `go get github.com/toqueteos/webbrowser@v1.1.0` downgraded go-swagger from v0.31.0 to v0.19.0. With the tool directives removed, it changed only webbrowser.

A module whose tools raise nothing stays quiet, and `-fail` exits 0. temporal's tools come from `go.temporal.io/api`, which its code already uses, so they add no requirements of their own. `go run` turns every failing exit code into 1, so these use `run.sh` to show the real one:

    $ sh plugin/scripts/run.sh -fail -load examples/snapshots/temporal; echo "exit $?"
    go.temporal.io/server (examples/snapshots/temporal): 3 tool packages. Your
    packages build 190 modules, 187 in binaries. Tools raise none of them.

    NOTE: these tools are packages of this module, so they add no requirements: go.temporal.io/server/cmd/tools/protoc-gen-go-chasm

    NOTE: not checked because go.mod replaces them, so the replacement decides what
    builds: go.temporal.io/testx
    exit 0

A snapshot whose `go mod graph` output lost its last line can still look consistent. `-save` records each file's SHA-256, so `-load` catches it and gives no result:

    $ sh plugin/scripts/run.sh -load examples/snapshots/orders-cut; echo "exit $?"
    examples/snapshots/orders-cut: CAN'T CHECK. The input can't be trusted, so there is no result:
      - graph.txt in the snapshot examples/snapshots/orders-cut changed after it was saved (its SHA-256 doesn't match snapshot.json), so it may be cut off or edited
    exit 3

## Usage

    tooldrag [-fail] [-json] [-save DIR] [MODULE_DIR ...]
    tooldrag [-fail] [-json] -load SNAPSHOT_DIR

- With no directory it checks the module in the current directory.
- Tool packages are the `tool` directives in go.mod, and blank imports in Go files behind a build tag whose name contains "tool" (such as `//go:build tools`), outside `vendor`, `testdata`, hidden folders and nested modules.
- It runs the go commands with `GOWORK=off` and `GOFLAGS=-mod=readonly`, so it reads the module on its own and never changes go.mod or go.sum. `go list -deps` needs the source of every dependency. It downloads them through your `GOPROXY` the first time, or uses the module cache.
- It reads the build for the current `GOOS` and `GOARCH`. Set them to check another platform, for example `GOOS=windows tooldrag`.
- `-save DIR` writes the go command outputs, the tool packages it found, the imports of your Go files, a copy of go.mod and a `snapshot.json` with their SHA-256 sums. It saves nothing when the module can't be checked. `-load DIR` checks a saved snapshot without running go.
- `-fail` exits 1 when a tool raises a module in your binaries. Raised test-only modules and notes never fail the run.
- `-json` prints every finding with its kind, versions, chain and go.mod line, and lists all tool-only modules.
- Exit code 2 means bad usage or a directory that doesn't exist. **Exit code 3 means the module or snapshot can't be trusted**, with or without `-fail`: a go command failed (go.mod doesn't parse, a go.sum entry is missing, a download failed, a tools.go file doesn't parse), `./...` matched no packages, an output is empty, binary or cut off, the outputs don't agree with each other, or a snapshot file doesn't match its SHA-256. It prints why and no result.

## What it reports

| Kind | Meaning | Counts for `-fail` |
|---|---|---|
| RAISED | Your binaries build version V of a module because a tool requires V. Another module in your build requires a lower version, and nothing else in the build requires V | yes |
| RAISED-IN-TESTS | The same, for a module only your tests build | no |
| HELD | Only go.mod's own require line and a tool require the module, at the version the build uses. The tool keeps it from going lower. Check go.mod's history to see whether a tool change set it | no |
| TOOL-ONLY | Modules in the module graph only because of the tools. Your packages don't build them, but `go mod download` fetches them and Dependabot or Renovate watch them | no |
| notes | Tools that are packages of your own module, modules your files import only under other build tags or platforms, and modules a `replace` decides | no |

"Requires" comes from `go mod graph` edges. "Your build" is what `go list -deps ./...` loads, with and without `-test`, for the current platform.

## Limits

- **Direct requirements only.** If a tool raises module A and the newer A requires a newer B, only A is reported. The build-side walk follows go.mod's require lines as they are, and they may already be raised. This can miss findings and undercount tool-only modules, but what it reports holds: on gilt and hydra every tool-only module it listed was gone from `go list -m all` after removing the tools and running `go mod tidy`.
- **One snapshot can't see intent.** A RAISED or HELD version may have been chosen on purpose. tooldrag says what the graph requires, not why.
- **Other platforms and build tags.** Modules imported only by files for another `GOOS` or tag are counted as part of your build and listed in a note, but what they require isn't checked. Run again with `GOOS` or `GOARCH` set.
- **Replaced modules aren't checked.** A `replace` decides what builds, whatever the tools require.
- **Snapshots without `snapshot.json` aren't accepted.** A file cut exactly at a line or object boundary can still agree with the rest, so the manifest is what catches it.
- go.mod and the go command's output name your private modules. `tooldrag` reads them locally and sends nothing anywhere itself, but the go command contacts your `GOPROXY` for modules it doesn't have, and Claude sends what it reads to its model.

## FAQ

**Does `go get -tool` change my dependency versions?** Yes, if the tool requires a newer version of a module your code also uses. Go selects one version per module for the whole graph, and the `go get -tool` output shows it as `upgraded`. `tooldrag` shows which modules are still set by tools today.

**How do I keep tool dependencies out of my main go.mod?** Put the tools in a separate module, for example `tools/go.mod`, add them with `go get -tool -modfile=tools/go.mod TOOL`, and run them with `go tool -modfile=tools/go.mod NAME`. `examples/orders-split` does this.

**Does a tools.go file with `//go:build tools` affect my build?** Go skips the file when it builds, and its imports still sit in go.mod and the module graph, so the versions the tools require apply to your build too. `tooldrag` reads tools.go files as well as tool directives.

**Why does Dependabot open pull requests for modules my code doesn't use?** They may be in go.mod only for your tools. The TOOL-ONLY list shows them.

**Why can't I downgrade a dependency with `go get module@version`?** If a tool requires the newer version, `go get` downgrades the tool to an old release that accepts the lower version, or fails. `tooldrag` names the tool and its chain.

**Is it an MCP server?** No. It's a skill with Go source and a CLI, so Go is all it needs.

## Tested on

- **The go command itself:** the integration tests in `tests/` serve the made-up modules in `examples/modules` through a file-based `GOPROXY`, run `tooldrag` on the four example services, then build and run them to check that the version it reports is the one that runs. They pass offline with Go 1.27.4 and Go 1.22.12 on Linux arm64. On Go 1.22 the `tool` directive tests are skipped, since tool directives need Go 1.24.
- **Real projects, 2026-12-08:** gilt, hydra and temporal (snapshots in `examples/snapshots`), plus argo-cd and kratos, all at their default branches. The gilt and hydra findings were checked with `go get` in copies, as described above. The gilt and hydra tool-only lists were checked against `go list -m all` before and after removing the tools. Running on temporal and argo-cd found three bugs, now fixed: a dependency that requires the main module back (covered by the temporal snapshot test), `-tags tools` switching on tools.go files inside dependencies, and test-only packages under `testdata` that `./...` doesn't match (covered by a unit test). argo-cd and kratos were run again after the fixes and stay quiet. A first version also reported a module that go.mod and a tool both required at its only version; that case is now `HELD`.
- **Bad input exits 3:** each snapshot file empty, blank, random bytes, cut in half, cut at a line end, cut between JSON objects, replaced by a go command error or by build failure output, replaced by `null` or `{}`, deleted, and swapped with another project's, each with the other files real, with and without `-fail`, and with the manifest left alone or rewritten to match. Two cuts are caught only by the manifest: the last line of gilt's graph, and the last object of a `-test` package list, which is the generated test main. In directory mode: an empty, blank, garbage, half or build-log go.mod, no go.mod, no go.sum, a half go.sum, a require of a module that doesn't exist, a tools.go that doesn't parse or imports a missing package, a main.go that doesn't parse, and a module with no packages. These are unit tests in `plugin/scripts` and integration tests in `tests/`.

Not tested: Windows and macOS, private modules behind `GOPRIVATE` and authenticated proxies, vendor mode with no module cache and no network (this exits 3), Go versions between 1.22 and 1.27 other than those two, a fresh Claude session using the skill, and `go run ...@v0.1.0`, which needs the published tag.

## Contributing

Contributions are welcome, from people and from people working with AI agents. See [CONTRIBUTING.md](CONTRIBUTING.md). Good first issues are [listed here](https://github.com/GillMacedo/tooldrag/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22).

### How pull requests work

1. **Open a PR.** Fork the repo, work on a branch, and keep it to one change. Write a title that says what changes for users, because it becomes the changelog line: `feat:` goes under Added and `fix:` under Fixed.
2. **Automatic check.** Code changes need tests, and `make test` must pass. Changes over 30 lines need a linked open issue (`Closes #<number>`), and a PR can have at most 800 changed lines. If something is missing, a comment tells you what to fix.
3. **Review.** Claude reviews each PR automatically. Code PRs also get a security review and are tested in a sandbox. The review then merges the PR or asks for changes, and a small problem may become a follow-up issue instead. A PR with no new commit 14 days after a change request is closed, and you can reopen it. PRs that change CI, agent settings, npm or Python dependencies, vendored code or build files can't be merged this way, and a comment says so. The same goes for anything the security review doesn't clear.
4. **Release.** A merge that changes what users install becomes a new version within about two hours, with a GitHub Release and, if the project has one, its npm package. Docs and CI changes wait for the next release.

## AI disclosure

This project was largely generated with Claude Code and reviewed by its maintainer.

## About me

I'm Giulliano Macedo, and I build developer tools at GoTech Solutions. Follow along or get in touch:

- GitHub: [GillMacedo](https://github.com/GillMacedo)
- LinkedIn: [giulliano](https://www.linkedin.com/in/giulliano/)
- X: [@giumacedo](https://x.com/giumacedo)

If `tooldrag` saved you some prompts, a star helps others find it.

---

Built by [Giulliano Macedo](https://github.com/GillMacedo), GoTech Solutions · [LinkedIn](https://www.linkedin.com/in/giulliano/) · [X](https://x.com/giumacedo)
