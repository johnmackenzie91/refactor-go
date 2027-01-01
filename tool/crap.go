package main

import (
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

type FuncMetric struct {
	ID             string   `json:"id"`
	Package        string   `json:"package"`
	Name           string   `json:"name"`
	File           string   `json:"file"`
	Line           int      `json:"line"`
	Cyclomatic     int      `json:"cyclomatic"`
	Cognitive      int      `json:"cognitive"`
	Statements     int      `json:"statements"`
	Covered        int      `json:"covered"`
	Coverage       float64  `json:"coverage"`
	CRAP           float64  `json:"crap"`
	NoCoverageData bool     `json:"no_coverage_data,omitempty"`
	Churn          *int     `json:"churn,omitempty"`
	Priority       *float64 `json:"priority,omitempty"`
	absFile        string
}

type Summary struct {
	Functions     int     `json:"functions"`
	OverThreshold int     `json:"over_threshold"`
	MaxCRAP       float64 `json:"max_crap"`
	TotalCRAP     float64 `json:"total_crap"`
	Coverage      float64 `json:"statement_coverage"`
}

type Report struct {
	GeneratedAt string       `json:"generated_at"`
	Patterns    []string     `json:"patterns"`
	Match       string       `json:"match,omitempty"`
	Threshold   float64      `json:"threshold"`
	Summary     Summary      `json:"summary"`
	Functions   []FuncMetric `json:"functions"`
	Omitted     int          `json:"omitted,omitempty"`
}

func crapScore(comp int, cov float64) float64 {
	c := float64(comp)
	return round2(c*c*math.Pow(1-cov, 3) + c)
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

func summarise(fns []FuncMetric, threshold float64) Summary {
	s := Summary{Functions: len(fns)}
	stmts, covered := 0, 0
	for _, f := range fns {
		if f.CRAP > threshold {
			s.OverThreshold++
		}
		if f.CRAP > s.MaxCRAP {
			s.MaxCRAP = f.CRAP
		}
		s.TotalCRAP += f.CRAP
		stmts += f.Statements
		covered += f.Covered
	}
	s.TotalCRAP = round2(s.TotalCRAP)
	if stmts > 0 {
		s.Coverage = round2(float64(covered) / float64(stmts))
	}
	return s
}

type pkgInfo struct {
	ImportPath, Dir string
	GoFiles         []string
}

func listPackages(dir string, patterns []string) ([]pkgInfo, error) {
	args := append([]string{"list", "-e", "-f", "{{.ImportPath}}\t{{.Dir}}\t{{join .GoFiles \",\"}}"}, patterns...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %v\n%s", err, stderr.String())
	}
	var pkgs []pkgInfo
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 || parts[2] == "" {
			continue
		}
		pkgs = append(pkgs, pkgInfo{parts[0], parts[1], strings.Split(parts[2], ",")})
	}
	return pkgs, nil
}

// listRuns lists the packages of every module run.
func listRuns(runs []modRun) ([]pkgInfo, error) {
	var pkgs []pkgInfo
	for _, r := range runs {
		ps, err := listPackages(r.Dir, r.Patterns)
		if err != nil {
			return nil, err
		}
		pkgs = append(pkgs, ps...)
	}
	return pkgs, nil
}

// loadCoverage reads coverprofile, or runs the tests to produce coverage
// when it is empty.
func loadCoverage(coverprofile string, runs []modRun) (map[string][]coverBlock, error) {
	if coverprofile != "" {
		return parseProfile(coverprofile)
	}
	return coverRuns(runs)
}

// analyse computes per-function metrics. With no coverprofile it runs the
// tests itself, and refuses to score a failing suite. Patterns are grouped by
// module so packages in nested or sibling modules can be scored together.
func analyse(patterns []string, coverprofile string, threshold float64) (*Report, error) {
	cwd, _ := os.Getwd()
	runs := groupPatterns(cwd, patterns)
	pkgs, err := listRuns(runs)
	if err != nil {
		return nil, err
	}
	if len(pkgs) == 0 {
		return nil, errors.New("no Go packages matched " + strings.Join(patterns, " "))
	}
	prof, err := loadCoverage(coverprofile, runs)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var fns []FuncMetric
	for _, p := range pkgs {
		for _, name := range p.GoFiles {
			fns = append(fns, fileMetrics(fset, cwd, p, name, prof)...)
		}
	}
	sortByCRAP(fns)
	return &Report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Patterns:    patterns,
		Threshold:   threshold,
		Summary:     summarise(fns, threshold),
		Functions:   fns,
	}, nil
}

// fileMetrics measures every function with a body in one file of p. Files
// that do not parse are skipped with a warning; generated files are skipped
// silently.
func fileMetrics(fset *token.FileSet, cwd string, p pkgInfo, name string, prof map[string][]coverBlock) []FuncMetric {
	abs := filepath.Join(p.Dir, name)
	f, err := parser.ParseFile(fset, abs, nil, parser.ParseComments)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: skipping %s: %v\n", abs, err)
		return nil
	}
	if ast.IsGenerated(f) {
		return nil
	}
	blocks, inProfile := prof[p.ImportPath+"/"+name]
	var fns []FuncMetric
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		m := FuncMetric{
			Package:    p.ImportPath,
			Name:       funcName(fd),
			File:       relPath(cwd, abs),
			Line:       fset.Position(fd.Pos()).Line,
			Cyclomatic: cyclomatic(fd),
			Cognitive:  cognitive(fd),
			absFile:    abs,
		}
		m.ID = m.Package + "." + m.Name
		if inProfile {
			m.Statements, m.Covered = coverageFor(blocks, fset.Position(fd.Body.Lbrace), fset.Position(fd.Body.Rbrace))
		} else {
			m.NoCoverageData = true
		}
		cov := crapCoverage(m)
		m.Coverage = round2(cov)
		m.CRAP = crapScore(m.Cyclomatic, cov)
		fns = append(fns, m)
	}
	return fns
}

