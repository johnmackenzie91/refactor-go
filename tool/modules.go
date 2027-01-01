package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// modRun is one go command invocation: the patterns to pass, rewritten to be
// relative to Dir, the directory the command runs in.
type modRun struct {
	Dir      string
	Patterns []string
}

// moduleRootOf walks up from dir to the nearest directory holding a go.mod,
// giving up after stop (inclusive) or the filesystem root. It returns "" when
// no module encloses dir.
func moduleRootOf(dir, stop string) string {
	dir = filepath.Clean(dir)
	stop = filepath.Clean(stop)
	for {
		if fileExists(filepath.Join(dir, "go.mod")) {
			return dir
		}
		parent := filepath.Dir(dir)
		if dir == stop || parent == dir {
			return ""
		}
		dir = parent
	}
}

// modulesBelow lists every module directory at or under dir, skipping
// vendor, testdata and hidden directories, as the go command does.
func modulesBelow(dir string) []string {
	var mods []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if p != dir && (name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "go.mod" {
			mods = append(mods, filepath.Dir(p))
		}
		return nil
	})
	return mods
}

// buildDirs returns the module directories whose packages should build after
// a change in fileDir: every workspace module when a go.work is in effect
// (so callers in sibling modules are checked), otherwise the enclosing module.
// The go list call is capped at defaultGoListTimeout within ctx's deadline.
func buildDirs(ctx context.Context, fileDir string) []string {
	lctx, cancel := context.WithTimeout(ctx, defaultGoListTimeout)
	defer cancel()
	if out, err := run(lctx, fileDir, "go", "list", "-m", "-f", "{{.Dir}}"); err == nil {
		var dirs []string
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				dirs = append(dirs, line)
			}
		}
		if len(dirs) > 0 {
			return dirs
		}
	}
	if root := moduleRootOf(fileDir, projectDir()); root != "" {
		return []string{root}
	}
	return []string{projectDir()}
}

// groupPatterns splits package patterns relative to root into one run per
// module, so `go test ./svc/... ./tool` works from a root that has no go.mod
// or that holds several modules. Non-relative patterns (import paths, "all")
// run in root unchanged.
func groupPatterns(root string, patterns []string) []modRun {
	var runs []modRun
	for _, pat := range patterns {
		dirs, p := resolvePattern(root, pat)
		for _, dir := range dirs {
			runs = mergeRun(runs, dir, p)
		}
	}
	return runs
}

// mergeRun adds pattern to the run for dir, creating that run at the end if
// there is none yet and skipping a pattern the run already has.
func mergeRun(runs []modRun, dir, pattern string) []modRun {
	i := slices.IndexFunc(runs, func(r modRun) bool { return r.Dir == dir })
	if i < 0 {
		return append(runs, modRun{Dir: dir, Patterns: []string{pattern}})
	}
	if !slices.Contains(runs[i].Patterns, pattern) {
		runs[i].Patterns = append(runs[i].Patterns, pattern)
	}
	return runs
}

// resolvePattern decides where one pattern runs: the directories to run the
// go command in and the pattern, rewritten relative to them, to pass each.
func resolvePattern(root, pat string) (dirs []string, pattern string) {
	if !isLocalPattern(pat) {
		return []string{root}, pat
	}
	base, recursive := patternBase(root, pat)
	if mod := moduleRootOf(base, filepath.VolumeName(base)+string(filepath.Separator)); mod != "" {
		return []string{mod}, modulePattern(mod, base, recursive)
	}
	mods := modulesBelow(base)
	if !recursive || len(mods) == 0 {
		return []string{root}, pat // let the go command report the problem
	}
	return mods, "./..."
}

// patternBase returns the directory a local pattern names, made absolute
// against root, and whether the pattern ends in "...".
func patternBase(root, pat string) (base string, recursive bool) {
	recursive = pat == "..." || strings.HasSuffix(pat, "/...")
	base = strings.TrimSuffix(strings.TrimSuffix(pat, "..."), "/")
	if base == "" {
		base = "."
	}
	if !filepath.IsAbs(base) {
		base = filepath.Join(root, base)
	}
	return base, recursive
}

func isLocalPattern(p string) bool {
	return p == "." || p == ".." || p == "..." || strings.HasPrefix(p, "./") || strings.HasPrefix(p, "../") || filepath.IsAbs(p)
}

// modulePattern expresses base (inside mod) as a pattern relative to mod.
func modulePattern(mod, base string, recursive bool) string {
	rel, err := filepath.Rel(mod, base)
	if err != nil {
		rel = "."
	}
	p := "."
	if rel != "." {
		p = "./" + filepath.ToSlash(rel)
	}
	if recursive {
		if p == "." {
			return "./..."
		}
		return p + "/..."
	}
	return p
}

// modulePath returns the module path declared by dir/go.mod, or "" when there
// is no go.mod or it has no module line.
func modulePath(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module")
		if !ok || (rest != "" && rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		rest, _, _ = strings.Cut(rest, "//")
		return strings.Trim(strings.TrimSpace(rest), `"`+"`")
	}
	return ""
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}
