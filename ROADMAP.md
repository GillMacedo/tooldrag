# Roadmap

## Next
- `-r` to check every module in a repository, skipping `vendor`, `testdata` and nested tool modules
- Follow raised versions one step further: when a tool raises module A and the newer A requires a newer B, report B too, by reading A's go.mod at the version the rest of the build needs
- A Markdown output for pull request comments, listing only modules a go.mod change raised

## Later
- Check the build for several GOOS and GOARCH values in one run
- Read a separate tools go.mod (`go tool -modfile`) and confirm it no longer touches the main build
