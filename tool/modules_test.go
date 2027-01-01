package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeTree creates files (path -> content) under a fresh temp dir and
// returns its symlink-free path, so it compares equal to what go reports.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestModulePath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, gomod, want string
	}{
		{"plain", "module example.com/a\n\ngo 1.21\n", "example.com/a"},
		{"quoted", "module \"example.com/b\"\n", "example.com/b"},
		{"trailing comment", "module example.com/c // deprecated\n", "example.com/c"},
		{"tab separated, after comments", "// header\n\nmodule\texample.com/d\n", "example.com/d"},
		{"no module line", "go 1.21\n", ""},
		{"word starting with module is not a directive", "modules x\n", ""},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := writeTree(t, map[string]string{"go.mod": tt.gomod})
			if got := modulePath(dir); got != tt.want {
				t.Errorf("modulePath = %q, want %q", got, tt.want)
			}
		})
	}
	t.Run("missing go.mod", func(t *testing.T) {
		t.Parallel()
		if got := modulePath(t.TempDir()); got != "" {
			t.Errorf("modulePath = %q, want empty", got)
		}
	})
}

func TestModuleRootOf(t *testing.T) {
	t.Parallel()
	root := writeTree(t, map[string]string{
		"svc/go.mod":          "module svc\n",
		"svc/internal/x/x.go": "package x\n",
		"loose/y.go":          "package y\n",
	})
	tests := []struct {
		name, dir, stop, want string
	}{
		{"module dir itself", "svc", "", "svc"},
		{"nested package", "svc/internal/x", "", "svc"},
		{"no module before stop", "loose", ".", ""},
		{"stop below module", "svc/internal/x", "svc/internal", ""},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stop := string(filepath.Separator)
			if tt.stop != "" {
				stop = filepath.Join(root, tt.stop)
			}
			got := moduleRootOf(filepath.Join(root, tt.dir), stop)
			want := ""
			if tt.want != "" {
				want = filepath.Join(root, tt.want)
			}
			if got != want {
				t.Errorf("moduleRootOf(%s) = %q, want %q", tt.dir, got, want)
			}
		})
	}
}

func TestGroupPatterns(t *testing.T) {
	t.Parallel()
	root := writeTree(t, map[string]string{
		"tool/go.mod":               "module tool\n",
		"tool/sub/s.go":             "package sub\n",
		"svc/go.mod":                "module svc\n",
		"vendor/v/go.mod":           "module v\n",
		".hidden/go.mod":            "module h\n",
		"svc/testdata/fake/go.mod":  "module fake\n",
		"svc/nested/deeper/go.mod":  "module deeper\n",
		"svc/nested/deeper/d/d.go":  "package d\n",
		"loose/not_a_module/x.go":   "package x\n",
		"tool/internal/thing/th.go": "package thing\n",
	})
	j := func(p string) string { return filepath.Join(root, p) }
	tests := []struct {
		name     string
		patterns []string
		want     []modRun
	}{
		{"package dir", []string{"./tool"}, []modRun{{j("tool"), []string{"."}}}},
		{"recursive", []string{"./tool/..."}, []modRun{{j("tool"), []string{"./..."}}}},
		{"sub package", []string{"./tool/sub"}, []modRun{{j("tool"), []string{"./sub"}}}},
		{"merged per module", []string{"./tool/sub", "./tool/internal/...", "./tool/sub"},
			[]modRun{{j("tool"), []string{"./sub", "./internal/..."}}}},
		{"root without go.mod expands to modules", []string{"./..."}, []modRun{
			{j("svc"), []string{"./..."}},
			{j("svc/nested/deeper"), []string{"./..."}},
			{j("tool"), []string{"./..."}},
		}},
		{"nested module wins", []string{"./svc/nested/deeper/d"}, []modRun{{j("svc/nested/deeper"), []string{"./d"}}}},
		{"import path stays at root", []string{"example.com/x"}, []modRun{{root, []string{"example.com/x"}}}},
		{"no module anywhere", []string{"./loose/not_a_module"}, []modRun{{root, []string{"./loose/not_a_module"}}}},
		{"absolute pattern", []string{j("tool") + "/..."}, []modRun{{j("tool"), []string{"./..."}}}},
		{"bare ellipsis behaves like ./...", []string{"..."}, []modRun{
			{j("svc"), []string{"./..."}},
			{j("svc/nested/deeper"), []string{"./..."}},
			{j("tool"), []string{"./..."}},
		}},
		{"recursive with no module below stays at root", []string{"./loose/..."}, []modRun{{root, []string{"./loose/..."}}}},
		{"root fallbacks merge with import paths", []string{"example.com/x", "./loose/not_a_module", "example.com/x", "./tool"}, []modRun{
			{root, []string{"example.com/x", "./loose/not_a_module"}},
			{j("tool"), []string{"."}},
		}},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := groupPatterns(root, tt.patterns)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("groupPatterns(%v)\n got  %v\n want %v", tt.patterns, got, tt.want)
			}
		})
	}
}

