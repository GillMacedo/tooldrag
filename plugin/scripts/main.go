// Command tooldrag reports the modules in a Go module's build whose versions
// are set by its tool dependencies: go.mod tool directives and tools.go
// files. Tools share the main module's graph, so a tool that requires a newer
// version of a module raises it in your binaries too.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const version = "0.1.0"

const (
	exitOK        = 0
	exitFound     = 1
	exitUsage     = 2
	exitUntrusted = 3
)

type result struct {
	Dir      string   `json:"dir"`
	Status   string   `json:"status"`
	Problems []string `json:"problems,omitempty"`
	Report   *Report  `json:"report,omitempty"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tooldrag", flag.ContinueOnError)
	fs.SetOutput(stderr)
	failFlag := fs.Bool("fail", false, "exit 1 when a tool raises a module that your binaries build")
	jsonFlag := fs.Bool("json", false, "print JSON")
	saveDir := fs.String("save", "", "also save the go command outputs to this directory")
	loadDir := fs.String("load", "", "check a snapshot saved with -save instead of running go")
	showVersion := fs.Bool("version", false, "print the version")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: tooldrag [-fail] [-json] [-save DIR] [MODULE_DIR ...]\n       tooldrag [-fail] [-json] -load SNAPSHOT_DIR\n\nReports modules your Go binaries and tests build at a version that only a\ntool dependency (go.mod tool directive or tools.go import) requires.\nExit codes: 0 done, 1 with -fail when a tool raises a module in your\nbinaries, 2 usage, 3 input that can't be trusted.\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *showVersion {
		fmt.Fprintln(stdout, "tooldrag", version)
		return exitOK
	}
	dirs := fs.Args()
	if *loadDir != "" && (len(dirs) > 0 || *saveDir != "") {
		fmt.Fprintln(stderr, "tooldrag: -load takes no module directories and can't be used with -save")
		return exitUsage
	}
	if *saveDir != "" && len(dirs) > 1 {
		fmt.Fprintln(stderr, "tooldrag: -save works with one module directory")
		return exitUsage
	}
	if *loadDir == "" && len(dirs) == 0 {
		dirs = []string{"."}
	}
	for _, d := range dirs {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			fmt.Fprintf(stderr, "tooldrag: %s is not a directory\n", d)
			return exitUsage
		}
	}

	var results []result
	if *loadDir != "" {
		results = append(results, checkLoad(*loadDir))
	}
	for _, d := range dirs {
		results = append(results, checkDir(d, *saveDir))
	}

	code := exitOK
	for _, r := range results {
		switch {
		case r.Status == "untrusted":
			code = exitUntrusted
		case *failFlag && r.Report != nil && r.Report.RaisedBinary > 0 && code == exitOK:
			code = exitFound
		}
	}
	if *jsonFlag {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.Encode(results)
	} else {
		for i, r := range results {
			if i > 0 {
				fmt.Fprintln(stdout)
			}
			printText(stdout, r)
		}
	}
	return code
}

func checkLoad(dir string) result {
	res := result{Dir: dir}
	in, probs := loadSnapshot(dir)
	if len(probs) > 0 {
		res.Status, res.Problems = "untrusted", probs
		return res
	}
	return finish(res, in, dir)
}

func checkDir(dir, saveDir string) result {
	res := result{Dir: dir}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		res.Status = "untrusted"
		res.Problems = []string{fmt.Sprintf("%s has no go.mod, so there is no module to check", dir)}
		return res
	}
	in, err := collect(dir)
	if err != nil {
		res.Status, res.Problems = "untrusted", []string{err.Error()}
		return res
	}
	res = finish(res, in, dir)
	if saveDir != "" && res.Status != "untrusted" {
		if err := saveSnapshot(saveDir, in, res.Report.Module); err != nil {
			res.Status = "untrusted"
			res.Problems = []string{fmt.Sprintf("can't save the snapshot: %v", err)}
			res.Report = nil
		}
	}
	return res
}

func finish(res result, in Inputs, source string) result {
	s, probs := parseSnapshot(in)
	if len(probs) > 0 {
		res.Status, res.Problems = "untrusted", probs
		return res
	}
	res.Status = "ok"
	res.Report = analyze(s, source)
	return res
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func printText(w io.Writer, r result) {
	if r.Status == "untrusted" {
		fmt.Fprintf(w, "%s: CAN'T CHECK. The input can't be trusted, so there is no result:\n", r.Dir)
		for _, p := range r.Problems {
			fmt.Fprintf(w, "  - %s\n", indentRest(p, "    "))
		}
		return
	}
	rep := r.Report
	head := fmt.Sprintf("%s (%s): ", rep.Module, rep.Source)
	if len(rep.Roots) == 0 {
		fmt.Fprintln(w, wrap(head+"no tool directives in go.mod and no tools files, so no tool raises your build.", ""))
		return
	}
	mods := map[string]bool{}
	for _, root := range rep.Roots {
		mods[root.Package] = true
	}
	head += fmt.Sprintf("%s. Your packages build %s, %d in binaries. ", plural(len(rep.Roots), "tool package", "tool packages"),
		plural(rep.BinModules+rep.TestModules, "module", "modules"), rep.BinModules)
	switch {
	case len(rep.Findings) == 0:
		head += "Tools raise none of them."
	case rep.Held == 0:
		head += fmt.Sprintf("Tools raise %d in binaries and %d in tests only.", rep.RaisedBinary, rep.RaisedTests)
	default:
		head += fmt.Sprintf("Tools raise %d in binaries and %d in tests only, and hold %d at the version go.mod names.", rep.RaisedBinary, rep.RaisedTests, rep.Held)
	}
	if n := len(rep.ToolOnly); n > 0 {
		head += fmt.Sprintf(" %s in the graph only for the tools.", plural(n, "module is", "modules are"))
	}
	fmt.Fprintln(w, wrap(head, ""))

	toolSource := map[string]string{}
	for _, root := range rep.Roots {
		toolSource[root.Package] = root.Source
	}
	toolNames := func(f Finding) string {
		var names []string
		for _, t := range f.Tools {
			names = append(names, fmt.Sprintf("%s (%s)", t, toolSource[t]))
		}
		return strings.Join(names, ", ")
	}
	var held []Finding
	for _, f := range rep.Findings {
		if f.Kind == "held" {
			held = append(held, f)
			continue
		}
		fmt.Fprintln(w)
		kind, where, builds := "RAISED", "in binaries", "binaries build"
		if !f.InBinary {
			kind, where, builds = "RAISED-IN-TESTS", "in tests only", "tests build"
		}
		if f.GoModLine > 0 {
			where += fmt.Sprintf(", go.mod:%d", f.GoModLine)
		}
		fmt.Fprintf(w, "%s  %s %s  (%s)\n", kind, f.Module, f.Version, where)
		msg := fmt.Sprintf("Your %s %s because a tool requires it. The rest of your module graph requires at most %s (%s).", builds, f.Version, f.BuildFloor, f.BuildFrom)
		switch {
		case f.RequireAt == f.Version:
			msg += fmt.Sprintf(" go.mod says %s too, so lowering that line changes nothing while the tool stays.", f.Version)
		case f.RequireAt != "":
			msg += fmt.Sprintf(" go.mod says %s.", f.RequireAt)
		}
		fmt.Fprintln(w, wrap(msg, "  "))
		if len(f.Tools) > 0 {
			fmt.Fprintf(w, "    tool %s\n", toolNames(f))
		}
		fmt.Fprintf(w, "    %s requires %s %s\n", strings.Join(f.Chain, " -> "), f.Module, f.Version)
	}
	if len(held) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, wrap("HELD: only go.mod's own require line and a tool require these, at the version your build uses. The tool keeps them from going lower. Whether someone chose the version or a tool change raised it shows in go.mod's history.", ""))
		for _, f := range held {
			where := "binaries"
			if !f.InBinary {
				where = "tests only"
			}
			if f.GoModLine > 0 {
				where += fmt.Sprintf(", go.mod:%d", f.GoModLine)
			}
			fmt.Fprintf(w, "  %s %s (%s): %s requires it\n", f.Module, f.Version, where, f.Chain[len(f.Chain)-1])
		}
	}
	if n := len(rep.ToolOnly); n > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, wrap(fmt.Sprintf("TOOL-ONLY: %s in the module graph only because of the tools. Your packages don't build %s, but go mod download fetches %s and update bots watch %s.",
			plural(n, "module is", "modules are"), pick(n, "it", "them"), pick(n, "it", "them"), pick(n, "it", "them")), ""))
		const show = 8
		for i, m := range rep.ToolOnly {
			if i == show {
				fmt.Fprintf(w, "  ... and %d more (-json lists all)\n", n-show)
				break
			}
			fmt.Fprintf(w, "  %s %s\n", m.Module, m.Version)
		}
	}
	if len(rep.ToolsNotFound) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "NOTE: these tools are packages of this module, so they add no requirements: %s\n", strings.Join(rep.ToolsNotFound, ", "))
	}
	if n := len(rep.OtherBuild); n > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, wrap(fmt.Sprintf("NOTE: your Go files import %s only under other build tags or platforms, so go list didn't load %s here. They count as part of your build, but versions they need aren't checked: %s", plural(n, "module", "modules"), pick(n, "it", "them"), strings.Join(rep.OtherBuild, ", ")), ""))
	}
	if len(rep.Replaced) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, wrap(fmt.Sprintf("NOTE: not checked because go.mod replaces them, so the replacement decides what builds: %s", strings.Join(rep.Replaced, ", ")), ""))
	}
}

func pick(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func indentRest(s, indent string) string {
	return strings.ReplaceAll(s, "\n", "\n"+indent)
}

// wrap breaks text into lines of at most 80 columns, each starting with
// indent.
func wrap(text, indent string) string {
	var b strings.Builder
	line := indent
	for _, word := range strings.Fields(text) {
		if len(line) > len(indent) && len(line)+1+len(word) > 80 {
			b.WriteString(line)
			b.WriteByte('\n')
			line = indent
		}
		if len(line) > len(indent) {
			line += " "
		}
		line += word
	}
	b.WriteString(line)
	return b.String()
}
