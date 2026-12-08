package main

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const snaps = "../../examples/snapshots"

func TestCompareVersions(t *testing.T) {
	ordered := []string{
		"v0.0.0-20200101000000-abcdefabcdef",
		"v0.0.0-20240101000000-abcdefabcdef",
		"v0.1.0",
		"v1.0.0-alpha",
		"v1.0.0-alpha.1",
		"v1.0.0-alpha.beta",
		"v1.0.0-beta.2",
		"v1.0.0-beta.11",
		"v1.0.0-rc.1",
		"v1.0.0",
		"v1.2.0",
		"v1.10.0",
		"v2.0.0+incompatible",
		"v10.0.0",
	}
	for i := range ordered {
		for j := range ordered {
			got := compareVersions(ordered[i], ordered[j])
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got != want {
				t.Errorf("compareVersions(%s, %s) = %d, want %d", ordered[i], ordered[j], got, want)
			}
		}
	}
	for _, bad := range []string{"", "1.0.0", "v1.0", "v01.0.0", "v1.0.0-", "v1.0.0+", "vx.y.z", "v1.0.0-a..b"} {
		if _, ok := parseSemver(bad); ok {
			t.Errorf("parseSemver(%q) accepted a bad version", bad)
		}
	}
}

func runTool(t *testing.T, args ...string) (string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return out.String() + errb.String(), code
}

func loadReport(t *testing.T, dir string) *Report {
	t.Helper()
	in, probs := loadSnapshot(dir)
	if len(probs) > 0 {
		t.Fatalf("load %s: %v", dir, probs)
	}
	s, probs := parseSnapshot(in)
	if len(probs) > 0 {
		t.Fatalf("parse %s: %v", dir, probs)
	}
	return analyze(s, dir)
}

type want struct {
	raisedBin, raisedTests, held, toolOnly int
	roots                                  int
	findings                               map[string]string // module -> "kind version binary|tests"
}

func TestSnapshots(t *testing.T) {
	cases := map[string]want{
		"orders": {1, 1, 0, 2, 1, map[string]string{
			"example.com/retry":  "raised v1.4.0 binary",
			"example.com/assert": "raised v1.2.0 tests",
		}},
		"billing":      {1, 0, 0, 2, 1, map[string]string{"example.com/retry": "raised v1.4.0 binary"}},
		"ledger":       {0, 0, 0, 4, 1, nil},
		"orders-split": {0, 0, 0, 0, 0, nil},
		"gilt": {2, 1, 1, 338, 8, map[string]string{
			"github.com/go-viper/mapstructure/v2": "raised v2.5.0 binary",
			"github.com/pelletier/go-toml/v2":     "raised v2.4.3 binary",
			"github.com/stretchr/testify":         "raised v1.12.1 tests",
			"github.com/spf13/cobra":              "held v1.10.2 binary",
		}},
		"hydra": {0, 0, 2, 46, 8, map[string]string{
			"github.com/toqueteos/webbrowser":  "held v1.2.0 binary",
			"github.com/magiconair/properties": "held v1.8.9 tests",
		}},
		"temporal": {0, 0, 0, 0, 3, nil},
	}
	for name, w := range cases {
		t.Run(name, func(t *testing.T) {
			r := loadReport(t, filepath.Join(snaps, name))
			if r.RaisedBinary != w.raisedBin || r.RaisedTests != w.raisedTests || r.Held != w.held || len(r.Roots) != w.roots {
				t.Errorf("got raised %d/%d held %d roots %d, want %d/%d %d %d", r.RaisedBinary, r.RaisedTests, r.Held, len(r.Roots), w.raisedBin, w.raisedTests, w.held, w.roots)
			}
			if len(r.ToolOnly) != w.toolOnly {
				t.Errorf("got %d tool-only modules, want %d", len(r.ToolOnly), w.toolOnly)
			}
			got := map[string]string{}
			for _, f := range r.Findings {
				where := "binary"
				if !f.InBinary {
					where = "tests"
				}
				got[f.Module] = f.Kind + " " + f.Version + " " + where
				if len(f.Chain) == 0 {
					t.Errorf("%s has no tool chain", f.Module)
				}
				if f.Kind == "raised" && (f.BuildFloor == "" || compareVersions(f.BuildFloor, f.Version) >= 0) {
					t.Errorf("%s is raised but the build needs %q", f.Module, f.BuildFloor)
				}
			}
			if len(got) != len(w.findings) {
				t.Errorf("got findings %v, want %v", got, w.findings)
			}
			for m, k := range w.findings {
				if got[m] != k {
					t.Errorf("%s: got %q, want %q", m, got[m], k)
				}
			}
		})
	}
}

