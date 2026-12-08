package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const pkgFields = "-json=ImportPath,Standard,Module,Imports"

// goEnv is the environment for every go command: read-only and without a
// workspace, whatever the user set.
func goEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GOFLAGS=") || strings.HasPrefix(kv, "GOWORK=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "GOFLAGS=-mod=readonly", "GOWORK=off")
}

func runGo(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = goEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("go %s failed: %s", strings.Join(args, " "), msg)
	}
	return stdout.Bytes(), nil
}

// findToolFiles looks for the tools.go pattern: non-test Go files that only
// blank-import packages and are behind a build tag whose name contains
// "tool". It also returns every import of the module's other Go files, test
// files included, under any build tags except "ignore", because go list
// only loads the files for the current platform and tags. It skips vendor,
// testdata, hidden folders and nested modules.
func findToolFiles(root string) ([]ToolRoot, []string, error) {
	var roots []ToolRoot
	imports := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path == root {
				return nil
			}
			if name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			return nil
		}
		found, other, err := readFileImports(root, path, !strings.HasSuffix(name, "_test.go"))
		if err != nil {
			return err
		}
		roots = append(roots, found...)
		for _, p := range other {
			imports[p] = true
		}
		return nil
	})
	return roots, sortedKeys(imports), err
}

// readFileImports returns the tool roots of a tools file, or else the file's
// imports. Files tagged "ignore" are skipped, as go mod tidy does.
func readFileImports(root, path string, mayBeTools bool) ([]ToolRoot, []string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return nil, nil, fmt.Errorf("can't parse %s: %v", path, err)
	}
	var tags []string
	ignored := false
	for _, cg := range f.Comments {
		if cg.Pos() > f.Package {
			break
		}
		for _, c := range cg.List {
			if !constraint.IsGoBuild(c.Text) {
				continue
			}
			expr, err := constraint.Parse(c.Text)
			if err != nil {
				return nil, nil, fmt.Errorf("bad build constraint in %s: %v", path, err)
			}
			expr.Eval(func(tag string) bool {
				if strings.Contains(strings.ToLower(tag), "tool") {
					tags = append(tags, tag)
				}
				if tag == "ignore" {
					ignored = true
				}
				return false
			})
		}
	}
	var paths []string
	allBlank := len(f.Imports) > 0
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, nil, fmt.Errorf("bad import in %s: %v", path, err)
		}
		paths = append(paths, p)
		if imp.Name == nil || imp.Name.Name != "_" {
			allBlank = false
		}
	}
	if ignored {
		return nil, nil, nil
	}
	if !mayBeTools || len(tags) == 0 || !allBlank {
		return nil, paths, nil
	}
	rel, _ := filepath.Rel(root, path)
	var out []ToolRoot
	for i, imp := range f.Imports {
		out = append(out, ToolRoot{
			Package: paths[i],
			Source:  fmt.Sprintf("%s:%d", filepath.ToSlash(rel), fset.Position(imp.Pos()).Line),
			Tags:    uniq(tags),
		})
	}
	return out, nil, nil
}

func uniq(s []string) []string {
	sort.Strings(s)
	var out []string
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// collect runs the go commands in dir and returns their raw output. An
// error means the input can't be trusted.
func collect(dir string) (Inputs, error) {
	var in Inputs
	gomod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return in, fmt.Errorf("can't read go.mod: %v", err)
	}
	in.GoMod = gomod
	if in.Edit, err = runGo(dir, "mod", "edit", "-json"); err != nil {
		return in, err
	}
	var e struct{ Tool []struct{ Path string } }
	if err := json.Unmarshal(in.Edit, &e); err != nil {
		return in, fmt.Errorf("go mod edit -json printed something that isn't JSON: %v", err)
	}
	lines := goModLines(string(gomod))
	roots := []ToolRoot{}
	for _, t := range e.Tool {
		src := "go.mod"
		if n := lines.tool[t.Path]; n > 0 {
			src = fmt.Sprintf("go.mod:%d", n)
		}
		roots = append(roots, ToolRoot{Package: t.Path, Source: src})
	}
	fileRoots, imports, err := findToolFiles(dir)
	if err != nil {
		return in, err
	}
	if imports == nil {
		imports = []string{}
	}
	if in.Imports, err = json.MarshalIndent(imports, "", "\t"); err != nil {
		return in, err
	}
	in.Imports = append(in.Imports, '\n')
	directive := map[string]bool{}
	for _, r := range roots {
		directive[r.Package] = true
	}
	for _, r := range fileRoots {
		if !directive[r.Package] {
			roots = append(roots, r)
		}
	}
	if in.Roots, err = json.MarshalIndent(roots, "", "\t"); err != nil {
		return in, err
	}
	in.Roots = append(in.Roots, '\n')

	if in.List, err = runGo(dir, "list", "-m", "-json", "all"); err != nil {
		return in, err
	}
	if in.Graph, err = runGo(dir, "mod", "graph"); err != nil {
		return in, err
	}
	if in.Build, err = runGo(dir, "list", "-deps", pkgFields, "./..."); err != nil {
		return in, err
	}
	if len(bytes.TrimSpace(in.Build)) == 0 {
		return in, fmt.Errorf("go list ./... matched no packages in %s, so there is no build to check", dir)
	}
	if in.Test, err = runGo(dir, "list", "-deps", "-test", pkgFields, "./..."); err != nil {
		return in, err
	}
	if len(roots) > 0 {
		// No -tags here: the tools tag only hides the file that imports the
		// tools, and it would also switch on tools files in dependencies.
		var pkgs []string
		seen := map[string]bool{}
		for _, r := range roots {
			if !seen[r.Package] {
				seen[r.Package] = true
				pkgs = append(pkgs, r.Package)
			}
		}
		args := append([]string{"list", "-deps", pkgFields}, pkgs...)
		if in.Tools, err = runGo(dir, args...); err != nil {
			return in, err
		}
	}
	return in, nil
}

