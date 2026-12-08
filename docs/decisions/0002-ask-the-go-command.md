# 2. Ask the go command, don't reimplement module loading

Status: accepted, 2026-12-08

Graph pruning, replacements and which packages a pattern matches are all decided by the go command, and they change between Go versions. tooldrag reads `go mod graph`, `go list -m -json all` and `go list -deps` instead of reading go.mod files of dependencies itself. Tools.go files are the one thing it parses, because the go command hides them behind their build tag.
