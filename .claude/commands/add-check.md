Add this case to what tooldrag reports: $ARGUMENTS

1. Reproduce it with the real go command first: add made-up modules under `examples/modules/PATH@VERSION/` and a module that uses them, and confirm with `go mod graph` and `go list -m -json all` what the build really selects.
2. Change `plugin/scripts/analyze.go`, with a message that says what the build does, from the go command's output. Decide whether it counts for `-fail` or is a note.
3. Add an integration test in `tests/` that runs the go command on the example, a unit test in `plugin/scripts`, and tests that empty, garbage and cut-off versions of any new input exit 3.
4. Add the kind to the README table and to `CHANGELOG.md`, then run `make test`.
