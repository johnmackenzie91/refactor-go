package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Exit codes understood by Claude Code: 0 = continue, 2 = block and show
// stderr to Claude. Anything else is reported but does not block.
const (
	hookOK    = 0
	hookBlock = 2
)

type hookInput struct {
	Cwd            string `json:"cwd"`
	ToolName       string `json:"tool_name"`
	StopHookActive bool   `json:"stop_hook_active"`
	ToolInput      struct {
		FilePath string `json:"file_path"`
	} `json:"tool_input"`
}

func cmdHook(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: hook pre-edit|post-edit|stop")
		return 1
	}
	st, ok := loadState()
	if !ok {
		return hookOK // no active session: hooks are inert
	}
	var in hookInput
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
		return hookOK
	}
	file := in.ToolInput.FilePath
	if file != "" && !filepath.IsAbs(file) {
		file = filepath.Join(in.Cwd, file)
	}
	switch args[0] {
	case "pre-edit":
		return preEdit(st, file)
	case "post-edit":
		return postEdit(st, file)
	case "stop":
		return stopHook(st, in)
	}
	fmt.Fprintf(os.Stderr, "unknown hook %q\n", args[0])
	return 1
}

func toolCmd() string {
	if root := os.Getenv("CLAUDE_PLUGIN_ROOT"); root != "" {
		return filepath.Join(root, "scripts", "refactor-tool.sh")
	}
	return "refactor-tool.sh"
}

func isGoSource(file string) bool {
	if !strings.HasSuffix(file, ".go") {
		return false
	}
	slash := filepath.ToSlash(file)
	return !strings.Contains(slash, "/vendor/") && !strings.Contains(slash, "/testdata/")
}

// governed reports whether the edit hooks apply to file: Go source inside
// the project. Files elsewhere (scratch drafts, other repos) are ignored.
func governed(file string) bool {
	return isGoSource(file) && inProject(file)
}

func preEdit(st *State, file string) int {
	if !governed(file) {
		return hookOK
	}
	isTest := strings.HasSuffix(file, "_test.go")
	switch {
	case st.Phase == phaseRefactor && isTest:
		fmt.Fprintf(os.Stderr, `go-refactor: blocked edit to %s.
The session for %s is in the refactor phase, where tests must not change: they are the evidence that behaviour is preserved.
If a test genuinely has to change (for example the user agreed to change an exported signature), stop and explain why to the user first. Adding tests for newly extracted functions is fine after the refactor: switch back with
  %s state phase %s
`, file, st.Target, toolCmd(), phaseSafetyNet)
		return hookBlock
	case st.Phase == phaseSafetyNet && !isTest:
		fmt.Fprintf(os.Stderr, `go-refactor: blocked edit to %s.
The session for %s is in the safety-net phase, where only tests may change: pin down current behaviour before touching production code.
When surviving mutants in the target are killed or justified as equivalent, switch with
  %s state phase %s
`, file, st.Target, toolCmd(), phaseRefactor)
		return hookBlock
	}
	return hookOK
}

// postEditBudget bounds everything postEdit runs (go test, go list and
// go build together). It must stay below the PostToolUse timeout in
// hooks/hooks.json, or Claude Code kills the hook before it can report.
var postEditBudget = 300 * time.Second

func postEdit(st *State, file string) int {
	if !governed(file) {
		return hookOK
	}
	ctx, cancel := context.WithTimeout(context.Background(), postEditBudget)
	defer cancel()
	dir := filepath.Dir(file)
	out, err := run(ctx, dir, "go", "test", "-count=1", ".")
	out += timeoutNote(ctx)
	if err != nil && !noGoFilesIn(out, dir) {
		fmt.Fprintf(os.Stderr, "go-refactor: tests in %s fail after editing %s.\nFix this before any further change; if the cause is not obvious, undo this step.\n\n%s\n",
			relPath(projectDir(), dir), filepath.Base(file), tail(out, 60))
		return hookBlock
	}
	// Production edits in the refactor phase can break callers in other packages.
	if st.Phase == phaseRefactor && !strings.HasSuffix(file, "_test.go") {
		if what, out, failed := buildAfterEdit(ctx, hookConfig(), dir); failed {
			fmt.Fprintf(os.Stderr, "go-refactor: %s fails after editing %s (a caller elsewhere is probably broken):\n\n%s\n",
				what, filepath.Base(file), tail(out, 40))
			return hookBlock
		}
	}
	return hookOK
}

// noGoFilesIn reports whether go test output says that dir itself has no
// buildable Go files ("no Go files in <dir>" or "build constraints exclude
// all Go files in <dir>"). The same messages about an imported package, or
// in a test's own output, are real failures and must not match.
func noGoFilesIn(out, dir string) bool {
	suffix := " Go files in " + resolvePath(dir)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasSuffix(line, suffix) && (strings.HasPrefix(line, "no Go files in ") || strings.Contains(line, "build constraints exclude all Go files in ")) {
			return true
		}
	}
	return false
}

// timeoutNote explains a failure caused by ctx's deadline, so a hook that ran
// out of time is not mistaken for a plain compile or test error.
func timeoutNote(ctx context.Context) string {
	if ctx.Err() != context.DeadlineExceeded {
		return ""
	}
	return "\n(timed out: post-edit checks share a " + postEditBudget.String() + " budget)"
}

// buildAfterEdit runs the configured build command, or `go build ./...` in
// every module the edited directory belongs to, within ctx's deadline. It
// returns a description of the failing command and its output.
func buildAfterEdit(ctx context.Context, cfg Config, dir string) (what, out string, failed bool) {
	if cfg.Build != "" {
		out, err := run(ctx, projectDir(), "sh", "-c", cfg.Build)
		return cfg.Build, out + timeoutNote(ctx), err != nil
	}
	for _, mod := range buildDirs(ctx, dir) {
		out, err := run(ctx, mod, "go", "build", "-o", os.DevNull, "./...") // never leave binaries behind
		if err != nil {
			return "go build ./... in " + relPath(projectDir(), mod), out + timeoutNote(ctx), true
		}
	}
	return "", "", false
}

func stopHook(st *State, in hookInput) int {
	if in.StopHookActive {
		return hookOK // already blocked once this turn; avoid loops
	}
	pkgs := st.Packages
	if len(pkgs) == 0 {
		pkgs = []string{"./..."}
	}
	if out, failed := testPackages(hookConfig(), pkgs); failed {
		fmt.Fprintf(os.Stderr, "go-refactor: a refactor session for %s is active and tests fail in %s. Get them green, or undo the last step, before finishing.\n\n%s\n",
			st.Target, strings.Join(pkgs, " "), tail(out, 60))
		return hookBlock
	}
	return hookOK
}

// testPackages runs the configured test command, or `go test` on the
// session's packages grouped by the module each one lives in.
func testPackages(cfg Config, pkgs []string) (string, bool) {
	const d = 280 * time.Second
	if cfg.Test != "" {
		out, err := runShell(d, cfg.Test)
		return out, err != nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	var failures []string
	for _, r := range groupPatterns(projectDir(), pkgs) {
		args := append([]string{"test", "-count=1"}, r.Patterns...)
		out, err := run(ctx, r.Dir, "go", args...)
		if err != nil {
			if ctx.Err() == context.DeadlineExceeded {
				out += "\n(timed out after " + d.String() + ")"
			}
			failures = append(failures, fmt.Sprintf("in %s:\n%s", relPath(projectDir(), r.Dir), out))
		}
	}
	return strings.Join(failures, "\n"), len(failures) > 0
}
