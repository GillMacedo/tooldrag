# 4. Held modules are a note, raised modules fail

Status: accepted, 2026-12-08

When a dependency in the build requires a lower version and only a tool requires the selected one, the evidence that a tool set the version is in the graph, so `-fail` counts it. When nothing but go.mod's own require line and a tool require a module, one snapshot can't tell whether a person chose that version or `go get -tool` raised the line. The first version of tooldrag reported these as raised and flagged a module that go.mod and a tool both required at its only version. They are now `HELD`, a note that points to go.mod's history, and never fail the run.
