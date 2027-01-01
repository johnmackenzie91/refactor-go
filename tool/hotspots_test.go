package main

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// runHotspots calls cmdHotspots with stdout captured, returning the raw output.
func runHotspots(t *testing.T, args ...string) (string, error) {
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
	var runErr error
	captureStderr(t, func() { runErr = cmdHotspots(args) })
	os.Stdout = orig
	w.Close()
	return <-done, runErr
}

// git runs git in dir with an isolated config; date, if set, is used as both
// author and committer date.
func git(t *testing.T, dir, date string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if date != "" {
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// hotspotsFixture turns analyseFixture into a git repository whose churn is
// known: m.go has one commit from 2000 and three recent ones, n/n.go one
// recent commit, and z/z.go is never committed.
func hotspotsFixture(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	root := analyseFixture(t)
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	writeFile(t, filepath.Join(root, "z", "z.go"), "package z\n\nfunc Z() {}\n")

	git(t, root, "", "init", "-q")
	git(t, root, "", "add", "m.go")
	git(t, root, "2000-01-01T00:00:00Z", "commit", "-q", "-m", "ancient")
	appendTo := func(name, text string) {
		f, err := os.OpenFile(filepath.Join(root, name), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	for i, rev := range []string{"one", "two", "three"} {
		appendTo("m.go", "\n// "+rev+"\n")
		paths := []string{"m.go"}
		if i == 0 {
			paths = append(paths, "n/n.go")
		}
		git(t, root, "", append([]string{"add"}, paths...)...)
		git(t, root, "", "commit", "-q", "-m", rev)
	}
	// A non-Go change must not count towards anything.
	writeFile(t, filepath.Join(root, "notes.txt"), "x\n")
	git(t, root, "", "add", "notes.txt")
	git(t, root, "", "commit", "-q", "-m", "notes")
	return root
}

type hotRow struct {
	ID       string
	Churn    int
	Priority float64
}

func hotRows(t *testing.T, raw string) (*Report, []hotRow) {
	t.Helper()
	var rep Report
	if err := json.Unmarshal([]byte(raw), &rep); err != nil {
		t.Fatalf("output is not a report: %v\n%s", err, raw)
	}
	var rows []hotRow
	for _, f := range rep.Functions {
		if f.Churn == nil || f.Priority == nil {
			t.Fatalf("%s: churn/priority missing: %+v", f.ID, f)
		}
		rows = append(rows, hotRow{f.ID, *f.Churn, *f.Priority})
	}
	return &rep, rows
}

func TestCmdHotspotsWeightsByChurn(t *testing.T) {
	hotspotsFixture(t)

	tests := []struct {
		name string
		args []string
		want []hotRow
	}{
		{
			// Default window (6 months) skips the commit from 2000: m.go has
			// churn 3 (weight log2(4) = 2), n.go 1 (weight 1), z.go 0.
			// Equal priorities keep analyse's order (Also before T.Method).
			name: "default window",
			want: []hotRow{
				{"example.com/m/n.N", 1, 6},
				{"example.com/m.Half", 3, 4.3},
				{"example.com/m.Also", 3, 4},
				{"example.com/m.T.Method", 3, 4},
				{"example.com/m.Empty", 3, 2},
				{"example.com/m/z.Z", 0, 0},
			},
		},
		{
			// A wider window includes it: churn 4, weight log2(5), rounded.
			name: "custom since",
			args: []string{"-since", "40 years ago"},
			want: []hotRow{
				{"example.com/m/n.N", 1, 6},
				{"example.com/m.Half", 4, 4.99},
				{"example.com/m.Also", 4, 4.64},
				{"example.com/m.T.Method", 4, 4.64},
				{"example.com/m.Empty", 4, 2.32},
				{"example.com/m/z.Z", 0, 0},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"-coverprofile", "cover.out", "-top", "0"}, tt.args...)
			raw, err := runHotspots(t, args...)
			if err != nil {
				t.Fatal(err)
			}
			rep, rows := hotRows(t, raw)
			if !reflect.DeepEqual(rows, tt.want) {
				t.Errorf("rows\n got: %+v\nwant: %+v", rows, tt.want)
			}
			if !reflect.DeepEqual(rep.Patterns, []string{"./..."}) {
				t.Errorf("Patterns = %v", rep.Patterns)
			}
		})
	}
}

func TestCmdHotspotsCommonFlags(t *testing.T) {
	root := hotspotsFixture(t)

	t.Run("patterns, match, top, threshold and out", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "full.json")
		raw, err := runHotspots(t, "-coverprofile", "cover.out", "-threshold", "3",
			"-match", "example.com/m.", "-top", "2", "-out", out, ".")
		if err != nil {
			t.Fatal(err)
		}
		rep, rows := hotRows(t, raw)
		want := []hotRow{{"example.com/m.Half", 3, 4.3}, {"example.com/m.Also", 3, 4}}
		if !reflect.DeepEqual(rows, want) {
			t.Errorf("rows = %+v, want %+v", rows, want)
		}
		if rep.Omitted != 2 || rep.Threshold != 3 || rep.Match != "example.com/m." {
			t.Errorf("Omitted=%d Threshold=%v Match=%q", rep.Omitted, rep.Threshold, rep.Match)
		}
		if !reflect.DeepEqual(rep.Patterns, []string{"."}) {
			t.Errorf("Patterns = %v", rep.Patterns)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		full, fullRows := hotRows(t, string(b))
		if len(fullRows) != 4 || full.Match != "" || full.Omitted != 0 {
			t.Errorf("-out must hold the unfiltered report, got %+v", fullRows)
		}
	})

	t.Run("text format shows churn columns", func(t *testing.T) {
		raw, err := runHotspots(t, "-coverprofile", "cover.out", "-format", "text", "-top", "1")
		if err != nil {
			t.Fatal(err)
		}
		want := "functions=6 over_threshold(30)=0 max_crap=6.0 statement_coverage=89%\n\n" +
			"PRIORITY  CRAP  CHURN  CYC  COG  COV  LOCATION  FUNCTION\n" +
			"6.0       6.0   1      2    1    n/a  n/n.go:3  example.com/m/n.N\n" +
			"\n(5 more not shown)\n"
		if raw != want {
			t.Errorf("got\n%s\nwant\n%s", raw, want)
		}
	})

	t.Run("does not depend on the working directory", func(t *testing.T) {
		chdir(t, filepath.Join(root, "n"))
		raw, err := runHotspots(t, "-coverprofile", filepath.Join(root, "cover.out"), "-top", "1", "./")
		if err != nil {
			t.Fatal(err)
		}
		if _, rows := hotRows(t, raw); !reflect.DeepEqual(rows, []hotRow{{"example.com/m/n.N", 1, 6}}) {
			t.Errorf("rows = %+v", rows)
		}
	})
}

func TestCmdHotspotsErrors(t *testing.T) {
	t.Run("bad flag", func(t *testing.T) {
		if _, err := runHotspots(t, "-nope"); err == nil || !strings.Contains(err.Error(), "-nope") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("analyse fails", func(t *testing.T) {
		hotspotsFixture(t)
		out, err := runHotspots(t, "-coverprofile", "missing.out")
		if err == nil || !os.IsNotExist(err) || out != "" {
			t.Fatalf("got out=%q err=%v", out, err)
		}
	})
	t.Run("git log fails outside a repository", func(t *testing.T) {
		root := analyseFixture(t)
		t.Setenv("CLAUDE_PROJECT_DIR", root)
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
		out, err := runHotspots(t, "-coverprofile", "cover.out")
		if err == nil || !strings.HasPrefix(err.Error(), "git log: ") || !strings.Contains(err.Error(), "not a git repository") || out != "" {
			t.Fatalf("got out=%q err=%v", out, err)
		}
	})
}
