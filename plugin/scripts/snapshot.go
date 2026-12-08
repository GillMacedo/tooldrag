package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"
)

// The files of a snapshot, each the stdout of one go command except
// roots.json, which tooldrag writes from go.mod and the tools files it found.
const (
	fileEdit  = "edit.json"  // go mod edit -json
	fileList  = "list.json"  // go list -m -json all
	fileGraph = "graph.txt"  // go mod graph
	fileBuild = "build.json" // go list -deps -json=... ./...
	fileTest  = "test.json"  // go list -deps -test -json=... ./...
	fileTools = "tools.json" // go list -deps -tags ... -json=... TOOL_PACKAGES
	fileRoots = "roots.json" // tool packages and where they are declared
	fileGoMod = "go.mod.txt" // copy of go.mod, for line numbers
	// imports.json lists the imports of the module's own Go files under any
	// build tags, which tooldrag reads itself.
	fileImports = "imports.json"
)

// ToolRoot is one tool package: a tool directive in go.mod, or a blank import
// in a file behind a tools build tag.
type ToolRoot struct {
	Package string   `json:"package"`
	Source  string   `json:"source"`
	Tags    []string `json:"tags,omitempty"`
}

type modRef struct {
	Path    string
	Version string
}

type listModule struct {
	Path    string
	Version string
	Main    bool
	Replace *modRef
}

type pkgInfo struct {
	Imports    []string
	ImportPath string
	Standard   bool
	Module     *struct {
		Path    string
		Version string
		Main    bool
	}
}

type edge struct {
	fromPath, fromVer string // fromVer is empty for the main module
	toPath, toVer     string
}

// Snapshot is everything the analysis needs, after the outputs were parsed
// and checked against each other.
type Snapshot struct {
	Main      string
	GoLine    string
	Requires  map[string]string // main module's require lines
	Indirect  map[string]bool
	Tools     []string // tool directives
	Roots     []ToolRoot
	Selected  map[string]listModule
	Edges     []edge
	BinMods   map[string]bool // modules providing non-test packages
	TestMods  map[string]bool // modules providing packages to tests (includes BinMods)
	ToolMods  map[string]bool // modules providing packages to the tools
	ToolPkgs  map[string]string
	GoModText string
	// OtherMods are modules that the module's own files import under some
	// build tags or platform, but that go list didn't load here.
	OtherMods map[string]bool
}

// Problems collects every reason the input can't be trusted.
type Problems []string

func (p *Problems) add(format string, args ...any) {
	*p = append(*p, fmt.Sprintf(format, args...))
}

// checkText rejects output that is empty, binary or not UTF-8.
func checkText(name string, data []byte, probs *Problems) bool {
	if len(bytes.TrimSpace(data)) == 0 {
		probs.add("%s is empty", name)
		return false
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		probs.add("%s is binary or not UTF-8 text", name)
		return false
	}
	return true
}

// decodeStream decodes a sequence of JSON objects as printed by go list
// -json. Anything that isn't a complete sequence of objects is an error.
func decodeStream[T any](name string, data []byte, probs *Problems) ([]T, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var out []T
	for {
		var raw json.RawMessage
		err := dec.Decode(&raw)
		if err == io.EOF {
			break
		}
		if err != nil {
			probs.add("%s is not a complete sequence of JSON objects (%v), so it may be cut off or not go list output", name, err)
			return nil, false
		}
		if len(raw) == 0 || raw[0] != '{' {
			probs.add("%s holds a JSON value that isn't an object, so it isn't go list output", name)
			return nil, false
		}
		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			probs.add("%s has an object of the wrong shape: %v", name, err)
			return nil, false
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		probs.add("%s has no JSON objects", name)
		return nil, false
	}
	return out, true
}

// Inputs holds the raw files of a snapshot. Tools is nil when there are no
// tool roots.
type Inputs struct {
	Edit, List, Graph, Build, Test, Tools, Roots, GoMod, Imports []byte
}

