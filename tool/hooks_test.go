package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runHook calls cmdHook with stdin fed from the given string and stderr
// captured, returning the exit code and what was written to stderr.
func runHook(t *testing.T, stdin string, args ...string) (int, string) {
	t.Helper()
	in := filepath.Join(t.TempDir(), "stdin.json")
	if err := os.WriteFile(in, []byte(stdin), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	origIn, origErr := os.Stdin, os.Stderr
	os.Stdin, os.Stderr = f, w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	code := cmdHook(args)
	os.Stdin, os.Stderr = origIn, origErr
	w.Close()
	return code, <-done
}

// activeSession makes a temp dir the project dir and starts a session in phase.
func activeSession(t *testing.T, phase string) string {
	t.Helper()
	root := projectRoot(t)
	if err := saveState(&State{Target: "pkg.F", Packages: []string{"./..."}, Phase: phase}); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCmdHookArgsAndInertCases(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		stdin      string
		want       int
		wantStderr string
	}{
		{"no args", nil, `{}`, 1, "usage: hook pre-edit|post-edit|stop"},
		{"too many args", []string{"pre-edit", "extra"}, `{}`, 1, "usage: hook pre-edit|post-edit|stop"},
		{"no session, pre-edit", []string{"pre-edit"}, `{"tool_input":{"file_path":"/x/a.go"}}`, hookOK, ""},
		{"no session, unknown hook", []string{"bogus"}, `{}`, hookOK, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			projectRoot(t) // no state.json: no active session
			code, stderr := runHook(t, tt.stdin, tt.args...)
			if code != tt.want {
				t.Errorf("exit code = %d, want %d (stderr: %s)", code, tt.want, stderr)
			}
			if tt.wantStderr == "" && stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
			if !strings.Contains(stderr, tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tt.wantStderr)
			}
		})
	}
}

func TestCmdHookActiveSession(t *testing.T) {
	t.Run("invalid JSON on stdin is ignored", func(t *testing.T) {
		activeSession(t, phaseSafetyNet)
		code, stderr := runHook(t, `not json`, "pre-edit")
		if code != hookOK || stderr != "" {
			t.Errorf("got (%d, %q), want (%d, \"\")", code, stderr, hookOK)
		}
	})

	t.Run("unknown hook name", func(t *testing.T) {
		activeSession(t, phaseSafetyNet)
		code, stderr := runHook(t, `{}`, "bogus")
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if want := `unknown hook "bogus"`; !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", stderr, want)
		}
	})

	t.Run("pre-edit resolves a relative path against cwd", func(t *testing.T) {
		root := activeSession(t, phaseSafetyNet)
		code, stderr := runHook(t, `{"cwd":"`+root+`","tool_input":{"file_path":"a.go"}}`, "pre-edit")
		if code != hookBlock {
			t.Errorf("exit code = %d, want %d (stderr: %s)", code, hookBlock, stderr)
		}
		if want := "blocked edit to " + filepath.Join(root, "a.go") + "."; !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", stderr, want)
		}
	})

	t.Run("pre-edit keeps an absolute path as is", func(t *testing.T) {
		root := activeSession(t, phaseSafetyNet)
		file := filepath.Join(root, "a.go")
		code, stderr := runHook(t, `{"cwd":"`+t.TempDir()+`","tool_input":{"file_path":"`+file+`"}}`, "pre-edit")
		if code != hookBlock {
			t.Errorf("exit code = %d, want %d (stderr: %s)", code, hookBlock, stderr)
		}
		if want := "blocked edit to " + file + "."; !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", stderr, want)
		}
	})

	t.Run("pre-edit with no file path is allowed", func(t *testing.T) {
		root := activeSession(t, phaseSafetyNet)
		code, stderr := runHook(t, `{"cwd":"`+root+`"}`, "pre-edit")
		if code != hookOK || stderr != "" {
			t.Errorf("got (%d, %q), want (%d, \"\")", code, stderr, hookOK)
		}
	})

	t.Run("post-edit runs the package tests", func(t *testing.T) {
		root := activeSession(t, phaseSafetyNet)
		writeFile(t, filepath.Join(root, "go.mod"), "module example.com/broken\n")
		writeFile(t, filepath.Join(root, "a.go"), "package broken\n\nfunc (\n")
		file := filepath.Join(root, "a_test.go") // a test edit: pre-edit would allow it
		code, stderr := runHook(t, `{"cwd":"`+root+`","tool_input":{"file_path":"`+file+`"}}`, "post-edit")
		if code != hookBlock {
			t.Errorf("exit code = %d, want %d (stderr: %s)", code, hookBlock, stderr)
		}
		if want := "fail after editing a_test.go"; !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", stderr, want)
		}
	})

	t.Run("stop runs the session tests", func(t *testing.T) {
		root := activeSession(t, phaseSafetyNet)
		writeFile(t, filepath.Join(root, configFile), `{"test":"echo boom; exit 1"}`)
		code, stderr := runHook(t, `{"cwd":"`+root+`"}`, "stop")
		if code != hookBlock {
			t.Errorf("exit code = %d, want %d (stderr: %s)", code, hookBlock, stderr)
		}
		if want := "tests fail in ./..."; !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", stderr, want)
		}
	})

	t.Run("stop honours stop_hook_active", func(t *testing.T) {
		root := activeSession(t, phaseSafetyNet)
		writeFile(t, filepath.Join(root, configFile), `{"test":"exit 1"}`)
		code, stderr := runHook(t, `{"cwd":"`+root+`","stop_hook_active":true}`, "stop")
		if code != hookOK || stderr != "" {
			t.Errorf("got (%d, %q), want (%d, \"\")", code, stderr, hookOK)
		}
	})
}