// manifest lists the SHA-256 of each snapshot file, so -load can refuse a
// file that was cut or edited after -save.
type manifest struct {
	Tool   string            `json:"tool"`
	Module string            `json:"module"`
	Files  map[string]string `json:"files"`
}

func (in Inputs) files() map[string][]byte {
	m := map[string][]byte{
		fileEdit: in.Edit, fileList: in.List, fileGraph: in.Graph,
		fileBuild: in.Build, fileTest: in.Test, fileRoots: in.Roots, fileGoMod: in.GoMod,
		fileImports: in.Imports,
	}
	if in.Tools != nil {
		m[fileTools] = in.Tools
	}
	return m
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func saveSnapshot(dir string, in Inputs, module string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	m := manifest{Tool: "tooldrag " + version, Module: module, Files: map[string]string{}}
	for name, data := range in.files() {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
		m.Files[name] = sum(data)
	}
	data, err := json.MarshalIndent(m, "", "\t")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "snapshot.json"), append(data, '\n'), 0o644)
}

// loadSnapshot reads a snapshot and checks every file against the manifest.
func loadSnapshot(dir string) (Inputs, Problems) {
	var in Inputs
	var probs Problems
	data, err := os.ReadFile(filepath.Join(dir, "snapshot.json"))
	if err != nil {
		probs.add("%s has no readable snapshot.json, so its files can't be checked for cuts or edits (make snapshots with -save): %v", dir, err)
		return in, probs
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil || len(m.Files) == 0 {
		probs.add("snapshot.json in %s isn't a tooldrag manifest", dir)
		return in, probs
	}
	required := []string{fileEdit, fileList, fileGraph, fileBuild, fileTest, fileRoots, fileGoMod, fileImports}
	for _, name := range required {
		if _, ok := m.Files[name]; !ok {
			probs.add("snapshot.json in %s doesn't list %s", dir, name)
		}
	}
	got := map[string][]byte{}
	for _, name := range sortedKeys(m.Files) {
		if !isSnapshotFile(name) {
			probs.add("snapshot.json in %s lists an unknown file %q", dir, name)
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			probs.add("%s in the snapshot %s can't be read: %v", name, dir, err)
			continue
		}
		if sum(b) != m.Files[name] {
			probs.add("%s in the snapshot %s changed after it was saved (its SHA-256 doesn't match snapshot.json), so it may be cut off or edited", name, dir)
			continue
		}
		got[name] = b
	}
	if len(probs) > 0 {
		return in, probs
	}
	in.Edit, in.List, in.Graph = got[fileEdit], got[fileList], got[fileGraph]
	in.Build, in.Test, in.Roots, in.GoMod = got[fileBuild], got[fileTest], got[fileRoots], got[fileGoMod]
	in.Tools = got[fileTools]
	in.Imports = got[fileImports]
	return in, nil
}

func isSnapshotFile(name string) bool {
	switch name {
	case fileEdit, fileList, fileGraph, fileBuild, fileTest, fileTools, fileRoots, fileGoMod, fileImports:
		return true
	}
	return false
}
