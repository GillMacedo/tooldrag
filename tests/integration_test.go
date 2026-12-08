// Package tests runs tooldrag against the made-up modules in examples/,
// served through a file-based GOPROXY, so the tests need no network.
package tests

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

var (
	setupOnce sync.Once
	setupErr  error
	toolBin   string
	goEnv     []string
	workDir   string
)

// TestMain builds tooldrag and the module proxy once, and removes the
// read-only module cache afterwards.
func TestMain(m *testing.M) {
	code := m.Run()
	if workDir != "" {
		cmd := exec.Command("go", "clean", "-modcache")
		cmd.Env = goEnv
		cmd.Run()
		os.RemoveAll(workDir)
	}
	os.Exit(code)
}

func setup(t *testing.T) {
	t.Helper()
	setupOnce.Do(func() {
		workDir, setupErr = os.MkdirTemp("", "tooldrag-test")
		if setupErr != nil {
			return
		}
		proxy := filepath.Join(workDir, "proxy")
		if setupErr = buildProxy("../examples/modules", proxy); setupErr != nil {
			return
		}
		goEnv = append(cleanEnv(),
			"GOPROXY=file://"+filepath.ToSlash(proxy),
			"GOSUMDB=off",
			"GONOSUMDB=",
			"GOPRIVATE=",
			"GOTOOLCHAIN=local",
			"GOMODCACHE="+filepath.Join(workDir, "modcache"),
			"GOFLAGS=",
		)
		exe := "tooldrag"
		if out, err := exec.Command("go", "env", "GOEXE").Output(); err == nil {
			exe += strings.TrimSpace(string(out))
		}
		toolBin = filepath.Join(workDir, exe)
		cmd := exec.Command("go", "build", "-o", toolBin, "./plugin/scripts")
		cmd.Dir = ".."
		if out, err := cmd.CombinedOutput(); err != nil {
			setupErr = fmt.Errorf("build tooldrag: %v\n%s", err, out)
		}
	})
	if setupErr != nil {
		t.Fatal(setupErr)
	}
}

func cleanEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		switch strings.SplitN(kv, "=", 2)[0] {
		case "GOPROXY", "GOSUMDB", "GONOSUMDB", "GOPRIVATE", "GOTOOLCHAIN", "GOMODCACHE", "GOFLAGS", "GOWORK":
			continue
		}
		env = append(env, kv)
	}
	return env
}

// buildProxy writes a GOPROXY tree for every src/PATH@VERSION directory.
func buildProxy(src, dst string) error {
	dirs, err := filepath.Glob(filepath.Join(src, "*", "*@*"))
	if err != nil || len(dirs) == 0 {
		return fmt.Errorf("no example modules in %s: %v", src, err)
	}
	versions := map[string][]string{}
	for _, d := range dirs {
		rel, _ := filepath.Rel(src, d)
		mod, ver, _ := strings.Cut(filepath.ToSlash(rel), "@")
		at := filepath.Join(dst, filepath.FromSlash(mod), "@v")
		if err := os.MkdirAll(at, 0o755); err != nil {
			return err
		}
		gomod, err := os.ReadFile(filepath.Join(d, "go.mod"))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(at, ver+".mod"), gomod, 0o644); err != nil {
			return err
		}
		info := fmt.Sprintf(`{"Version":%q,"Time":"2026-01-01T00:00:00Z"}`, ver)
		if err := os.WriteFile(filepath.Join(at, ver+".info"), []byte(info), 0o644); err != nil {
			return err
		}
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		err = filepath.Walk(d, func(p string, fi os.FileInfo, err error) error {
			if err != nil || fi.IsDir() {
				return err
			}
			r, _ := filepath.Rel(d, p)
			w, err := zw.Create(mod + "@" + ver + "/" + filepath.ToSlash(r))
			if err != nil {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			_, err = w.Write(b)
			return err
		})
		if err != nil {
			return err
		}
		if err := zw.Close(); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(at, ver+".zip"), buf.Bytes(), 0o644); err != nil {
			return err
		}
		versions[mod] = append(versions[mod], ver)
	}
	for mod, vs := range versions {
		sort.Strings(vs)
		list := strings.Join(vs, "\n") + "\n"
		if err := os.WriteFile(filepath.Join(dst, filepath.FromSlash(mod), "@v", "list"), []byte(list), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// goVersionAtLeast reports whether the go command is at least go1.MINOR.
func goVersionAtLeast(t *testing.T, minor int) bool {
	out, err := exec.Command("go", "env", "GOVERSION").Output()
	if err != nil {
		t.Fatal(err)
	}
	v := strings.TrimPrefix(strings.TrimSpace(string(out)), "go")
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return true // a development version
	}
	n, err := strconv.Atoi(strings.TrimFunc(parts[1], func(r rune) bool { return r < '0' || r > '9' }))
	return err != nil || n >= minor
}

// copyExample copies examples/NAME to a temporary directory.
func copyExample(t *testing.T, name string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), name)
	src := filepath.Join("..", "examples", name)
	err := filepath.Walk(src, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if fi.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func tooldrag(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(toolBin, args...)
	cmd.Dir = dir
	cmd.Env = goEnv
	out, err := cmd.CombinedOutput()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return string(out), code
}

func goCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = goEnv
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func expect(t *testing.T, name, out string, code, wantCode int, want ...string) {
	t.Helper()
	if code != wantCode {
		t.Errorf("%s: exit %d, want %d\n%s", name, code, wantCode, out)
		return
	}
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("%s: output lacks %q\n%s", name, w, out)
		}
	}
}

