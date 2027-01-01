package main

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// cmdHotspots weights CRAP by how often a file changed recently:
// priority = crap * log2(1 + commits). Complex, untested code nobody touches
// scores zero; it is risky but not urgent.
func cmdHotspots(args []string) error {
	fs := flag.NewFlagSet("hotspots", flag.ContinueOnError)
	c := addCommon(fs)
	since := fs.String("since", "6 months ago", "git log --since window for churn")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rep, err := analyse(patternsOf(fs), *c.cover, *c.threshold)
	if err != nil {
		return err
	}
	churn, err := fileChurn(projectDir(), *since)
	if err != nil {
		return err
	}
	rankByChurn(rep.Functions, churn)
	return emit(rep, c, true)
}

// rankByChurn sets each function's Churn from its file and its Priority to
// crap * log2(1 + churn), then sorts by priority, highest first, keeping the
// existing order among equals.
func rankByChurn(fns []FuncMetric, churn map[string]int) {
	for i := range fns {
		f := &fns[i]
		n := churn[f.absFile]
		p := round2(f.CRAP * math.Log2(1+float64(n)))
		f.Churn, f.Priority = &n, &p
	}
	sort.SliceStable(fns, func(i, j int) bool {
		return *fns[i].Priority > *fns[j].Priority
	})
}

// fileChurn counts, per absolute file path, the non-merge commits since the
// given git date that touched each Go file in the repository at top.
func fileChurn(top, since string) (map[string]int, error) {
	out, err := runTimeout(2*time.Minute, top, "git", "log", "--since="+since, "--no-merges", "--format=", "--name-only", "--", "*.go")
	if err != nil {
		return nil, fmt.Errorf("git log: %v\n%s", err, tail(out, 10))
	}
	churn := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			churn[filepath.Join(top, line)]++
		}
	}
	return churn, nil
}
