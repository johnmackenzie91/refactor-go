package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runState calls cmdState with stdout captured, returning the raw output.
func runState(t *testing.T, args ...string) (string, error) {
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
	runErr := cmdState(args)
	os.Stdout = orig
	w.Close()
	return <-done, runErr
}

func mustState(t *testing.T) *State {
	t.Helper()
	st, ok := loadState()
	if !ok {
		t.Fatal("expected an active session")
	}
	return st
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCmdStateErrors(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T, root string)
		args    []string
		wantErr string
	}{
		{"no subcommand", nil, nil, "state needs a subcommand"},
		{"unknown subcommand", nil, []string{"bogus"}, `unknown state subcommand "bogus"`},
		{"start bad flag", nil, []string{"start", "-nope"}, "flag provided but not defined"},
		{"start missing target", nil, []string{"start"}, "state start needs -target"},
		{"start invalid config", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, configFile), `{"unknown": 1}`)
		}, []string{"start", "-target", "pkg.F"}, "invalid config"},
		{"start already active", func(t *testing.T, root string) {
			if err := saveState(&State{Target: "old.F", Phase: phaseRefactor}); err != nil {
				t.Fatal(err)
			}
		}, []string{"start", "-target", "pkg.F"}, `a session for "old.F" is already active (phase refactor)`},
		{"start save fails", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, ".refactor"), "not a dir")
		}, []string{"start", "-target", "pkg.F"}, "not a directory"},
		{"phase missing arg", nil, []string{"phase"}, "usage: state phase safety-net|refactor"},
		{"phase too many args", nil, []string{"phase", phaseRefactor, "x"}, "usage: state phase"},
		{"phase unknown value", nil, []string{"phase", "done"}, "usage: state phase"},
		{"phase no session", nil, []string{"phase", phaseRefactor}, "no active refactor session"},
		{"phase save fails", func(t *testing.T, root string) {
			if os.Geteuid() == 0 {
				t.Skip("root ignores file permissions, so a read-only state file cannot make saveState fail")
			}
			if err := saveState(&State{Target: "pkg.F", Phase: phaseSafetyNet}); err != nil {
				t.Fatal(err)
			}
			// A read-only state file lets loadState succeed but saveState fail.
			if err := os.Chmod(filepath.Join(root, ".refactor", "state.json"), 0o444); err != nil {
				t.Fatal(err)
			}
		}, []string{"phase", phaseRefactor}, "permission denied"},
		{"end remove fails", func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, ".refactor", "state.json", "child"), "x")
		}, []string{"end"}, "state.json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := projectRoot(t)
			if tt.setup != nil {
				tt.setup(t, root)
			}
			out, err := runState(t, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
			}
			if out != "" {
				t.Errorf("unexpected stdout on error: %q", out)
			}
		})
	}
}

func TestCmdStateLifecycle(t *testing.T) {
	root := projectRoot(t)
	statePath := filepath.Join(root, ".refactor", "state.json")

	out, err := runState(t, "show")
	if err != nil || out != "no active refactor session\n" {
		t.Fatalf("show before start = %q, %v", out, err)
	}

	out, err = runState(t, "start", "-target", "pkg.F", "-packages", "./a/..., ./b")
	if err != nil {
		t.Fatal(err)
	}
	want := "refactor session started for pkg.F in phase safety-net (state: " + statePath + ")\n"
	if out != want {
		t.Errorf("start output = %q, want %q", out, want)
	}
	st := mustState(t)
	if st.Target != "pkg.F" || st.Phase != phaseSafetyNet || st.Started == "" || st.Updated == "" {
		t.Errorf("state after start = %+v", st)
	}
	if strings.Join(st.Packages, "|") != "./a/...|./b" {
		t.Errorf("packages = %q", st.Packages)
	}
	if b, err := os.ReadFile(filepath.Join(root, ".refactor", ".gitignore")); err != nil || string(b) != "*\n" {
		t.Errorf(".gitignore = %q, %v", b, err)
	}

	out, err = runState(t, "phase", phaseRefactor)
	if err != nil || out != "phase is now refactor\n" {
		t.Fatalf("phase = %q, %v", out, err)
	}
	if got := mustState(t); got.Phase != phaseRefactor || got.Started != st.Started {
		t.Errorf("state after phase = %+v", got)
	}

	out, err = runState(t, "show")
	if err != nil {
		t.Fatal(err)
	}
	var shown State
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatalf("show output is not state JSON: %v\n%s", err, out)
	}
	if shown.Target != "pkg.F" || shown.Phase != phaseRefactor {
		t.Errorf("shown = %+v", shown)
	}

	for i := 0; i < 2; i++ { // ending twice is fine
		out, err = runState(t, "end")
		want := "refactor session ended; reports remain in " + filepath.Join(root, ".refactor") + "\n"
		if err != nil || out != want {
			t.Fatalf("end #%d = %q, %v", i+1, out, err)
		}
	}
	if _, ok := loadState(); ok {
		t.Error("session still active after end")
	}
}

func TestCmdStateStartDefaultPackages(t *testing.T) {
	projectRoot(t)
	if _, err := runState(t, "start", "-target", "pkg"); err != nil {
		t.Fatal(err)
	}
	if got := mustState(t).Packages; len(got) != 1 || got[0] != "./..." {
		t.Errorf("default packages = %q", got)
	}
}