// projectRoot creates a resolved temp dir and makes it the project dir.
func projectRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_PROJECT_DIR", root)
	return root
}

func TestInProject(t *testing.T) {
	root := projectRoot(t)
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(outside, "link")
	if err := os.Symlink(filepath.Join(root, "pkg"), link); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		file string
		want bool
	}{
		{"root file", filepath.Join(root, "a.go"), true},
		{"subdir file", filepath.Join(root, "pkg", "a.go"), true},
		{"missing subdir", filepath.Join(root, "new", "a.go"), true},
		{"symlink into project", filepath.Join(link, "a.go"), true},
		{"other dir", filepath.Join(outside, "a.go"), false},
		{"parent dir", filepath.Join(filepath.Dir(root), "a.go"), false},
		{"dotdot-prefixed sibling", filepath.Join(filepath.Dir(root), ".."+filepath.Base(root), "a.go"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inProject(tt.file); got != tt.want {
				t.Errorf("inProject(%q) = %v, want %v", tt.file, got, tt.want)
			}
		})
	}
}

func TestEditHooksIgnoreFilesOutsideProject(t *testing.T) {
	root := projectRoot(t)
	outside := filepath.Join(t.TempDir(), "draft.go") // no go.mod: go test would fail
	if err := os.WriteFile(outside, []byte("package draft\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(root, "a.go")
	st := &State{Target: "./...", Phase: phaseSafetyNet}

	if got := postEdit(st, outside); got != hookOK {
		t.Errorf("postEdit(outside) = %d, want %d", got, hookOK)
	}
	if got := preEdit(st, outside); got != hookOK {
		t.Errorf("preEdit(outside) = %d, want %d", got, hookOK)
	}
	if got := preEdit(st, inside); got != hookBlock {
		t.Errorf("preEdit(inside) = %d, want %d", got, hookBlock)
	}
}

func TestPostEditNoGoFiles(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string // relative to the module root
		edit  string
		want  int
	}{
		{
			name: "imported package excluded by build constraints",
			files: map[string]string{
				"a/a.go": "package a\n\nimport _ \"m/b\"\n",
				"b/b.go": "//go:build ignore\n\npackage b\n",
			},
			edit: "a/a.go",
			want: hookBlock,
		},
		{
			name: "failing test mentions no Go files",
			files: map[string]string{
				"c/c.go":      "package c\n",
				"c/c_test.go": "package c\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) { t.Fatal(\"got no Go files in dir, want 3\") }\n",
			},
			edit: "c/c_test.go",
			want: hookBlock,
		},
		{
			name:  "edited dir excluded by build constraints",
			files: map[string]string{"f/f.go": "//go:build ignore\n\npackage f\n"},
			edit:  "f/f.go",
			want:  hookOK,
		},
		{
			name:  "edited dir has no Go files",
			files: map[string]string{"e/README": "empty\n"},
			edit:  "e/new.go",
			want:  hookOK,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := projectRoot(t)
			writeFile(t, filepath.Join(root, "go.mod"), "module m\n\ngo 1.21\n")
			for name, content := range tt.files {
				writeFile(t, filepath.Join(root, name), content)
			}
			st := &State{Target: "./...", Phase: phaseSafetyNet}
			if got := postEdit(st, filepath.Join(root, tt.edit)); got != tt.want {
				t.Errorf("postEdit(%s) = %d, want %d", tt.edit, got, tt.want)
			}
		})
	}
}

