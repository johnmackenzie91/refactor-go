package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fn is a compact constructor for report fixtures.
func fn(id string, crap float64) FuncMetric {
	return FuncMetric{ID: id, File: id + ".go", Line: 7, CRAP: crap}
}

// writeReport writes a crap -out style report into dir. The stored summary is
// deliberately bogus: compare must recompute it from the functions.
func writeReport(t *testing.T, dir, name string, threshold float64, fns ...FuncMetric) string {
	t.Helper()
	r := Report{Threshold: threshold, Summary: Summary{Functions: -1, MaxCRAP: -1}, Functions: fns}
	p := filepath.Join(dir, name)
	if err := writeJSONFile(p, r); err != nil {
		t.Fatal(err)
	}
	return p
}

// runCompare calls cmdCompare with stdout captured, returning the raw output.
func runCompare(t *testing.T, args ...string) (string, error) {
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
	runErr := cmdCompare(args)
	os.Stdout = orig
	w.Close()
	return <-done, runErr
}

// compareReports writes both reports and runs compare on them.
func compareReports(t *testing.T, extra []string, threshold float64, before, after []FuncMetric) (comparison, string) {
	t.Helper()
	dir := t.TempDir()
	b := writeReport(t, dir, "before.json", threshold, before...)
	a := writeReport(t, dir, "after.json", threshold, after...)
	raw, err := runCompare(t, append([]string{"-before", b, "-after", a}, extra...)...)
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	var got comparison
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("output is not a comparison: %v\n%s", err, raw)
	}
	return got, raw
}

func TestCmdCompareErrors(t *testing.T) {
	dir := t.TempDir()
	good := writeReport(t, dir, "good.json", 30, fn("a", 1))
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.json")

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown flag", []string{"-nope"}, "flag provided but not defined"},
		{"no flags", nil, "compare needs -before and -after"},
		{"missing after", []string{"-before", good}, "compare needs -before and -after"},
		{"missing before", []string{"-after", good}, "compare needs -before and -after"},
		{"before unreadable", []string{"-before", missing, "-after", good}, "missing.json"},
		{"after unreadable", []string{"-before", good, "-after", missing}, "missing.json"},
		{"before invalid", []string{"-before", bad, "-after", good}, "invalid character"},
		{"after invalid", []string{"-before", good, "-after", bad}, "invalid character"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runCompare(t, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
			if out != "" {
				t.Errorf("wrote output on error: %q", out)
			}
		})
	}
}

func TestCmdCompareClassifiesChanges(t *testing.T) {
	dir := t.TempDir()
	same := fn("p.same", 10)
	same.Statements, same.Covered = 10, 5
	sameAfter := same
	sameAfter.Covered = 8
	before := []FuncMetric{
		same, fn("p.up", 10), fn("p.down", 40),
		fn("p.tinyUp", 10), fn("p.tinyDown", 10), fn("p.gone", 50),
	}
	after := []FuncMetric{
		sameAfter, fn("p.up", 15), fn("p.down", 20),
		fn("p.tinyUp", 10.01), fn("p.tinyDown", 9.99),
		fn("p.newLow", 5), fn("p.newRisky", 31), fn("p.atThreshold", 30),
	}
	// The threshold comes from the after report only; the before summary
	// uses its own report's threshold.
	b := writeReport(t, dir, "before.json", 99, before...)
	a := writeReport(t, dir, "after.json", 30, after...)
	raw, err := runCompare(t, "-before", b, "-after", a)
	if err != nil {
		t.Fatal(err)
	}
	var got comparison
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}

	change := func(id string, before, after, delta float64) crapChange {
		return crapChange{ID: id, File: id + ".go", Line: 7, Before: before, After: after, Delta: delta}
	}
	want := comparison{
		Before: Summary{Functions: 6, OverThreshold: 0, MaxCRAP: 50, TotalCRAP: 130, Coverage: 0.5},
		After:  Summary{Functions: 8, OverThreshold: 1, MaxCRAP: 31, TotalCRAP: 131, Coverage: 0.8},
		Delta:  Summary{Functions: 2, OverThreshold: 1, MaxCRAP: -19, TotalCRAP: 1, Coverage: 0.3},
		// Over-threshold count rose (0 -> 1, measured against different
		// thresholds) and there is a new risky function.
		Verdict: "worse: risk went up (max CRAP or functions over threshold increased)",
		// Changes of exactly ±0.01 are treated as noise.
		Regressions: []crapChange{change("p.up", 10, 15, 5)},
		Improved:    []crapChange{change("p.down", 40, 20, -20)},
		// Above the threshold is risky; equal to it is not.
		NewRisky: []crapChange{change("p.newRisky", 0, 31, 31)},
		Added: []crapChange{
			change("p.newRisky", 0, 31, 31),
			change("p.atThreshold", 0, 30, 30),
			change("p.newLow", 0, 5, 5),
		},
		// Removed entries carry no file or line.
		Removed: []crapChange{{ID: "p.gone", Before: 50, Delta: -50}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("comparison mismatch\n got: %+v\nwant: %+v", got, want)
	}
}

