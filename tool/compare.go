package main

import (
	"errors"
	"flag"
	"os"
	"sort"
)

type crapChange struct {
	ID     string  `json:"id"`
	File   string  `json:"file,omitempty"`
	Line   int     `json:"line,omitempty"`
	Before float64 `json:"before"`
	After  float64 `json:"after"`
	Delta  float64 `json:"delta"`
}

type comparison struct {
	Before      Summary      `json:"before"`
	After       Summary      `json:"after"`
	Delta       Summary      `json:"delta"`
	Verdict     string       `json:"verdict"`
	Regressions []crapChange `json:"regressions"`
	NewRisky    []crapChange `json:"new_over_threshold"`
	Improved    []crapChange `json:"improved"`
	Added       []crapChange `json:"added"`
	Removed     []crapChange `json:"removed"`
}

func loadReportPair(beforePath, afterPath string) (*Report, *Report, error) {
	var b, a Report
	if err := readJSONFile(beforePath, &b); err != nil {
		return nil, nil, err
	}
	if err := readJSONFile(afterPath, &a); err != nil {
		return nil, nil, err
	}
	return &b, &a, nil
}

// diffSummaries returns after minus before, field by field.
func diffSummaries(before, after Summary) Summary {
	return Summary{
		Functions:     after.Functions - before.Functions,
		OverThreshold: after.OverThreshold - before.OverThreshold,
		MaxCRAP:       round2(after.MaxCRAP - before.MaxCRAP),
		TotalCRAP:     round2(after.TotalCRAP - before.TotalCRAP),
		Coverage:      round2(after.Coverage - before.Coverage),
	}
}

// largestFirst sorts changes by descending delta and keeps at most top.
func largestFirst(s []crapChange, top int) []crapChange {
	sort.Slice(s, func(i, j int) bool { return s[i].Delta > s[j].Delta })
	return s[:min(len(s), top)]
}

// smallestFirst sorts changes by ascending delta and keeps at most top.
func smallestFirst(s []crapChange, top int) []crapChange {
	sort.Slice(s, func(i, j int) bool { return s[i].Delta < s[j].Delta })
	return s[:min(len(s), top)]
}

// verdict judges peak risk: any rise in max CRAP, over-threshold count or a
// new risky function makes the change worse, whatever else improved.
func verdict(delta Summary, newRisky int) string {
	switch {
	case delta.MaxCRAP > 0 || delta.OverThreshold > 0 || newRisky > 0:
		return "worse: risk went up (max CRAP or functions over threshold increased)"
	case delta.MaxCRAP < 0 || delta.OverThreshold < 0:
		return "better: peak risk went down"
	default:
		return "unchanged peak risk"
	}
}

// cmdCompare diffs two full reports written with -out. Function identity is
// package + receiver + name, so extracted helpers appear as "added".
func cmdCompare(args []string) error {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	beforePath := fs.String("before", "", "baseline report (from crap -out)")
	afterPath := fs.String("after", "", "new report (from crap -out)")
	match := fs.String("match", "", "restrict to function ids containing this substring")
	top := fs.Int("top", 15, "max entries per list")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *beforePath == "" || *afterPath == "" {
		return errors.New("compare needs -before and -after")
	}
	b, a, err := loadReportPair(*beforePath, *afterPath)
	if err != nil {
		return err
	}
	return writeJSON(os.Stdout, buildComparison(b.view(*match, 0), a.view(*match, 0), *top))
}

// buildComparison diffs two filtered reports, keeping at most top entries per
// list. The after report's threshold decides which new functions are risky.
func buildComparison(before, after *Report, top int) comparison {
	cmp := diffFunctions(before.Functions, after.Functions, after.Threshold)
	cmp.Before, cmp.After = before.Summary, after.Summary
	cmp.Delta = diffSummaries(before.Summary, after.Summary)
	cmp.Regressions = largestFirst(cmp.Regressions, top)
	cmp.NewRisky = largestFirst(cmp.NewRisky, top)
	cmp.Improved = smallestFirst(cmp.Improved, top)
	cmp.Added = largestFirst(cmp.Added, top)
	cmp.Removed = smallestFirst(cmp.Removed, top)
	cmp.Verdict = verdict(cmp.Delta, len(cmp.NewRisky))
	return cmp
}

// diffFunctions sorts functions present in either list into the change
// lists, matching them by id. CRAP changes within ±0.01 count as noise.
func diffFunctions(before, after []FuncMetric, threshold float64) comparison {
	cmp := comparison{Regressions: []crapChange{}, NewRisky: []crapChange{}, Improved: []crapChange{}, Added: []crapChange{}, Removed: []crapChange{}}
	bm, am := byID(before), byID(after)
	for id, af := range am {
		bf, ok := bm[id]
		if !ok {
			ch := crapChange{ID: id, File: af.File, Line: af.Line, After: af.CRAP, Delta: af.CRAP}
			cmp.Added = append(cmp.Added, ch)
			if af.CRAP > threshold {
				cmp.NewRisky = append(cmp.NewRisky, ch)
			}
			continue
		}
		ch := crapChange{ID: id, File: af.File, Line: af.Line, Before: bf.CRAP, After: af.CRAP, Delta: round2(af.CRAP - bf.CRAP)}
		switch {
		case ch.Delta > 0.01:
			cmp.Regressions = append(cmp.Regressions, ch)
		case ch.Delta < -0.01:
			cmp.Improved = append(cmp.Improved, ch)
		}
	}
	for id, bf := range bm {
		if _, ok := am[id]; !ok {
			cmp.Removed = append(cmp.Removed, crapChange{ID: id, Before: bf.CRAP, Delta: -bf.CRAP})
		}
	}
	return cmp
}

func byID(fns []FuncMetric) map[string]FuncMetric {
	m := make(map[string]FuncMetric, len(fns))
	for _, f := range fns {
		m[f.ID] = f
	}
	return m
}