func TestOrdersChainNamesTheTool(t *testing.T) {
	r := loadReport(t, filepath.Join(snaps, "orders"))
	for _, f := range r.Findings {
		if f.Module != "example.com/retry" {
			continue
		}
		if f.BuildFrom != "example.com/payclient@v1.0.0" || f.BuildFloor != "v1.0.0" {
			t.Errorf("build floor %s from %s", f.BuildFloor, f.BuildFrom)
		}
		if strings.Join(f.Chain, " ") != "example.com/lintkit@v0.9.0" || len(f.Tools) != 1 || f.Tools[0] != "example.com/lintkit/cmd/lintkit" {
			t.Errorf("chain %v tools %v", f.Chain, f.Tools)
		}
		if f.GoModLine != 9 {
			t.Errorf("go.mod line %d, want 9", f.GoModLine)
		}
		return
	}
	t.Fatal("retry not reported")
}

func TestExitCodes(t *testing.T) {
	cases := []struct {
		args []string
		code int
		text string
	}{
		{[]string{"-load", snaps + "/orders"}, 0, "RAISED  example.com/retry v1.4.0"},
		{[]string{"-fail", "-load", snaps + "/orders"}, 1, "RAISED  example.com/retry v1.4.0"},
		{[]string{"-fail", "-load", snaps + "/billing"}, 1, "tools/tools.go:8"},
		{[]string{"-fail", "-load", snaps + "/ledger"}, 0, "Tools raise none of them."},
		{[]string{"-fail", "-load", snaps + "/orders-split"}, 0, "no tool raises your build"},
		{[]string{"-fail", "-load", snaps + "/hydra"}, 0, "HELD:"},
		{[]string{"-fail", "-load", snaps + "/temporal"}, 0, "Tools raise none of them."},
		{[]string{"-load", snaps + "/orders-cut"}, 3, "CAN'T CHECK"},
		{[]string{"-fail", "-load", snaps + "/orders-cut"}, 3, "CAN'T CHECK"},
		{[]string{"-load", snaps + "/does-not-exist"}, 3, "CAN'T CHECK"},
		{[]string{"-load", snaps + "/orders", "."}, 2, "-load takes no module directories"},
		{[]string{"-bogus"}, 2, "flag provided but not defined"},
		{[]string{"/does/not/exist"}, 2, "not a directory"},
		{[]string{"-version"}, 0, "tooldrag " + version},
	}
	for _, c := range cases {
		out, code := runTool(t, c.args...)
		if code != c.code || !strings.Contains(out, c.text) {
			t.Errorf("%v: exit %d, want %d, output:\n%s", c.args, code, c.code, out)
		}
	}
}

func TestJSONOutput(t *testing.T) {
	out, code := runTool(t, "-json", "-fail", "-load", snaps+"/orders")
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	var res []result
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Status != "ok" || res[0].Report.RaisedBinary != 1 || res[0].Report.Findings[0].Module != "example.com/retry" {
		t.Errorf("unexpected JSON: %s", out)
	}
	out, code = runTool(t, "-json", "-load", snaps+"/orders-cut")
	if code != 3 || !strings.Contains(out, `"status": "untrusted"`) || strings.Contains(out, `"report"`) {
		t.Errorf("cut snapshot in JSON: exit %d\n%s", code, out)
	}
}

// copySnapshot copies a snapshot to a temporary directory.
func copySnapshot(t *testing.T, name string) string {
	t.Helper()
	dst := t.TempDir()
	src := filepath.Join(snaps, name)
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

// resign rewrites snapshot.json so the edited files match it, to test the
// content checks on their own.
func resign(t *testing.T, dir string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for name := range m.Files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			delete(m.Files, name)
			continue
		}
		m.Files[name] = sum(data)
	}
	out, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, "snapshot.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func cutHalf(b []byte) []byte { return b[:len(b)/2] }

func cutLastLine(b []byte) []byte {
	s := strings.TrimRight(string(b), "\n")
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return []byte(s[:i+1])
	}
	return nil
}