func TestNoGoFilesIn(t *testing.T) {
	dir := projectRoot(t)
	tests := []struct {
		name string
		out  string
		want bool
	}{
		{"no Go files in dir", "# .\nno Go files in " + dir + "\nFAIL\t. [setup failed]\n", true},
		{"constraints exclude dir", "# m/f\npackage m/f: build constraints exclude all Go files in " + dir + "\nFAIL\n", true},
		{"constraints exclude import", "package m/a\n\timports m/b: build constraints exclude all Go files in " + dir + "/b\n", false},
		{"subdir of dir", "no Go files in " + dir + "/sub\n", false},
		{"phrase in test output", "    c_test.go:5: got no Go files in " + dir + "x\n", false},
		{"unrelated failure", "--- FAIL: TestX\nFAIL\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := noGoFilesIn(tt.out, dir); got != tt.want {
				t.Errorf("noGoFilesIn() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPostEditBudgetFitsHookTimeout keeps postEditBudget below the
// PostToolUse timeout, with headroom for process start-up and state loading.
func TestPostEditBudgetFitsHookTimeout(t *testing.T) {
	var cfg struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
				Timeout int    `json:"timeout"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := readJSONFile(filepath.Join("..", "hooks", "hooks.json"), &cfg); err != nil {
		t.Fatal(err)
	}
	const headroom = 10 * time.Second
	found := false
	for _, group := range cfg.Hooks["PostToolUse"] {
		for _, h := range group.Hooks {
			if !strings.HasSuffix(h.Command, " post-edit") {
				continue
			}
			found = true
			if limit := time.Duration(h.Timeout) * time.Second; postEditBudget+headroom > limit {
				t.Errorf("postEditBudget %v + %v headroom exceeds the post-edit hook timeout %v", postEditBudget, headroom, limit)
			}
		}
	}
	if !found {
		t.Fatal("no post-edit hook in hooks/hooks.json")
	}
}

func TestPostEditTimesOut(t *testing.T) {
	orig := postEditBudget
	postEditBudget = time.Nanosecond
	t.Cleanup(func() { postEditBudget = orig })

	root := activeSession(t, phaseSafetyNet)
	writeFile(t, filepath.Join(root, "go.mod"), "module m\n\ngo 1.21\n")
	writeFile(t, filepath.Join(root, "a.go"), "package a\n")
	file := filepath.Join(root, "a_test.go")
	code, stderr := runHook(t, `{"cwd":"`+root+`","tool_input":{"file_path":"`+file+`"}}`, "post-edit")
	if code != hookBlock {
		t.Errorf("exit code = %d, want %d (stderr: %s)", code, hookBlock, stderr)
	}
	if want := "timed out: post-edit checks share a 1ns budget"; !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", stderr, want)
	}
}

func TestBuildAfterEditHonoursDeadline(t *testing.T) {
	root := projectRoot(t)
	writeFile(t, filepath.Join(root, "go.mod"), "module m\n\ngo 1.21\n")
	writeFile(t, filepath.Join(root, "a.go"), "package a\n")
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()

	for _, cfg := range []Config{{}, {Build: "true"}} {
		what, out, failed := buildAfterEdit(ctx, cfg, root)
		if !failed {
			t.Errorf("buildAfterEdit(%+v) with expired deadline did not fail", cfg)
		}
		if !strings.Contains(out, "timed out") {
			t.Errorf("buildAfterEdit(%+v): %s output = %q, want a timeout note", cfg, what, out)
		}
	}
}