func TestCmdCompareMatch(t *testing.T) {
	got, _ := compareReports(t, []string{"-match", "keep."}, 30,
		[]FuncMetric{fn("keep.a", 10), fn("drop.b", 10), fn("drop.gone", 99)},
		[]FuncMetric{fn("keep.a", 20), fn("drop.b", 50), fn("drop.new", 99)},
	)
	if got.Before.Functions != 1 || got.After.Functions != 1 || got.Before.MaxCRAP != 10 || got.After.MaxCRAP != 20 {
		t.Errorf("summaries not filtered: before %+v after %+v", got.Before, got.After)
	}
	if len(got.Regressions) != 1 || got.Regressions[0].ID != "keep.a" {
		t.Errorf("regressions = %+v, want only keep.a", got.Regressions)
	}
	if len(got.Added)+len(got.Removed)+len(got.NewRisky) != 0 {
		t.Errorf("unmatched functions leaked: added %v removed %v risky %v", got.Added, got.Removed, got.NewRisky)
	}
}

func ids(cs []crapChange) []string {
	out := []string{}
	for _, c := range cs {
		out = append(out, c.ID)
	}
	return out
}

func TestCmdCompareSortsAndTruncates(t *testing.T) {
	before := []FuncMetric{
		fn("r1", 10), fn("r2", 10), fn("r3", 10), // regress by 1, 3, 2
		fn("i1", 50), fn("i2", 50), fn("i3", 50), // improve by 10, 30, 20
		fn("g1", 5), fn("g2", 15), fn("g3", 10), // removed
	}
	after := []FuncMetric{
		fn("r1", 11), fn("r2", 13), fn("r3", 12),
		fn("i1", 40), fn("i2", 20), fn("i3", 30),
		fn("n1", 31), fn("n2", 33), fn("n3", 32), // added and risky
	}
	got, _ := compareReports(t, []string{"-top", "2"}, 30, before, after)
	checks := []struct {
		name      string
		got, want []string
	}{
		{"regressions: largest increase first", ids(got.Regressions), []string{"r2", "r3"}},
		{"improved: largest decrease first", ids(got.Improved), []string{"i2", "i3"}},
		{"added: highest CRAP first", ids(got.Added), []string{"n2", "n3"}},
		{"new risky: highest CRAP first", ids(got.NewRisky), []string{"n2", "n3"}},
		{"removed: highest former CRAP first", ids(got.Removed), []string{"g2", "g3"}},
	}
	for _, c := range checks {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestCmdCompareDefaultTop(t *testing.T) {
	var before, after []FuncMetric
	for i := 0; i < 16; i++ {
		id := fmt.Sprintf("f%02d", i)
		before = append(before, fn(id, 1))
		after = append(after, fn(id, float64(2+i)))
	}
	got, _ := compareReports(t, nil, 30, before, after)
	if len(got.Regressions) != 15 {
		t.Fatalf("got %d regressions, want the default cap of 15", len(got.Regressions))
	}
	if got.Regressions[0].ID != "f15" || got.Regressions[14].ID != "f01" {
		t.Errorf("kept %v, want f15..f01", ids(got.Regressions))
	}
}

func TestCmdCompareVerdict(t *testing.T) {
	const (
		worse     = "worse: risk went up (max CRAP or functions over threshold increased)"
		better    = "better: peak risk went down"
		unchanged = "unchanged peak risk"
	)
	tests := []struct {
		name          string
		before, after []FuncMetric
		want          string
	}{
		{"max up", []FuncMetric{fn("a", 10)}, []FuncMetric{fn("a", 20)}, worse},
		{"over threshold up, same max",
			[]FuncMetric{fn("a", 40), fn("b", 10)}, []FuncMetric{fn("a", 40), fn("b", 35)}, worse},
		{"new risky function, same max and count",
			[]FuncMetric{fn("a", 50), fn("b", 40)}, []FuncMetric{fn("a", 50), fn("c", 40)}, worse},
		{"max up wins over count down",
			[]FuncMetric{fn("a", 40), fn("b", 35)}, []FuncMetric{fn("a", 45), fn("b", 10)}, worse},
		{"max down", []FuncMetric{fn("a", 20)}, []FuncMetric{fn("a", 10)}, better},
		{"over threshold down, same max",
			[]FuncMetric{fn("a", 40), fn("b", 35)}, []FuncMetric{fn("a", 40), fn("b", 10)}, better},
		{"lower functions improve only", []FuncMetric{fn("a", 40), fn("b", 20)}, []FuncMetric{fn("a", 40), fn("b", 5)}, unchanged},
		{"identical", []FuncMetric{fn("a", 40)}, []FuncMetric{fn("a", 40)}, unchanged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := compareReports(t, nil, 30, tt.before, tt.after)
			if got.Verdict != tt.want {
				t.Errorf("verdict = %q, want %q", got.Verdict, tt.want)
			}
		})
	}
}

func TestCmdCompareEmptyListsAreArrays(t *testing.T) {
	_, raw := compareReports(t, nil, 30, []FuncMetric{fn("a", 1)}, []FuncMetric{fn("a", 1)})
	for _, key := range []string{"regressions", "new_over_threshold", "improved", "added", "removed"} {
		if !strings.Contains(raw, fmt.Sprintf("%q: []", key)) {
			t.Errorf("%s is not an empty JSON array in:\n%s", key, raw)
		}
	}
}