// cutLastObject drops the last JSON object of a go list stream, so what is
// left is still valid JSON.
func cutLastObject(b []byte) []byte {
	s := strings.TrimRight(string(b), "\n")
	if i := strings.LastIndex(s, "\n}\n{"); i >= 0 {
		return []byte(s[:i+3])
	}
	return nil
}

func garbage() []byte {
	r := rand.New(rand.NewSource(1))
	b := make([]byte, 4096)
	r.Read(b)
	return b
}

var (
	goError = []byte("go: updates to go.mod needed; to update it:\n\tgo mod tidy\n")
	vetFail = []byte("# example.com/orders\n./main.go:14:2: undefined: payclient.Charj\nFAIL\texample.com/orders [build failed]\n")
)

// TestBadInputNeverClean replaces each snapshot file in turn, with the
// others real, and checks that the result is exit 3 and no report, with and
// without -fail, whether or not snapshot.json was rewritten to match.
func TestBadInputNeverClean(t *testing.T) {
	files := []string{fileEdit, fileList, fileGraph, fileBuild, fileTest, fileTools, fileRoots, fileGoMod, fileImports}
	for _, base := range []string{"orders", "ledger", "billing", "gilt"} {
		other := "gilt"
		if base == "gilt" {
			other = "hydra"
		}
		for _, file := range files {
			orig, err := os.ReadFile(filepath.Join(snaps, base, file))
			if err != nil {
				t.Fatal(err)
			}
			otherData, err := os.ReadFile(filepath.Join(snaps, other, file))
			if err != nil {
				t.Fatal(err)
			}
			variants := map[string][]byte{
				"empty":           {},
				"blank":           []byte("\n\n  \n"),
				"garbage":         garbage(),
				"half":            cutHalf(orig),
				"go error":        goError,
				"build failure":   vetFail,
				"other project":   otherData,
				"null":            []byte("null\n"),
				"json of nothing": []byte("{}\n"),
			}
			if file == fileGraph || file == fileGoMod {
				variants["last line cut"] = cutLastLine(orig)
			}
			if c := cutLastObject(orig); c != nil {
				variants["last object cut"] = c
			}
			for vname, data := range variants {
				for _, signed := range []bool{false, true} {
					dir := copySnapshot(t, base)
					if err := os.WriteFile(filepath.Join(dir, file), data, 0o644); err != nil {
						t.Fatal(err)
					}
					if signed {
						resign(t, dir)
					}
					for _, fail := range []bool{false, true} {
						args := []string{"-load", dir}
						if fail {
							args = append([]string{"-fail"}, args...)
						}
						out, code := runTool(t, args...)
						if code != exitUntrusted || !strings.Contains(out, "CAN'T CHECK") || strings.Contains(out, "Tools raise") || strings.Contains(out, "no tool raises your build") {
							if signed && knownUndetectable(base, file, vname) {
								continue
							}
							t.Errorf("%s/%s %s (manifest rewritten %v, -fail %v): exit %d\n%s", base, file, vname, signed, fail, code, out)
						}
					}
				}
			}
		}
	}
}

// knownUndetectable lists edits that leave a valid, consistent snapshot, so
// only the SHA-256 manifest catches them. The test still requires exit 3
// for them when the manifest isn't rewritten.
func knownUndetectable(base, file, variant string) bool {
	switch {
	case file == fileTest && variant == "last object cut":
		// The last object is the generated test main, which adds no module.
		return true
	case base == "gilt" && file == fileGraph && variant == "last line cut":
		// go mod graph has no order or trailer that shows a missing last
		// edge when the rest of the graph still agrees with the module list.
		return true
	}
	return false
}

func TestMissingFiles(t *testing.T) {
	for _, file := range []string{fileEdit, fileList, fileGraph, fileBuild, fileTest, fileTools, fileRoots, fileGoMod, fileImports, "snapshot.json"} {
		for _, signed := range []bool{false, true} {
			dir := copySnapshot(t, "orders")
			os.Remove(filepath.Join(dir, file))
			if signed && file != "snapshot.json" {
				resign(t, dir)
			}
			out, code := runTool(t, "-fail", "-load", dir)
			if code != exitUntrusted || strings.Contains(out, "Tools raise") {
				t.Errorf("without %s (manifest rewritten %v): exit %d\n%s", file, signed, code, out)
			}
		}
	}
}