func TestToolsGoRaisesRetry(t *testing.T) {
	setup(t)
	dir := copyExample(t, "billing")
	out, code := tooldrag(t, dir, "-fail")
	expect(t, "billing -fail", out, code, 1, "RAISED  example.com/retry v1.4.0", "example.com/payclient@v1.0.0", "tools/tools.go:8")
	out, code = tooldrag(t, dir)
	expect(t, "billing", out, code, 0, "RAISED  example.com/retry v1.4.0")

	// The binary really runs the newer retry.
	run := goCmd(t, dir, "run", ".")
	if !strings.Contains(run, "retry v1.4.0 made 5 calls") {
		t.Errorf("billing runs: %s", run)
	}
}

func TestQuietWhenToolsRaiseNothing(t *testing.T) {
	setup(t)
	dir := copyExample(t, "ledger")
	out, code := tooldrag(t, dir, "-fail")
	expect(t, "ledger -fail", out, code, 0, "Tools raise none of them.", "example.com/retry v1.4.0")
	if strings.Contains(out, "RAISED") || strings.Contains(out, "HELD") {
		t.Errorf("ledger reported a finding:\n%s", out)
	}
}

func TestToolDirective(t *testing.T) {
	setup(t)
	if !goVersionAtLeast(t, 24) {
		t.Skip("tool directives need Go 1.24")
	}
	dir := copyExample(t, "orders")
	out, code := tooldrag(t, dir, "-fail")
	expect(t, "orders -fail", out, code, 1,
		"RAISED  example.com/retry v1.4.0  (in binaries, go.mod:9)",
		"RAISED-IN-TESTS  example.com/assert v1.2.0",
		"tool example.com/lintkit/cmd/lintkit (go.mod:17)")

	split := copyExample(t, "orders-split")
	out, code = tooldrag(t, split, "-fail")
	expect(t, "orders-split -fail", out, code, 0, "no tool raises your build")

	// What tooldrag says is what the binaries run.
	if run := goCmd(t, dir, "run", "."); !strings.Contains(run, "retry v1.4.0 made 5 calls") {
		t.Errorf("orders runs: %s", run)
	}
	if run := goCmd(t, split, "run", "."); !strings.Contains(run, "retry v1.0.0 made 3 calls") {
		t.Errorf("orders-split runs: %s", run)
	}
	bin := filepath.Join(t.TempDir(), "orders")
	goCmd(t, dir, "build", "-o", bin, ".")
	if mods := goCmd(t, dir, "version", "-m", bin); !strings.Contains(mods, "example.com/retry\tv1.4.0") {
		t.Errorf("go version -m:\n%s", mods)
	}
	// The tools module of orders-split still gets its own versions.
	if run := goCmd(t, split, "tool", "-modfile=tools/go.mod", "lintkit"); !strings.Contains(run, "retry v1.4.0") {
		t.Errorf("lintkit runs: %s", run)
	}
}

func TestSaveThenLoad(t *testing.T) {
	setup(t)
	dir := copyExample(t, "billing")
	snap := filepath.Join(t.TempDir(), "snap")
	direct, code := tooldrag(t, dir, "-json", "-save", snap)
	if code != 0 {
		t.Fatalf("save: exit %d\n%s", code, direct)
	}
	loaded, code := tooldrag(t, dir, "-json", "-load", snap)
	if code != 0 {
		t.Fatalf("load: exit %d\n%s", code, loaded)
	}
	label := func(s, src string) string {
		return strings.ReplaceAll(s, fmt.Sprintf("%q", src), `"SOURCE"`)
	}
	if label(direct, ".") != label(loaded, snap) {
		t.Errorf("saved and loaded output differ:\n%s\n---\n%s", direct, loaded)
	}
	// Cutting the saved graph by one line is caught by the manifest.
	g := filepath.Join(snap, "graph.txt")
	b, _ := os.ReadFile(g)
	lines := strings.SplitAfter(string(b), "\n")
	os.WriteFile(g, []byte(strings.Join(lines[:len(lines)-2], "")), 0o644)
	out, code := tooldrag(t, dir, "-fail", "-load", snap)
	expect(t, "cut snapshot", out, code, 3, "CAN'T CHECK", "graph.txt")
}

