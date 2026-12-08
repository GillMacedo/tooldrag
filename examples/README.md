# Examples

## Made-up modules
`modules/` holds the source of made-up `example.com` modules. The integration tests serve them through a file-based `GOPROXY`, so nothing here needs the network.

- `retry` v1.0.0 makes 3 attempts and v1.4.0 makes 5.
- `assert` v1.0.0 and v1.2.0 are a tiny test helper.
- `payclient` v1.0.0 charges a card through `retry`, and requires `retry v1.0.0` and `assert v1.0.0`.
- `lintkit` v0.9.0 is a developer tool (`lintkit/cmd/lintkit`). It requires `retry v1.4.0`, `assert v1.2.0` and `astutil v0.3.0`.
- `clock` v1.0.0 and `astutil` v0.3.0 are small libraries.

## Services
- `orders/` uses `payclient`, `retry`, `clock`, and `assert` in its test. It started at `retry v1.0.0` and `assert v1.0.0`, then `go get -tool example.com/lintkit/cmd/lintkit@v0.9.0` printed:

      go: upgraded example.com/assert v1.0.0 => v1.2.0
      go: added example.com/astutil v0.3.0
      go: added example.com/lintkit v0.9.0
      go: upgraded example.com/retry v1.0.0 => v1.4.0

  Built, it prints `orders: retry v1.4.0 made 5 calls in 5s, then: payment service unavailable`.
- `orders-split/` is the same service with the tool in a separate `tools/go.mod`, run with `go tool -modfile=tools/go.mod lintkit`. Its own go.mod keeps `retry v1.0.0`, and it prints `made 3 calls in 3s`.
- `billing/` (go 1.22) keeps the tool in `tools/tools.go` behind `//go:build tools`, the pattern used before tool directives. `go mod tidy` raised `retry` to v1.4.0.
- `ledger/` (go 1.22) has the same tools.go but uses only `clock`, which the tool doesn't use, so there is nothing to report.

## Snapshots
Each folder in `snapshots/` was made with `tooldrag -save` and holds the real output of `go mod edit -json`, `go list -m -json all`, `go mod graph`, `go list -deps` for the module's packages with and without `-test`, and `go list -deps` for the tool packages, plus the tool packages tooldrag found (`roots.json`), a copy of go.mod as `go.mod.txt` (so tools don't take it for a module), and `snapshot.json` with their SHA-256 sums. Paths in the JSON files point at the module cache of the machine that made them.

| Snapshot | Source | Commit | License |
|---|---|---|---|
| `orders`, `orders-split`, `billing`, `ledger` | the services above, through the file-based proxy | this repo | MIT |
| `orders-cut` | `orders` with the last line of `graph.txt` removed after saving, to show that `-load` refuses it | this repo | MIT |
| `gilt` | github.com/retr0h/gilt, default branch | ea66af4102af58760e1c470e6788f06bbf0a344a (2026-12-07) | MIT |
| `hydra` | github.com/ory/hydra, default branch | 4174065ffb052799890f7480f5360a877a67ffc1 (2026-07-29) | Apache-2.0 |
| `temporal` | github.com/temporalio/temporal, default branch | fb7a4a1f6902508eeba943283e902e988c0de454 (2026-12-07) | MIT |

The project snapshots were made on 2026-12-08 with Go 1.27.4 on Linux arm64, with modules downloaded from proxy.golang.org. They hold module and package paths and versions, and no source code.