func TestSwappedOutputsDisagree(t *testing.T) {
	// Each file swapped with the same file of another made-up service.
	// tools.json isn't swapped: both services use the same tool at the same
	// versions, so billing's is equivalent. TestBadInputNeverClean swaps in
	// gilt's.
	for _, file := range []string{fileEdit, fileList, fileGraph, fileBuild, fileTest, fileGoMod} {
		dir := copySnapshot(t, "orders")
		data, err := os.ReadFile(filepath.Join(snaps, "billing", file))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, file), data, 0o644)
		resign(t, dir)
		out, code := runTool(t, "-load", dir)
		if code != exitUntrusted {
			t.Errorf("orders with billing's %s: exit %d\n%s", file, code, out)
		}
	}
}

func TestGoModLines(t *testing.T) {
	text := "module example.com/m\n\ngo 1.24\n\nrequire example.com/a v1.0.0\n\nrequire (\n\texample.com/b v1.2.0 // indirect\n\t\"example.com/c\" v0.1.0\n)\n\ntool example.com/t/cmd/t\n\ntool (\n\texample.com/u // comment\n)\n"
	ml := goModLines(text)
	if ml.module != "example.com/m" || ml.require["example.com/a"] != 5 || ml.require["example.com/b"] != 8 || ml.require["example.com/c"] != 9 || ml.requireVer["example.com/b"] != "v1.2.0" {
		t.Errorf("require lines: %+v", ml)
	}
	if ml.tool["example.com/t/cmd/t"] != 12 || ml.tool["example.com/u"] != 15 {
		t.Errorf("tool lines: %v", ml.tool)
	}
}

func TestFindToolFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n")
	write("tools/tools.go", "//go:build tools\n\npackage tools\n\nimport (\n\t_ \"example.com/a/cmd/a\"\n\t_ \"example.com/b\"\n)\n")
	write("hack/deps.go", "//go:build tools_deps && !windows\n\npackage hack\n\nimport _ \"example.com/c\"\n")
	write("main.go", "package main\n\nimport _ \"example.com/d\"\n\nfunc main() {}\n")
	write("linux.go", "//go:build linux\n\npackage main\n\nimport _ \"example.com/e\"\n")
	write("mixed/mixed.go", "//go:build tools\n\npackage mixed\n\nimport (\n\t_ \"example.com/f\"\n\t\"fmt\"\n)\n\nvar _ = fmt.Sprint\n")
	write("vendor/x/tools.go", "//go:build tools\n\npackage x\n\nimport _ \"example.com/g\"\n")
	write("testdata/tools.go", "//go:build tools\n\npackage x\n\nimport _ \"example.com/h\"\n")
	write("nested/go.mod", "module example.com/nested\n")
	write("nested/tools.go", "//go:build tools\n\npackage x\n\nimport _ \"example.com/i\"\n")
	write("tools/tools_test.go", "//go:build tools\n\npackage tools\n\nimport _ \"example.com/j\"\n")
	write("gen.go", "//go:build ignore\n\npackage main\n\nimport _ \"example.com/k\"\n")

	roots, imports, err := findToolFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(imports, " "); got != "example.com/d example.com/e example.com/f example.com/j fmt" {
		t.Errorf("imports under any tags: %s", got)
	}
	got := map[string]string{}
	for _, r := range roots {
		got[r.Package] = r.Source + " " + strings.Join(r.Tags, ",")
	}
	want := map[string]string{
		"example.com/a/cmd/a": "tools/tools.go:6 tools",
		"example.com/b":       "tools/tools.go:7 tools",
		"example.com/c":       "hack/deps.go:5 tools_deps",
	}
	if len(got) != len(want) {
		t.Errorf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q, want %q", k, got[k], v)
		}
	}

	write("broken/tools.go", "//go:build tools\n\npackage tools\n\nimport _ \"example.com/a\n")
	if _, _, err := findToolFiles(dir); err == nil {
		t.Error("a Go file that doesn't parse was accepted")
	}
}

func TestMatchedByDots(t *testing.T) {
	for p, want := range map[string]bool{
		"example.com/m/internal/x":          true,
		"example.com/m/controller/testdata": false,
		"example.com/m/_old/x":              false,
		"example.com/m/.hidden":             false,
	} {
		if matchedByDots(p) != want {
			t.Errorf("matchedByDots(%s) = %v", p, !want)
		}
	}
}
