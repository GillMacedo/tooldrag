package main

import (
	"sort"
	"strings"
)

// Finding is one module that your packages build at a version that a tool
// requires and nothing else in your module graph does, except go.mod's own
// require line.
//
// Kind "raised": another module in your build requires a lower version, so
// your dependencies would accept less. Kind "held": nothing but go.mod's
// own line and a tool require the module, so whether someone chose that
// version or a tool change raised the line can only be read from history.
type Finding struct {
	Kind       string   `json:"kind"`
	Module     string   `json:"module"`
	Version    string   `json:"version"`
	InBinary   bool     `json:"inBinary"`
	GoModLine  int      `json:"goModLine,omitempty"`
	RequireAt  string   `json:"requireLine,omitempty"`
	BuildFloor string   `json:"buildNeeds,omitempty"`
	BuildFrom  string   `json:"buildNeedsFrom,omitempty"`
	Chain      []string `json:"toolChain"`
	Tools      []string `json:"tools"`
}

// ToolOnlyModule is a module in the graph only because of the tools.
type ToolOnlyModule struct {
	Module  string `json:"module"`
	Version string `json:"version"`
}

// Report is the result for one module.
type Report struct {
	Module        string           `json:"module"`
	Source        string           `json:"source"`
	Roots         []ToolRoot       `json:"tools"`
	BinModules    int              `json:"binaryModules"`
	TestModules   int              `json:"testOnlyModules"`
	Findings      []Finding        `json:"raised"`
	ToolOnly      []ToolOnlyModule `json:"toolOnlyModules"`
	Replaced      []string         `json:"replacedNotChecked,omitempty"`
	RaisedBinary  int              `json:"raisedInBinaries"`
	RaisedTests   int              `json:"raisedInTestsOnly"`
	Held          int              `json:"held"`
	ToolsNotFound []string         `json:"toolsWithoutModule,omitempty"`
	OtherBuild    []string         `json:"otherPlatformOrTagModules,omitempty"`
}

type node struct{ path, ver string }

func analyze(s *Snapshot, source string) *Report {
	r := &Report{Module: s.Main, Source: source, Roots: s.Roots}
	if r.Roots == nil {
		r.Roots = []ToolRoot{}
	}
	r.Findings = []Finding{}
	r.ToolOnly = []ToolOnlyModule{}

	built := map[string]bool{} // modules your packages build, binaries or tests
	for m := range s.TestMods {
		built[m] = true
	}
	for m := range s.BinMods {
		built[m] = true
	}
	for m := range built {
		if s.BinMods[m] {
			r.BinModules++
		} else {
			r.TestModules++
		}
	}

	r.OtherBuild = sortedKeys(s.OtherMods)
	toolOnly := map[string]bool{}
	for m := range s.ToolMods {
		if !built[m] && !s.OtherMods[m] {
			toolOnly[m] = true
		}
	}

	// The module that provides each tool package, and the tool packages of
	// each module.
	toolsOfModule := map[string][]string{}
	for _, root := range s.Roots {
		mod := s.ToolPkgs[root.Package]
		if mod == "" || mod == s.Main {
			r.ToolsNotFound = append(r.ToolsNotFound, root.Package)
			continue
		}
		toolsOfModule[mod] = append(toolsOfModule[mod], root.Package)
	}

	adj := map[node][]edge{}
	var mainEdges []edge
	for _, e := range s.Edges {
		if e.fromVer == "" {
			mainEdges = append(mainEdges, e)
			continue
		}
		k := node{e.fromPath, e.fromVer}
		adj[k] = append(adj[k], e)
	}

	// The graph without the tools: start from every requirement of the main
	// module except modules that only the tools use.
	var buildStart []node
	for _, e := range mainEdges {
		if !toolOnly[e.toPath] {
			buildStart = append(buildStart, node{e.toPath, e.toVer})
		}
	}
	buildReach, _ := reach(adj, buildStart)

	// The graph of the tools: start from the tools' own modules, then the
	// other requirements that only the tools use.
	var toolStart, otherStart []node
	for _, e := range mainEdges {
		if toolsOfModule[e.toPath] != nil {
			toolStart = append(toolStart, node{e.toPath, e.toVer})
		} else if toolOnly[e.toPath] {
			otherStart = append(otherStart, node{e.toPath, e.toVer})
		}
	}
	toolReach, parent := reach(adj, toolStart, otherStart)

	// Tool-only modules: the tools' graph reaches them and the build's graph
	// doesn't, at any version.
	inBuildGraph := map[string]bool{}
	for n := range buildReach {
		inBuildGraph[n.path] = true
	}
	inToolGraph := map[string]bool{}
	for n := range toolReach {
		inToolGraph[n.path] = true
	}
	for _, m := range sortedKeys(s.Selected) {
		if inToolGraph[m] && !inBuildGraph[m] && !built[m] && !s.OtherMods[m] {
			r.ToolOnly = append(r.ToolOnly, ToolOnlyModule{m, s.Selected[m].Version})
		}
	}

	// The highest version each side requires of each module, not counting
	// the main module's own require lines.
	type floor struct {
		ver  string
		from node
	}
	buildFloor := map[string]floor{}
	toolFloor := map[string]floor{}
	for _, e := range s.Edges {
		if e.fromVer == "" {
			continue
		}
		from := node{e.fromPath, e.fromVer}
		if buildReach[from] {
			if f, ok := buildFloor[e.toPath]; !ok || compareVersions(e.toVer, f.ver) > 0 {
				buildFloor[e.toPath] = floor{e.toVer, from}
			}
		}
		if toolReach[from] {
			if f, ok := toolFloor[e.toPath]; !ok || compareVersions(e.toVer, f.ver) > 0 || (compareVersions(e.toVer, f.ver) == 0 && len(chainTo(from, parent)) < len(chainTo(f.from, parent))) {
				toolFloor[e.toPath] = floor{e.toVer, from}
			}
		}
	}
	reqLines := goModLines(s.GoModText)

	for _, m := range sortedKeys(built) {
		sel := s.Selected[m]
		if sel.Replace != nil {
			r.Replaced = append(r.Replaced, m)
			continue
		}
		tf, ok := toolFloor[m]
		if !ok || compareVersions(tf.ver, sel.Version) != 0 {
			continue
		}
		bf, hasBuild := buildFloor[m]
		if hasBuild && compareVersions(bf.ver, sel.Version) >= 0 {
			continue
		}
		f := Finding{
			Kind:      "held",
			Module:    m,
			Version:   sel.Version,
			InBinary:  s.BinMods[m],
			GoModLine: reqLines.require[m],
			RequireAt: s.Requires[m],
		}
		if hasBuild {
			f.Kind = "raised"
			f.BuildFloor = bf.ver
			f.BuildFrom = nodeName(bf.from.path, bf.from.ver)
		}
		chain := chainTo(tf.from, parent)
		for _, n := range chain {
			f.Chain = append(f.Chain, nodeName(n.path, n.ver))
		}
		f.Tools = append(f.Tools, toolsOfModule[chain[0].path]...)
		if f.Tools == nil {
			f.Tools = []string{}
		}
		switch {
		case f.Kind == "held":
			r.Held++
		case f.InBinary:
			r.RaisedBinary++
		default:
			r.RaisedTests++
		}
		r.Findings = append(r.Findings, f)
	}
	rank := func(f Finding) int {
		switch {
		case f.Kind == "raised" && f.InBinary:
			return 0
		case f.Kind == "raised":
			return 1
		}
		return 2
	}
	sort.SliceStable(r.Findings, func(i, j int) bool {
		return rank(r.Findings[i]) < rank(r.Findings[j])
	})
	return r
}