func TestBrokenModulesExit3(t *testing.T) {
	setup(t)
	half := func(s string) string { return s[:len(s)/2] }
	cases := []struct {
		name string
		edit func(t *testing.T, dir string)
	}{
		{"empty go.mod", func(t *testing.T, d string) { write(t, d, "go.mod", "") }},
		{"blank go.mod", func(t *testing.T, d string) { write(t, d, "go.mod", "\n\n   \n") }},
		{"garbage go.mod", func(t *testing.T, d string) { write(t, d, "go.mod", "\x00\x01\xff garbage {{{\n") }},
		{"half go.mod", func(t *testing.T, d string) { write(t, d, "go.mod", half(read(t, d, "go.mod"))) }},
		{"go.mod is a build log", func(t *testing.T, d string) {
			write(t, d, "go.mod", "# example.com/billing\n./main.go:14:2: undefined: payclient.Charj\nFAIL\n")
		}},
		{"no go.mod", func(t *testing.T, d string) { os.Remove(filepath.Join(d, "go.mod")) }},
		{"no go.sum", func(t *testing.T, d string) { os.Remove(filepath.Join(d, "go.sum")) }},
		{"half go.sum", func(t *testing.T, d string) { write(t, d, "go.sum", half(read(t, d, "go.sum"))) }},
		{"missing module", func(t *testing.T, d string) {
			write(t, d, "go.mod", read(t, d, "go.mod")+"\nrequire example.com/nothere v1.0.0\n")
		}},
		{"tools.go doesn't parse", func(t *testing.T, d string) {
			write(t, d, "tools/tools.go", "//go:build tools\n\npackage tools\n\nimport _ \"example.com/lintkit/cmd/lint\n")
		}},
		{"tools.go imports a missing package", func(t *testing.T, d string) {
			write(t, d, "tools/tools.go", "//go:build tools\n\npackage tools\n\nimport _ \"example.com/lintkit/cmd/nothere\"\n")
		}},
		{"main.go doesn't parse", func(t *testing.T, d string) { write(t, d, "main.go", "package main\n\nimport (\n") }},
		{"no packages", func(t *testing.T, d string) {
			os.Remove(filepath.Join(d, "main.go"))
		}},
	}
	for _, c := range cases {
		dir := copyExample(t, "billing")
		c.edit(t, dir)
		before, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
		for _, args := range [][]string{nil, {"-fail"}, {"-json"}} {
			out, code := tooldrag(t, dir, args...)
			if code != 3 || strings.Contains(out, "Tools raise") || strings.Contains(out, "no tool raises your build") || strings.Contains(out, `"report"`) {
				t.Errorf("%s %v: exit %d\n%s", c.name, args, code, out)
			}
		}
		if after, _ := os.ReadFile(filepath.Join(dir, "go.mod")); !bytes.Equal(after, before) {
			t.Errorf("%s: tooldrag changed go.mod", c.name)
		}
		// A failed run saves no snapshot.
		snap := filepath.Join(t.TempDir(), "snap")
		if _, code := tooldrag(t, dir, "-save", snap); code != 3 {
			t.Errorf("%s -save: exit %d", c.name, code)
		}
		if _, err := os.Stat(snap); err == nil {
			t.Errorf("%s: -save wrote a snapshot of a broken module", c.name)
		}
	}
}

func TestUserGOFLAGSIgnored(t *testing.T) {
	setup(t)
	dir := copyExample(t, "billing")
	os.Remove(filepath.Join(dir, "go.sum"))
	cmd := exec.Command(toolBin, "-fail")
	cmd.Dir = dir
	cmd.Env = append(goEnv, "GOFLAGS=-mod=mod")
	out, _ := cmd.CombinedOutput()
	if cmd.ProcessState.ExitCode() != 3 {
		t.Errorf("exit %d with GOFLAGS=-mod=mod and no go.sum\n%s", cmd.ProcessState.ExitCode(), out)
	}
	if _, err := os.Stat(filepath.Join(dir, "go.sum")); err == nil {
		t.Error("tooldrag let the go command write go.sum")
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
