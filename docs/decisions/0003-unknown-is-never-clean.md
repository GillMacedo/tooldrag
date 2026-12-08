# 3. Input that can't be trusted gets no result

Status: accepted, 2026-12-08

A failed go command, an empty or cut-off output, outputs from different modules, or a module with no packages could make a raised dependency look fine, because a missing edge from a tool looks the same as no tool requirement. In all of these cases the tool exits 3 and prints why, with or without `-fail`, and never prints "Tools raise none of them". A cut at a line end of `go mod graph` can't always be seen in its content, so snapshots carry a SHA-256 manifest, and `-load` refuses files that don't match it or snapshots without one.