// reach walks the module graph breadth first and returns every node
// reached, with the node each was first reached from. Each stage of start
// nodes is walked to the end before the next, so a path from an earlier
// stage wins.
func reach(adj map[node][]edge, stages ...[]node) (map[node]bool, map[node]node) {
	seen := map[node]bool{}
	parent := map[node]node{}
	for _, start := range stages {
		queue := []node{}
		for _, n := range start {
			if !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
		for len(queue) > 0 {
			n := queue[0]
			queue = queue[1:]
			for _, e := range adj[n] {
				next := node{e.toPath, e.toVer}
				if !seen[next] {
					seen[next] = true
					parent[next] = n
					queue = append(queue, next)
				}
			}
		}
	}
	return seen, parent
}

func chainTo(n node, parent map[node]node) []node {
	chain := []node{n}
	for {
		p, ok := parent[chain[0]]
		if !ok {
			return chain
		}
		chain = append([]node{p}, chain...)
	}
}

type modLines struct {
	module     string
	goVersion  string
	unclosed   bool // a ( block has no closing )
	require    map[string]int
	requireVer map[string]string
	tool       map[string]int
}

// goModLines finds the line of each require and tool directive in go.mod.
func goModLines(text string) modLines {
	ml := modLines{require: map[string]int{}, requireVer: map[string]string{}, tool: map[string]int{}}
	block := ""
	for i, line := range strings.Split(text, "\n") {
		if j := strings.Index(line, "//"); j >= 0 {
			line = line[:j]
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if block != "" {
			if f[0] == ")" {
				block = ""
				continue
			}
			f = append([]string{block}, f...)
		} else if len(f) == 2 && f[1] == "(" {
			block = f[0]
			continue
		}
		if len(f) < 2 {
			continue
		}
		p := strings.Trim(f[1], `"`)
		switch f[0] {
		case "module":
			if ml.module == "" {
				ml.module = p
			}
		case "go":
			if ml.goVersion == "" {
				ml.goVersion = p
			}
		case "require":
			if _, ok := ml.require[p]; !ok && len(f) >= 3 {
				ml.require[p] = i + 1
				ml.requireVer[p] = f[2]
			}
		case "tool":
			if _, ok := ml.tool[p]; !ok {
				ml.tool[p] = i + 1
			}
		}
	}
	ml.unclosed = block != ""
	return ml
}
