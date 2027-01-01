package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var longLine = `return "` + strings.Repeat("x", 170) + `"`

// mutantsTree is a small module of source files that gremlins mutations point
// into. Line numbers below refer to these files.
func mutantsTree(t *testing.T) string {
	t.Helper()
	return writeTree(t, map[string]string{
		// lines: 3-5 A, 7-9 B, 11-13 C
		"a.go": "package demo\n\nfunc A() int {\n\treturn 1\n}\n\nfunc B() int {\n\treturn 2\n}\n\nfunc C() string {\n\t" + longLine + "\n}\n",
		// lines: 3-5 D
		"b.go": "package demo\n\nfunc D() int {\n\treturn 4\n}\n",
		// lines: 3-5 E
		"sub/e.go": "package sub\n\nfunc E() int {\n\treturn 5\n}\n",
	})
}

// chdir switches the working directory for the rest of the test.
func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

type mut struct {
	Type   string `json:"type"`
	Status string `json:"status"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

type mutFile struct {
	FileName  string `json:"file_name"`
	Mutations []mut  `json:"mutations"`
}

// writeGremlins writes a gremlins-style report into dir and returns its path.
func writeGremlins(t *testing.T, dir, module string, elapsed float64, files ...mutFile) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"go_module": module, "files": files, "elapsed_time": elapsed})
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "report.json")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// runMutants calls cmdMutants with stdout captured, returning the raw output.
func runMutants(t *testing.T, args ...string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	runErr := cmdMutants(args)
	os.Stdout = orig
	w.Close()
	return <-done, runErr
}

func decodeReport(t *testing.T, raw string) mutantReport {
	t.Helper()
	var got mutantReport
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("output is not a mutant report: %v\n%s", err, raw)
	}
	return got
}

// fullFixture exercises every status, ties in per-function totals, several
// survivors on one line and files listed out of order.
func fullFixture() []mutFile {
	return []mutFile{
		{FileName: "b.go", Mutations: []mut{
			{"CONDITIONALS_NEGATION", "LIVED", 4, 9},
			{"ARITHMETIC_BASE", "NOT COVERED", 4, 2},
		}},
		{FileName: "a.go", Mutations: []mut{
			{"INCREMENT_DECREMENT", "not_covered", 8, 3},
			{"ARITHMETIC_BASE", "KILLED", 4, 1},
			{"INVERT_NEGATIVES", " lived ", 4, 5},
			{"ARITHMETIC_BASE", "TIMED-OUT", 8, 1},
			{"ARITHMETIC_BASE", "NOT VIABLE", 1, 1},
			{"CONDITIONALS_BOUNDARY", "lived", 4, 6},
			{"ARITHMETIC_BASE", "NOT COVERED", 12, 2},
			{"CONDITIONALS_NEGATION", "LIVED", 8, 4},
			{"ARITHMETIC_BASE", "RUNTIME ERROR", 99, 1},
		}},
	}
}

func fullSurvivors() []survivor {
	const m = "example.com/demo."
	return []survivor{
		{Function: m + "A", File: "a.go", Line: 4, Column: 5, Mutator: "INVERT_NEGATIVES", Status: "LIVED", Source: "return 1"},
		{Function: m + "A", File: "a.go", Line: 4, Column: 6, Mutator: "CONDITIONALS_BOUNDARY", Status: "LIVED", Source: "return 1"},
		{Function: m + "B", File: "a.go", Line: 8, Column: 3, Mutator: "INCREMENT_DECREMENT", Status: "NOT COVERED", Source: "return 2"},
		{Function: m + "B", File: "a.go", Line: 8, Column: 4, Mutator: "CONDITIONALS_NEGATION", Status: "LIVED", Source: "return 2"},
		{Function: m + "C", File: "a.go", Line: 12, Column: 2, Mutator: "ARITHMETIC_BASE", Status: "NOT COVERED", Source: longLine[:157] + "..."},
		{Function: m + "D", File: "b.go", Line: 4, Column: 9, Mutator: "CONDITIONALS_NEGATION", Status: "LIVED", Source: "return 4"},
		{Function: m + "D", File: "b.go", Line: 4, Column: 2, Mutator: "ARITHMETIC_BASE", Status: "NOT COVERED", Source: "return 4"},
	}
}

func TestCmdMutantsReport(t *testing.T) {
	const m = "example.com/demo."
	all := fullSurvivors()
	fullSummary := mutantSummary{Total: 11, Killed: 1, Lived: 4, NotCovered: 3, TimedOut: 1, NotViable: 1, Other: 1,
		Efficacy: 0.33, Coverage: 0.67}
	// ties on 2 survivors are broken by name; C has only 1.
	fullByFunc := []funcSurvivors{
		{Function: m + "A", Lived: 2},
		{Function: m + "B", Lived: 1, NotCovered: 1},
		{Function: m + "D", Lived: 1, NotCovered: 1},
		{Function: m + "C", NotCovered: 1},
	}
	tests := []struct {
		name string
		args []string
		want mutantReport
	}{
		{
			name: "all mutants, default top",
			want: mutantReport{ElapsedSecs: 1.5, Summary: fullSummary, ByFunction: fullByFunc, Survivors: all},
		},
		{
			name: "match restricts every count",
			args: []string{"-match", "demo.B"},
			want: mutantReport{
				Match:       "demo.B",
				ElapsedSecs: 1.5,
				Summary:     mutantSummary{Total: 3, Lived: 1, NotCovered: 1, TimedOut: 1, Efficacy: 0.5, Coverage: 0.67},
				ByFunction:  []funcSurvivors{{Function: m + "B", Lived: 1, NotCovered: 1}},
				Survivors:   all[2:4],
			},
		},
		{
			name: "match catches package scope mutants",
			args: []string{"-match", "<package scope>"},
			want: mutantReport{
				Match:       "<package scope>",
				ElapsedSecs: 1.5,
				Summary:     mutantSummary{Total: 2, NotViable: 1, Other: 1},
				ByFunction:  []funcSurvivors{},
				Survivors:   []survivor{},
			},
		},
		{
			name: "top truncates survivors but not summary or per-function counts",
			args: []string{"-top", "2"},
			want: mutantReport{ElapsedSecs: 1.5, Summary: fullSummary, ByFunction: fullByFunc, Survivors: all[:2], Omitted: 5},
		},
		{
			name: "top equal to survivor count omits nothing",
			args: []string{"-top", "7"},
			want: mutantReport{ElapsedSecs: 1.5, Summary: fullSummary, ByFunction: fullByFunc, Survivors: all},
		},
		{
			name: "top 0 lists every survivor",
			args: []string{"-top", "0"},
			want: mutantReport{ElapsedSecs: 1.5, Summary: fullSummary, ByFunction: fullByFunc, Survivors: all},
		},
		{
			name: "top 1 with match",
			args: []string{"-top", "1", "-match", "demo.D"},
			want: mutantReport{
				Match:       "demo.D",
				ElapsedSecs: 1.5,
				Summary:     mutantSummary{Total: 2, Lived: 1, NotCovered: 1, Efficacy: 0, Coverage: 0.5},
				ByFunction:  []funcSurvivors{{Function: m + "D", Lived: 1, NotCovered: 1}},
				Survivors:   all[5:6],
				Omitted:     1,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chdir(t, mutantsTree(t))
			report := writeGremlins(t, t.TempDir(), "example.com/demo", 1.5, fullFixture()...)
			raw, err := runMutants(t, append([]string{"-report", report}, tt.args...)...)
			if err != nil {
				t.Fatalf("cmdMutants: %v", err)
			}
			if got := decodeReport(t, raw); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("report mismatch\n got: %+v\nwant: %+v", got, tt.want)
			}
		})
	}
}

func TestCmdMutantsByFunctionRanksLivedPlusNotCovered(t *testing.T) {
	chdir(t, mutantsTree(t))
	report := writeGremlins(t, t.TempDir(), "example.com/demo", 0,
		mutFile{FileName: "a.go", Mutations: []mut{
			{"ARITHMETIC_BASE", "LIVED", 8, 1},
			{"ARITHMETIC_BASE", "NOT COVERED", 4, 1},
			{"ARITHMETIC_BASE", "NOT COVERED", 4, 2},
		}})
	raw, err := runMutants(t, "-report", report)
	if err != nil {
		t.Fatal(err)
	}
	want := []funcSurvivors{
		{Function: "example.com/demo.A", NotCovered: 2},
		{Function: "example.com/demo.B", Lived: 1},
	}
	if got := decodeReport(t, raw).ByFunction; !reflect.DeepEqual(got, want) {
		t.Errorf("by_function = %+v, want %+v", got, want)
	}
}

func TestCmdMutantsDefaultTopIs40(t *testing.T) {
	chdir(t, mutantsTree(t))
	var ms []mut
	for i := 0; i < 45; i++ {
		ms = append(ms, mut{"ARITHMETIC_BASE", "LIVED", 4, i})
	}
	report := writeGremlins(t, t.TempDir(), "example.com/demo", 0, mutFile{FileName: "a.go", Mutations: ms})
	raw, err := runMutants(t, "-report", report)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeReport(t, raw)
	if len(got.Survivors) != 40 || got.Omitted != 5 {
		t.Errorf("got %d survivors, %d omitted; want 40 and 5", len(got.Survivors), got.Omitted)
	}
	for i, s := range got.Survivors {
		if s.Column != i {
			t.Fatalf("survivor %d has column %d: same-line survivors must keep report order", i, s.Column)
		}
	}
}

func TestCmdMutantsEmptyReport(t *testing.T) {
	chdir(t, mutantsTree(t))
	report := writeGremlins(t, t.TempDir(), "", 0)
	raw, err := runMutants(t, "-report", report)
	if err != nil {
		t.Fatal(err)
	}
	want := mutantReport{ByFunction: []funcSurvivors{}, Survivors: []survivor{}}
	if got := decodeReport(t, raw); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// Empty lists are written as [] rather than null; optional fields are omitted.
	for _, s := range []string{`"by_function": []`, `"survivors": []`} {
		if !strings.Contains(raw, s) {
			t.Errorf("output missing %s:\n%s", s, raw)
		}
	}
	for _, s := range []string{`"match"`, `"omitted"`, `"elapsed_seconds"`} {
		if strings.Contains(raw, s) {
			t.Errorf("output should omit %s:\n%s", s, raw)
		}
	}
}

func TestCmdMutantsOnlyNotCovered(t *testing.T) {
	chdir(t, mutantsTree(t))
	report := writeGremlins(t, t.TempDir(), "example.com/demo", 0,
		mutFile{FileName: "a.go", Mutations: []mut{{"ARITHMETIC_BASE", "NOT COVERED", 4, 1}}})
	raw, err := runMutants(t, "-report", report)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeReport(t, raw).Summary
	want := mutantSummary{Total: 1, NotCovered: 1}
	if got != want {
		t.Errorf("summary = %+v, want %+v", got, want)
	}
}

func TestCmdMutantsTimeoutsCountAsDetected(t *testing.T) {
	chdir(t, mutantsTree(t))
	report := writeGremlins(t, t.TempDir(), "example.com/demo", 0,
		mutFile{FileName: "a.go", Mutations: []mut{
			{"ARITHMETIC_BASE", "TIMED OUT", 4, 1},
			{"ARITHMETIC_BASE", "TIMED OUT", 4, 2},
			{"ARITHMETIC_BASE", "TIMED OUT", 4, 3},
			{"ARITHMETIC_BASE", "LIVED", 4, 4},
			{"ARITHMETIC_BASE", "NOT COVERED", 4, 5},
			{"ARITHMETIC_BASE", "NOT COVERED", 4, 6},
			{"ARITHMETIC_BASE", "NOT COVERED", 4, 7},
			{"ARITHMETIC_BASE", "NOT COVERED", 4, 8},
		}})
	raw, err := runMutants(t, "-report", report)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeReport(t, raw).Summary
	// efficacy 3/4, coverage 4/8
	want := mutantSummary{Total: 8, Lived: 1, NotCovered: 4, TimedOut: 3, Efficacy: 0.75, Coverage: 0.5}
	if got != want {
		t.Errorf("summary = %+v, want %+v", got, want)
	}
}

func TestCmdMutantsFunctionNaming(t *testing.T) {
	root := mutantsTree(t)
	chdir(t, root)
	tests := []struct {
		name, module, file string
		line               int
		wantFunc, wantFile string
		wantSource         string
	}{
		{"module root file", "example.com/demo", "a.go", 4, "example.com/demo.A", "a.go", "return 1"},
		{"subdirectory file", "example.com/demo", "sub/e.go", 4, "example.com/demo/sub.E", "sub/e.go", "return 5"},
		{"no module uses package name", "", "sub/e.go", 4, "sub.E", "sub/e.go", "return 5"},
		{"absolute path uses package name", "example.com/demo", filepath.Join(root, "b.go"), 4, "demo.D", "b.go", "return 4"},
		{"line outside any function", "example.com/demo", "a.go", 2, "example.com/demo.<package scope>", "a.go", ""},
		{"line past end of file", "example.com/demo", "a.go", 500, "example.com/demo.<package scope>", "a.go", ""},
		{"missing source with module", "example.com/demo", "gone.go", 3, "example.com/demo.<package scope>", "gone.go", ""},
		// current behaviour; possible bug: the id has an empty package prefix.
		{"missing source without module", "", "gone.go", 3, ".<package scope>", "gone.go", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := writeGremlins(t, t.TempDir(), tt.module, 0,
				mutFile{FileName: tt.file, Mutations: []mut{{"ARITHMETIC_BASE", "LIVED", tt.line, 1}}})
			raw, err := runMutants(t, "-report", report)
			if err != nil {
				t.Fatal(err)
			}
			got := decodeReport(t, raw)
			want := []survivor{{Function: tt.wantFunc, File: tt.wantFile, Line: tt.line, Column: 1,
				Mutator: "ARITHMETIC_BASE", Status: "LIVED", Source: tt.wantSource}}
			if !reflect.DeepEqual(got.Survivors, want) {
				t.Errorf("survivors = %+v, want %+v", got.Survivors, want)
			}
		})
	}
}

// The summary must find the report's module even when run from a parent
// directory with no go.mod, as the plugin does from a repository root.
func TestCmdMutantsFindsModuleFromReport(t *testing.T) {
	root := writeTree(t, map[string]string{
		"README":       "not a module\n",
		"other/go.mod": "module example.com/other\n",
		"mod/go.mod":   "module example.com/demo // the module under test\n\ngo 1.21\n",
		// lines: 3-5 A, 7-9 B
		"mod/a.go": "package demo\n\nfunc A() int {\n\treturn 1\n}\n\nfunc B() int {\n\treturn 2\n}\n",
	})
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	report := writeGremlins(t, t.TempDir(), "example.com/demo", 0,
		mutFile{FileName: "a.go", Mutations: []mut{
			{"ARITHMETIC_BASE", "KILLED", 4, 1},
			{"CONDITIONALS_NEGATION", "LIVED", 8, 2},
			{"ARITHMETIC_BASE", "NOT COVERED", 8, 3},
		}})
	tests := []struct {
		name, dir, wantFile string
	}{
		{"from the parent directory", ".", "mod/a.go"},
		{"from the module directory", "mod", "a.go"},
		// Files outside the working directory are reported by absolute path.
		{"from a sibling module", "other", filepath.Join(root, "mod", "a.go")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chdir(t, filepath.Join(root, tt.dir))
			raw, err := runMutants(t, "-report", report, "-match", "demo.B")
			if err != nil {
				t.Fatal(err)
			}
			got := decodeReport(t, raw)
			wantSummary := mutantSummary{Total: 2, Lived: 1, NotCovered: 1, Efficacy: 0, Coverage: 0.5}
			if got.Summary != wantSummary {
				t.Errorf("summary = %+v, want %+v", got.Summary, wantSummary)
			}
			want := []survivor{
				{Function: "example.com/demo.B", File: tt.wantFile, Line: 8, Column: 2, Mutator: "CONDITIONALS_NEGATION", Status: "LIVED", Source: "return 2"},
				{Function: "example.com/demo.B", File: tt.wantFile, Line: 8, Column: 3, Mutator: "ARITHMETIC_BASE", Status: "NOT COVERED", Source: "return 2"},
			}
			if !reflect.DeepEqual(got.Survivors, want) {
				t.Errorf("survivors = %+v, want %+v", got.Survivors, want)
			}
		})
	}
}

func TestCmdMutantsErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		args    []string
		wantMsg string
	}{
		{"no report flag", nil, "mutants needs -report"},
		{"unknown flag", []string{"-nope"}, "flag provided but not defined"},
		{"bad top value", []string{"-report", bad, "-top", "x"}, "invalid value"},
		{"missing report file", []string{"-report", filepath.Join(dir, "missing.json")}, "no such file"},
		{"malformed report", []string{"-report", bad}, "unexpected end of JSON"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := runMutants(t, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.wantMsg) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantMsg)
			}
			if strings.Contains(raw, "{") {
				t.Errorf("no report should be written on error, got:\n%s", raw)
			}
		})
	}
}
