package main

import (
	"errors"
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// gremlinsReport mirrors the JSON written by "gremlins unleash --output".
type gremlinsReport struct {
	GoModule string `json:"go_module"`
	Files    []struct {
		FileName  string `json:"file_name"`
		Mutations []struct {
			Type   string `json:"type"`
			Status string `json:"status"`
			Line   int    `json:"line"`
			Column int    `json:"column"`
		} `json:"mutations"`
	} `json:"files"`
	ElapsedTime float64 `json:"elapsed_time"`
}

type survivor struct {
	Function string `json:"function"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Mutator  string `json:"mutator"`
	Status   string `json:"status"`
	Source   string `json:"source"`
}

type mutantSummary struct {
	Total      int     `json:"total"`
	Killed     int     `json:"killed"`
	Lived      int     `json:"lived"`
	NotCovered int     `json:"not_covered"`
	TimedOut   int     `json:"timed_out"`
	NotViable  int     `json:"not_viable"`
	Other      int     `json:"other"`
	Efficacy   float64 `json:"efficacy"`
	Coverage   float64 `json:"mutant_coverage"`
}

type funcSurvivors struct {
	Function   string `json:"function"`
	Lived      int    `json:"lived"`
	NotCovered int    `json:"not_covered"`
}

type mutantReport struct {
	Match       string          `json:"match,omitempty"`
	Summary     mutantSummary   `json:"summary"`
	ByFunction  []funcSurvivors `json:"by_function"`
	Survivors   []survivor      `json:"survivors"`
	Omitted     int             `json:"omitted,omitempty"`
	ElapsedSecs float64         `json:"elapsed_seconds,omitempty"`
}

func normStatus(s string) string {
	return strings.ToUpper(strings.NewReplacer("_", " ", "-", " ").Replace(strings.TrimSpace(s)))
}

// count tallies one mutant by its normalised status.
func (s *mutantSummary) count(status string) {
	s.Total++
	switch status {
	case "KILLED":
		s.Killed++
	case "LIVED":
		s.Lived++
	case "NOT COVERED":
		s.NotCovered++
	case "TIMED OUT":
		s.TimedOut++
	case "NOT VIABLE":
		s.NotViable++
	default:
		s.Other++
	}
}

// setRates derives efficacy and mutant coverage from the counts. Timeouts
// count as detected: the mutant changed behaviour observably.
func (s *mutantSummary) setRates() {
	if d := s.Killed + s.TimedOut + s.Lived; d > 0 {
		s.Efficacy = round2(float64(s.Killed+s.TimedOut) / float64(d))
	}
	if d := s.Killed + s.TimedOut + s.Lived + s.NotCovered; d > 0 {
		s.Coverage = round2(float64(s.Killed+s.TimedOut+s.Lived) / float64(d))
	}
}

// tallySurvivor counts a LIVED or NOT COVERED mutant against its function.
func tallySurvivor(perFunc map[string]*funcSurvivors, fn, status string) {
	fsv := perFunc[fn]
	if fsv == nil {
		fsv = &funcSurvivors{Function: fn}
		perFunc[fn] = fsv
	}
	if status == "LIVED" {
		fsv.Lived++
	} else {
		fsv.NotCovered++
	}
}

// rankByFunction lists functions by surviving mutants, most first, ties broken
// by name. It never returns nil, so the report shows [] rather than null.
func rankByFunction(perFunc map[string]*funcSurvivors) []funcSurvivors {
	ranked := []funcSurvivors{}
	for _, v := range perFunc {
		ranked = append(ranked, *v)
	}
	sort.Slice(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.Lived+a.NotCovered != b.Lived+b.NotCovered {
			return a.Lived+a.NotCovered > b.Lived+b.NotCovered
		}
		return a.Function < b.Function
	})
	return ranked
}

// sortSurvivors orders survivors by file and line, keeping report order
// within a line.
func sortSurvivors(ss []survivor) {
	sort.SliceStable(ss, func(i, j int) bool {
		if ss[i].File != ss[j].File {
			return ss[i].File < ss[j].File
		}
		return ss[i].Line < ss[j].Line
	})
}

// truncate keeps the first top survivors (0 = all) and records how many were
// dropped. Summary and per-function counts are left untouched.
func (r *mutantReport) truncate(top int) {
	if top > 0 && len(r.Survivors) > top {
		r.Omitted = len(r.Survivors) - top
		r.Survivors = r.Survivors[:top]
	}
}

func cmdMutants(args []string) error {
	fs := flag.NewFlagSet("mutants", flag.ContinueOnError)
	path := fs.String("report", "", "gremlins JSON report (gremlins unleash --output)")
	match := fs.String("match", "", "only count mutants in functions whose id contains this substring")
	top := fs.Int("top", 40, "max survivors to list (0 = all)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *path == "" {
		return errors.New("mutants needs -report")
	}
	var gr gremlinsReport
	if err := readJSONFile(*path, &gr); err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	modRoot := moduleDirFor(gr.GoModule)
	idx := newFuncIndex()
	out := mutantReport{Match: *match, ElapsedSecs: gr.ElapsedTime, ByFunction: []funcSurvivors{}, Survivors: []survivor{}}
	perFunc := map[string]*funcSurvivors{}
	for _, f := range gr.Files {
		abs := resolveFile(f.FileName, cwd, modRoot)
		pkg := importPathFor(gr.GoModule, f.FileName)
		for _, m := range f.Mutations {
			fn := idx.lookup(abs, m.Line, pkg)
			if *match != "" && !strings.Contains(fn, *match) {
				continue
			}
			st := normStatus(m.Status)
			out.Summary.count(st)
			if st != "LIVED" && st != "NOT COVERED" {
				continue
			}
			out.Survivors = append(out.Survivors, survivor{
				Function: fn, File: relPath(cwd, abs), Line: m.Line, Column: m.Column,
				Mutator: m.Type, Status: st, Source: idx.sourceLine(abs, m.Line),
			})
			tallySurvivor(perFunc, fn, st)
		}
	}
	out.Summary.setRates()
	out.ByFunction = rankByFunction(perFunc)
	sortSurvivors(out.Survivors)
	out.truncate(*top)
	return writeJSON(os.Stdout, out)
}

func moduleRoot() string {
	out, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		return ""
	}
	gomod := strings.TrimSpace(string(out))
	if gomod == "" || gomod == os.DevNull {
		return ""
	}
	return filepath.Dir(gomod)
}

// moduleDirFor finds the directory of the module a gremlins report was made
// in. Gremlins records file names relative to that module, which need not be
// the working directory's: the summary may run from a repository root that
// has no go.mod, or holds several modules.
func moduleDirFor(module string) string {
	cur := moduleRoot()
	if module == "" || (cur != "" && modulePath(cur) == module) {
		return cur
	}
	for _, dir := range modulesBelow(projectDir()) {
		if modulePath(dir) == module {
			return dir
		}
	}
	return cur
}

func resolveFile(name, cwd, modRoot string) string {
	if filepath.IsAbs(name) {
		return name
	}
	for _, base := range []string{modRoot, cwd, projectDir()} {
		if base == "" {
			continue
		}
		p := filepath.Join(base, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filepath.Join(cwd, name)
}

func importPathFor(module, file string) string {
	if module == "" || filepath.IsAbs(file) {
		return ""
	}
	dir := filepath.ToSlash(filepath.Dir(file))
	if dir == "." {
		return module
	}
	return module + "/" + dir
}

type parsedFile struct {
	pkgName string
	lines   []string
	funcs   []struct {
		start, end int
		name       string
	}
}

type funcIndex struct {
	fset  *token.FileSet
	files map[string]*parsedFile
}

func newFuncIndex() *funcIndex {
	return &funcIndex{fset: token.NewFileSet(), files: map[string]*parsedFile{}}
}

func (x *funcIndex) load(path string) *parsedFile {
	if pf, ok := x.files[path]; ok {
		return pf
	}
	pf := &parsedFile{}
	x.files[path] = pf
	src, err := os.ReadFile(path)
	if err != nil {
		return pf
	}
	pf.lines = strings.Split(string(src), "\n")
	f, err := parser.ParseFile(x.fset, path, src, 0)
	if err != nil {
		return pf
	}
	pf.pkgName = f.Name.Name
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			pf.funcs = append(pf.funcs, struct {
				start, end int
				name       string
			}{x.fset.Position(fd.Pos()).Line, x.fset.Position(fd.End()).Line, funcName(fd)})
		}
	}
	return pf
}

// lookup names the function containing line, as importpath.Name when the
// import path is known (matching CRAP report ids), else pkgname.Name.
func (x *funcIndex) lookup(path string, line int, importPath string) string {
	pf := x.load(path)
	prefix := importPath
	if prefix == "" {
		prefix = pf.pkgName
	}
	for _, fn := range pf.funcs {
		if line >= fn.start && line <= fn.end {
			return prefix + "." + fn.name
		}
	}
	return prefix + ".<package scope>"
}

func (x *funcIndex) sourceLine(path string, line int) string {
	pf := x.load(path)
	if line < 1 || line > len(pf.lines) {
		return ""
	}
	s := strings.TrimSpace(pf.lines[line-1])
	if len(s) > 160 {
		s = s[:157] + "..."
	}
	return s
}
