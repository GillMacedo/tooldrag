# Security

Report vulnerabilities through [GitHub's private vulnerability reporting](https://github.com/GillMacedo/tooldrag/security/advisories/new), not in a public issue.

`tooldrag` runs only `go mod edit -json`, `go list -m -json all`, `go mod graph` and `go list -deps`, read-only, and never runs code from the modules it checks. It parses Go files only to find tools.go imports. Please report privately if a crafted go.mod, Go file or snapshot could make it do anything else. A wrong or missed finding is a normal bug, unless it makes a module look clean when a tool raises a dependency in its binaries. If it does, report it privately too.
