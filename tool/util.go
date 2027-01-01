package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// run executes a command and returns combined stdout+stderr.
func run(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}

const defaultGoListTimeout = 60 * time.Second

func runTimeout(d time.Duration, dir, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	out, err := run(ctx, dir, name, args...)
	if ctx.Err() == context.DeadlineExceeded {
		out += "\n(timed out after " + d.String() + ")"
	}
	return out, err
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = append([]string{"..."}, lines[len(lines)-n:]...)
	}
	return strings.Join(lines, "\n")
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writeJSONFile(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return writeJSON(f, v)
}

func readJSONFile(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// projectDir is the git top level of CLAUDE_PROJECT_DIR (or the working
// directory), so hooks and Bash invocations agree on where state lives.
func projectDir() string {
	base := os.Getenv("CLAUDE_PROJECT_DIR")
	if base == "" {
		base, _ = os.Getwd()
	}
	if out, err := exec.Command("git", "-C", base, "rev-parse", "--show-toplevel").Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	return base
}

func stateDir() string { return filepath.Join(projectDir(), ".refactor") }

// inProject reports whether file lies inside projectDir(). Paths are
// compared after resolving symlinks (macOS: /tmp -> /private/tmp); a file
// that does not exist yet is resolved through its parent directory.
func inProject(file string) bool {
	root := resolvePath(projectDir())
	p := filepath.Join(resolvePath(filepath.Dir(file)), filepath.Base(file))
	r, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

func resolvePath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

func relPath(base, p string) string {
	if r, err := filepath.Rel(base, p); err == nil && !strings.HasPrefix(r, "..") {
		return filepath.ToSlash(r)
	}
	return p
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