func TestModulePattern(t *testing.T) {
	t.Parallel()
	tests := []struct {
		base      string
		recursive bool
		want      string
	}{
		{"/m", false, "."},
		{"/m", true, "./..."},
		{"/m/a/b", false, "./a/b"},
		{"/m/a", true, "./a/..."},
	}
	for _, tt := range tests {
		if got := modulePattern("/m", tt.base, tt.recursive); got != tt.want {
			t.Errorf("modulePattern(/m, %s, %v) = %q, want %q", tt.base, tt.recursive, got, tt.want)
		}
	}
}

// goRepo builds a repo whose go.mod lives in a/, not at the root: the layout
// that used to break the hooks.
func goRepo(t *testing.T, test string) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not on PATH")
	}
	root := writeTree(t, map[string]string{
		"a/go.mod":      "module example.com/a\n\ngo 1.21\n",
		"a/p/p.go":      "package p\n\nfunc One() int { return 1 }\n",
		"a/p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n" + test + "\n}\n",
		"b/go.mod":      "module example.com/b\n\ngo 1.21\n",
		"b/q/q.go":      "package q\n",
	})
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "-mod=mod")
	return root
}

func TestTestPackagesNestedModules(t *testing.T) {
	goRepo(t, "if One() != 1 { t.Fatal(\"bad\") }")
	if out, failed := testPackages(Config{}, []string{"./..."}); failed {
		t.Fatalf("expected passing tests across modules, got:\n%s", out)
	}
	if out, failed := testPackages(Config{}, []string{"./a/p"}); failed {
		t.Fatalf("expected ./a/p to pass from a root without go.mod, got:\n%s", out)
	}
}

func TestTestPackagesReportsFailingModule(t *testing.T) {
	goRepo(t, "t.Fatal(\"boom\")")
	out, failed := testPackages(Config{}, []string{"./..."})
	if !failed || !strings.Contains(out, "in a:") || !strings.Contains(out, "boom") {
		t.Fatalf("expected failure attributed to module a, got failed=%v:\n%s", failed, out)
	}
}

func TestBuildAfterEditUsesEnclosingModule(t *testing.T) {
	root := goRepo(t, "")
	if what, out, failed := buildAfterEdit(context.Background(), Config{}, filepath.Join(root, "a", "p")); failed {
		t.Fatalf("%s failed:\n%s", what, out)
	}
	if fileExists(filepath.Join(root, "a", "a")) || fileExists(filepath.Join(root, "a", "p", "p")) {
		t.Error("build must not write binaries into the repo")
	}
	if err := os.WriteFile(filepath.Join(root, "a", "p", "broken.go"), []byte("package p\n\nvar _ = undefined\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	what, _, failed := buildAfterEdit(context.Background(), Config{}, filepath.Join(root, "a", "p"))
	if !failed || what != "go build ./... in a" {
		t.Fatalf("expected build failure in a, got failed=%v what=%q", failed, what)
	}
}

func TestConfiguredCommandsOverride(t *testing.T) {
	goRepo(t, "")
	what, _, failed := buildAfterEdit(context.Background(), Config{Build: "exit 3"}, ".")
	if !failed || what != "exit 3" {
		t.Errorf("configured build: failed=%v what=%q", failed, what)
	}
	if out, failed := testPackages(Config{Test: "echo custom; exit 1"}, []string{"./..."}); !failed || !strings.Contains(out, "custom") {
		t.Errorf("configured test: failed=%v out=%q", failed, out)
	}
	if _, failed := testPackages(Config{Test: "true"}, []string{"./does-not-exist"}); failed {
		t.Error("configured test command should replace go test entirely")
	}
}

func TestAnalyseAcrossNestedModules(t *testing.T) {
	root := goRepo(t, "if One() != 1 { t.Fatal(\"bad\") }")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	rep, err := analyse([]string{"./..."}, "", 30)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, f := range rep.Functions {
		if f.ID == "example.com/a/p.One" {
			found = true
			if f.NoCoverageData || f.Coverage != 1 {
				t.Errorf("One should be fully covered, got %+v", f)
			}
			if f.File != "a/p/p.go" {
				t.Errorf("file should be relative to the cwd, got %q", f.File)
			}
		}
	}
	if !found {
		t.Fatalf("example.com/a/p.One missing from report: %+v", rep.Functions)
	}

	if err := os.WriteFile(filepath.Join(root, "a", "p", "p_test.go"), []byte("package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) { t.Fatal(\"boom\") }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := analyse([]string{"./..."}, "", 30); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected a failing suite to stop analysis, got %v", err)
	}
}

// A module that is a single main package is where `go build ./...` would
// write a binary; the hook must discard it.
func TestBuildAfterEditLeavesNoBinary(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not on PATH")
	}
	root := writeTree(t, map[string]string{
		"cmd/go.mod":  "module example.com/cli\n\ngo 1.21\n",
		"cmd/main.go": "package main\n\nfunc main() {}\n",
	})
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	t.Setenv("GOWORK", "off")
	if what, out, failed := buildAfterEdit(context.Background(), Config{}, filepath.Join(root, "cmd")); failed {
		t.Fatalf("%s failed:\n%s", what, out)
	}
	if fileExists(filepath.Join(root, "cmd", "cli")) {
		t.Error("build wrote a binary into the repository")
	}
}