func parseSnapshot(in Inputs) (*Snapshot, Problems) {
	var probs Problems
	s := &Snapshot{
		Requires:  map[string]string{},
		Indirect:  map[string]bool{},
		Selected:  map[string]listModule{},
		BinMods:   map[string]bool{},
		TestMods:  map[string]bool{},
		ToolMods:  map[string]bool{},
		ToolPkgs:  map[string]string{},
		OtherMods: map[string]bool{},
	}
	s.GoModText = string(in.GoMod)

	// go mod edit -json
	editOK := false
	if checkText(fileEdit, in.Edit, &probs) {
		var e struct {
			Module  *modRef
			Go      string
			Require []struct {
				Path     string
				Version  string
				Indirect bool
			}
			Tool []struct{ Path string }
		}
		dec := json.NewDecoder(bytes.NewReader(in.Edit))
		if err := dec.Decode(&e); err != nil {
			probs.add("%s is not go mod edit -json output: %v", fileEdit, err)
		} else if dec.More() {
			probs.add("%s has data after the JSON object", fileEdit)
		} else if e.Module == nil || e.Module.Path == "" {
			probs.add("%s has no module path", fileEdit)
		} else {
			editOK = true
			s.Main = e.Module.Path
			s.GoLine = e.Go
			for _, r := range e.Require {
				if _, ok := parseSemver(r.Version); !ok || r.Path == "" {
					probs.add("%s has a require line with a bad path or version: %q %q", fileEdit, r.Path, r.Version)
					continue
				}
				s.Requires[r.Path] = r.Version
				s.Indirect[r.Path] = r.Indirect
			}
			for _, t := range e.Tool {
				if t.Path == "" {
					probs.add("%s has an empty tool directive", fileEdit)
					continue
				}
				s.Tools = append(s.Tools, t.Path)
			}
		}
	}

	// The copy of go.mod, used for line numbers, must say what go mod edit
	// read.
	if editOK && checkText(fileGoMod, in.GoMod, &probs) {
		ml := goModLines(s.GoModText)
		switch {
		case ml.module != s.Main:
			probs.add("%s is for module %q but go mod edit -json read %s, so it's cut off or from another module", fileGoMod, ml.module, s.Main)
		case ml.unclosed:
			probs.add("%s ends inside a ( block, so it's cut off", fileGoMod)
		case ml.goVersion != s.GoLine:
			probs.add("%s has go line %q but go mod edit -json read %q, so it's cut off or from another module", fileGoMod, ml.goVersion, s.GoLine)
		default:
			for _, p := range sortedKeys(s.Requires) {
				if ml.requireVer[p] != s.Requires[p] {
					probs.add("%s doesn't have the require line %s %s that go mod edit -json read, so it's cut off or from another module", fileGoMod, p, s.Requires[p])
					break
				}
			}
			for _, t := range s.Tools {
				if ml.tool[t] == 0 {
					probs.add("%s doesn't have the tool line %s that go mod edit -json read, so it's cut off or from another module", fileGoMod, t)
					break
				}
			}
			if len(ml.require) != len(s.Requires) || len(ml.tool) != len(s.Tools) {
				probs.add("%s has %d require and %d tool lines but go mod edit -json read %d and %d, so it's from another module", fileGoMod, len(ml.require), len(ml.tool), len(s.Requires), len(s.Tools))
			}
		}
	}

	// go list -m -json all
	listOK := false
	if checkText(fileList, in.List, &probs) {
		if mods, ok := decodeStream[listModule](fileList, in.List, &probs); ok {
			listOK = true
			if !mods[0].Main {
				probs.add("%s doesn't start with the main module, so it isn't go list -m -json all output", fileList)
				listOK = false
			}
			for i, m := range mods {
				if m.Path == "" {
					probs.add("%s has a module with no path", fileList)
					listOK = false
					continue
				}
				if m.Main {
					if i != 0 {
						probs.add("%s has more than one main module", fileList)
						listOK = false
					}
					continue
				}
				if _, ok := parseSemver(m.Version); !ok {
					probs.add("%s has %s with a bad version %q", fileList, m.Path, m.Version)
					listOK = false
				}
				if _, dup := s.Selected[m.Path]; dup {
					probs.add("%s lists %s twice", fileList, m.Path)
					listOK = false
				}
				s.Selected[m.Path] = m
			}
			if editOK && mods[0].Main && mods[0].Path != s.Main {
				probs.add("%s is for module %s but go.mod is for %s, so the outputs come from different modules", fileList, mods[0].Path, s.Main)
				listOK = false
			}
		}
	}

	// go mod graph
	graphOK := false
	if len(bytes.TrimSpace(in.Graph)) == 0 && len(s.Requires) == 0 && len(s.Tools) == 0 && editOK {
		// A module with no requirements and no go line has an empty graph.
		graphOK = true
	} else if checkText(fileGraph, in.Graph, &probs) {
		graphOK = true
		mainGo := ""
		goLines := map[string]bool{}
		lines := strings.Split(strings.TrimRight(string(in.Graph), "\n"), "\n")
		for n, line := range lines {
			f := strings.Fields(line)
			if len(f) != 2 || f[0] != line[:len(f[0])] {
				probs.add("%s line %d isn't a go mod graph edge: %q", fileGraph, n+1, trimForMsg(line))
				graphOK = false
				break
			}
			fp, fv, _ := strings.Cut(f[0], "@")
			tp, tv, hasVer := strings.Cut(f[1], "@")
			if n == 0 && (fv != "" || (editOK && fp != s.Main)) {
				probs.add("%s doesn't start with the main module %s, so it isn't this module's go mod graph", fileGraph, s.Main)
				graphOK = false
				break
			}
			if !hasVer {
				probs.add("%s line %d has a target without a version: %q", fileGraph, n+1, trimForMsg(line))
				graphOK = false
				break
			}
			if fp == s.Main && fv == "" && tp == "go" {
				mainGo = tv
			}
			if fp == "go" && tp == "toolchain" {
				goLines[fv] = true
			}
			if isGoNode(fp) || isGoNode(tp) {
				continue
			}
			if tp == s.Main && editOK {
				// A dependency that requires the main module back. The main
				// module is always its own version, so the edge selects nothing.
				continue
			}
			if fv == "" && fp != s.Main {
				probs.add("%s line %d starts from %s, which has no version and isn't the main module", fileGraph, n+1, fp)
				graphOK = false
				break
			}
			if _, ok := parseSemver(tv); !ok {
				probs.add("%s line %d has a bad version: %q", fileGraph, n+1, trimForMsg(line))
				graphOK = false
				break
			}
			if fv != "" {
				if _, ok := parseSemver(fv); !ok {
					probs.add("%s line %d has a bad version: %q", fileGraph, n+1, trimForMsg(line))
					graphOK = false
					break
				}
			}
			s.Edges = append(s.Edges, edge{fp, fv, tp, tv})
		}
		// go mod graph prints the main module's go version as an edge to
		// go@VERSION, and that node's edge to a toolchain, usually near the
		// end. Both must be there and agree with go.mod.
		if graphOK && editOK && s.GoLine != "" {
			switch {
			case mainGo == "":
				probs.add("%s has no edge from %s to its go version %s, so it may be cut off", fileGraph, s.Main, s.GoLine)
			case mainGo != s.GoLine:
				probs.add("%s says %s needs go %s but go.mod says go %s, so it may be cut off or from another module", fileGraph, s.Main, mainGo, s.GoLine)
			case !goLines[mainGo]:
				probs.add("%s has no go@%s toolchain line, so it may be cut off", fileGraph, mainGo)
			}
		}
	}

	// Cross-checks between go.mod, the module list and the graph.
	if editOK && listOK && graphOK {
		targets := map[string]bool{}
		for _, e := range s.Edges {
			targets[e.toPath] = true
			sel, ok := s.Selected[e.toPath]
			if !ok {
				probs.add("%s requires %s@%s, which %s doesn't list, so the outputs don't match", nodeName(e.fromPath, e.fromVer), e.toPath, e.toVer, fileList)
				continue
			}
			if compareVersions(sel.Version, e.toVer) < 0 {
				probs.add("%s requires %s@%s but %s selects the older %s, so the outputs don't match", nodeName(e.fromPath, e.fromVer), e.toPath, e.toVer, fileList, sel.Version)
			}
		}
		for _, p := range sortedKeys(s.Selected) {
			if !targets[p] {
				probs.add("%s lists %s but no edge in %s requires it, so the graph may be cut off", fileList, p, fileGraph)
			}
		}
		for _, p := range sortedKeys(s.Requires) {
			sel, ok := s.Selected[p]
			if !ok {
				probs.add("go.mod requires %s but %s doesn't list it", p, fileList)
				continue
			}
			if compareVersions(sel.Version, s.Requires[p]) < 0 {
				probs.add("go.mod requires %s %s but %s selects the older %s", p, s.Requires[p], fileList, sel.Version)
			}
		}
	}

	// Packages: build, test and tools.
	mainImports := map[string]bool{}
	readPkgs := func(name string, data []byte, into map[string]bool, pkgs map[string]string) bool {
		if !checkText(name, data, &probs) {
			return false
		}
		list, ok := decodeStream[pkgInfo](name, data, &probs)
		if !ok {
			return false
		}
		good := true
		for _, p := range list {
			if p.ImportPath == "" {
				probs.add("%s has a package with no import path", name)
				good = false
				continue
			}
			if pkgs != nil {
				mod := ""
				if p.Module != nil {
					mod = p.Module.Path
				}
				pkgs[p.ImportPath] = mod
			}
			if p.Standard || p.Module == nil {
				continue
			}
			if p.Module.Main || p.Module.Path == s.Main {
				if name != fileTools {
					for _, imp := range p.Imports {
						imp, _, _ = strings.Cut(imp, " [")
						if !strings.HasSuffix(imp, ".test") && imp != "C" {
							mainImports[imp] = true
						}
					}
				}
				if p.Module.Path != s.Main && s.Main != "" {
					probs.add("%s has packages of main module %s but go.mod is for %s", name, p.Module.Path, s.Main)
					good = false
				}
				continue
			}
			if listOK {
				sel, ok := s.Selected[p.Module.Path]
				if !ok {
					probs.add("%s has package %s from %s, which %s doesn't list, so the outputs don't match", name, p.ImportPath, p.Module.Path, fileList)
					good = false
					continue
				}
				if sel.Version != p.Module.Version {
					probs.add("%s builds %s at %s but %s selects %s, so the outputs don't match", name, p.Module.Path, p.Module.Version, fileList, sel.Version)
					good = false
					continue
				}
			}
			into[p.Module.Path] = true
		}
		return good
	}
	buildPkgs := map[string]string{}
	testPkgs := map[string]string{}
	buildOK := readPkgs(fileBuild, in.Build, s.BinMods, buildPkgs)
	testOK := readPkgs(fileTest, in.Test, s.TestMods, testPkgs)
	if buildOK && testOK {
		// ./... matches every package of the main module, with or without
		// -test, so both outputs must list the same ones.
		for p, mod := range testPkgs {
			if mod == s.Main && !strings.Contains(p, " [") && !strings.HasSuffix(p, ".test") && matchedByDots(p) {
				if _, ok := buildPkgs[p]; !ok {
					probs.add("%s has package %s but %s doesn't, so %s may be cut off", fileTest, p, fileBuild, fileBuild)
				}
			}
		}
		for p, mod := range buildPkgs {
			if mod == s.Main {
				if _, ok := testPkgs[p]; !ok {
					probs.add("%s has package %s but %s doesn't, so %s may be cut off", fileBuild, p, fileTest, fileTest)
				}
			}
		}
		hasMain := false
		for _, mod := range buildPkgs {
			if mod == s.Main && mod != "" {
				hasMain = true
				break
			}
		}
		if !hasMain {
			probs.add("%s has no package of module %s, so ./... matched nothing or the output is from another module", fileBuild, s.Main)
		}
		for m := range s.BinMods {
			if !s.TestMods[m] {
				probs.add("%s builds %s but %s doesn't, so the two outputs don't match", fileBuild, m, fileTest)
				break
			}
		}
	}

	// Tool roots.
	if checkText(fileRoots, in.Roots, &probs) {
		var roots []ToolRoot
		dec := json.NewDecoder(bytes.NewReader(in.Roots))
		if err := dec.Decode(&roots); err != nil || dec.More() || roots == nil {
			probs.add("%s is not a JSON list of tool packages", fileRoots)
		} else {
			s.Roots = roots
			inRoots := map[string]bool{}
			for _, r := range roots {
				if r.Package == "" || r.Source == "" {
					probs.add("%s has an entry with no package or source", fileRoots)
				}
				inRoots[r.Package] = true
			}
			for _, t := range s.Tools {
				if !inRoots[t] {
					probs.add("go.mod has tool %s but %s doesn't, so they come from different modules", t, fileRoots)
				}
			}
		}
	}
	if len(s.Roots) > 0 {
		if in.Tools == nil {
			probs.add("%s is missing, but there are %d tool packages", fileTools, len(s.Roots))
		} else if readPkgs(fileTools, in.Tools, s.ToolMods, s.ToolPkgs) {
			for _, r := range s.Roots {
				if _, ok := s.ToolPkgs[r.Package]; !ok {
					probs.add("%s has no package %s, so it may be cut off or from another module", fileTools, r.Package)
				}
			}
		}
	} else if in.Tools != nil && len(bytes.TrimSpace(in.Tools)) > 0 {
		probs.add("%s is present but there are no tool packages", fileTools)
	}

	// Imports of the module's own files under any tags.
	if checkText(fileImports, in.Imports, &probs) {
		var imports []string
		dec := json.NewDecoder(bytes.NewReader(in.Imports))
		if err := dec.Decode(&imports); err != nil || dec.More() || imports == nil {
			probs.add("%s is not a JSON list of import paths", fileImports)
		} else if listOK {
			have := map[string]bool{}
			for _, p := range imports {
				have[p] = true
			}
			for _, p := range sortedKeys(mainImports) {
				if !have[p] && moduleOf(p, s.Selected) != "" {
					probs.add("%s lacks %s, which this module's packages import, so it's cut off or from another module", fileImports, p)
					break
				}
			}
			for _, p := range imports {
				if p == "" {
					probs.add("%s has an empty import path", fileImports)
					break
				}
				if m := moduleOf(p, s.Selected); m != "" && !s.TestMods[m] && !s.BinMods[m] {
					s.OtherMods[m] = true
				}
			}
		}
	}

	sort.Strings(probs)
	probs = dedupe(probs)
	return s, probs
}

func isGoNode(p string) bool { return p == "go" || p == "toolchain" }

func nodeName(path, ver string) string {
	if ver == "" {
		return path
	}
	return path + "@" + ver
}

func trimForMsg(s string) string {
	if len(s) > 80 {
		return s[:80] + "..."
	}
	return s
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func dedupe(p Problems) Problems {
	var out Problems
	for i, s := range p {
		if i == 0 || s != p[i-1] {
			out = append(out, s)
		}
	}
	return out
}

// moduleOf returns the selected module with the longest path that is a
// prefix of the package path, or "".
func moduleOf(pkg string, selected map[string]listModule) string {
	best := ""
	for p := pkg; ; {
		if _, ok := selected[p]; ok {
			best = p
			break
		}
		i := strings.LastIndexByte(p, '/')
		if i < 0 {
			break
		}
		p = p[:i]
	}
	return best
}

// matchedByDots reports whether ./... can match the package: the pattern
// skips testdata folders and folders whose names start with . or _.
func matchedByDots(pkg string) bool {
	for _, el := range strings.Split(pkg, "/") {
		if el == "testdata" || strings.HasPrefix(el, ".") || strings.HasPrefix(el, "_") {
			return false
		}
	}
	return true
}