// sortByCRAP orders fns riskiest first, breaking ties by id.
func sortByCRAP(fns []FuncMetric) {
	sort.SliceStable(fns, func(i, j int) bool {
		if fns[i].CRAP != fns[j].CRAP {
			return fns[i].CRAP > fns[j].CRAP
		}
		return fns[i].ID < fns[j].ID
	})
}

// crapCoverage is the covered fraction of m's statements: 0 without coverage
// data, and 1 for a body with no statements, since it has nothing to cover.
func crapCoverage(m FuncMetric) float64 {
	switch {
	case m.NoCoverageData:
		return 0
	case m.Statements > 0:
		return float64(m.Covered) / float64(m.Statements)
	default:
		return 1
	}
}

// coverRuns runs go test with coverage once per module and merges the
// profiles; they are keyed by import path, so the union is unambiguous.
func coverRuns(runs []modRun) (map[string][]coverBlock, error) {
	prof := map[string][]coverBlock{}
	for _, r := range runs {
		tmp, err := os.CreateTemp("", "crap-*.out")
		if err != nil {
			return nil, err
		}
		tmp.Close()
		defer os.Remove(tmp.Name())
		args := append([]string{"test", "-count=1", "-covermode=set", "-coverprofile=" + tmp.Name()}, r.Patterns...)
		if out, err := runTimeout(30*time.Minute, r.Dir, "go", args...); err != nil {
			return nil, fmt.Errorf("go test failed; CRAP scores need a passing suite:\n%s", tail(out, 40))
		}
		p, err := parseProfile(tmp.Name())
		if err != nil {
			return nil, err
		}
		for file, blocks := range p {
			prof[file] = append(prof[file], blocks...)
		}
	}
	return prof, nil
}

// view returns a copy of the report filtered by match and truncated to top,
// with the summary describing the filtered set.
func (r *Report) view(match string, top int) *Report {
	v := *r
	v.Match = match
	v.Functions = nil
	for _, f := range r.Functions {
		if match == "" || strings.Contains(f.ID, match) {
			v.Functions = append(v.Functions, f)
		}
	}
	v.Summary = summarise(v.Functions, r.Threshold)
	if top > 0 && len(v.Functions) > top {
		v.Omitted = len(v.Functions) - top
		v.Functions = v.Functions[:top]
	}
	return &v
}

func (r *Report) printText(withChurn bool) {
	s := r.Summary
	fmt.Printf("functions=%d over_threshold(%.0f)=%d max_crap=%.1f statement_coverage=%.0f%%\n\n",
		s.Functions, r.Threshold, s.OverThreshold, s.MaxCRAP, s.Coverage*100)
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	if withChurn {
		fmt.Fprintln(tw, "PRIORITY\tCRAP\tCHURN\tCYC\tCOG\tCOV\tLOCATION\tFUNCTION")
	} else {
		fmt.Fprintln(tw, "CRAP\tCYC\tCOG\tCOV\tLOCATION\tFUNCTION")
	}
	for _, f := range r.Functions {
		cov := fmt.Sprintf("%.0f%%", f.Coverage*100)
		if f.NoCoverageData {
			cov = "n/a"
		}
		loc := fmt.Sprintf("%s:%d", f.File, f.Line)
		if withChurn {
			fmt.Fprintf(tw, "%s\t%.1f\t%s\t%d\t%d\t%s\t%s\t%s\n", orDash(f.Priority, "%.1f"), f.CRAP, orDash(f.Churn, "%d"), f.Cyclomatic, f.Cognitive, cov, loc, f.ID)
		} else {
			fmt.Fprintf(tw, "%.1f\t%d\t%d\t%s\t%s\t%s\n", f.CRAP, f.Cyclomatic, f.Cognitive, cov, loc, f.ID)
		}
	}
	tw.Flush()
	if r.Omitted > 0 {
		fmt.Printf("\n(%d more not shown)\n", r.Omitted)
	}
}

// orDash formats *v with format, or returns "-" when v is nil.
func orDash[T any](v *T, format string) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf(format, *v)
}

type commonFlags struct {
	cover, match, out, format *string
	top                       *int
	threshold                 *float64
}

func addCommon(fs *flag.FlagSet) commonFlags {
	return commonFlags{
		cover:     fs.String("coverprofile", "", "use an existing cover profile instead of running go test"),
		match:     fs.String("match", "", "only print functions whose id contains this substring"),
		out:       fs.String("out", "", "write the full, unfiltered report as JSON to this file"),
		format:    fs.String("format", "json", "output format: json or text"),
		top:       fs.Int("top", 20, "functions to print (0 = all)"),
		threshold: fs.Float64("threshold", 30, "CRAP score considered too risky"),
	}
}

func patternsOf(fs *flag.FlagSet) []string {
	if fs.NArg() == 0 {
		return []string{"./..."}
	}
	return fs.Args()
}

func cmdCrap(args []string) error {
	fs := flag.NewFlagSet("crap", flag.ContinueOnError)
	c := addCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	rep, err := analyse(patternsOf(fs), *c.cover, *c.threshold)
	if err != nil {
		return err
	}
	return emit(rep, c, false)
}

func emit(rep *Report, c commonFlags, withChurn bool) error {
	if *c.out != "" {
		if err := writeJSONFile(*c.out, rep); err != nil {
			return err
		}
	}
	v := rep.view(*c.match, *c.top)
	if *c.format == "text" {
		v.printText(withChurn)
		return nil
	}
	return writeJSON(os.Stdout, v)
}
