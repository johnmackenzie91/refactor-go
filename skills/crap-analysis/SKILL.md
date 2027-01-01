---
name: crap-analysis
description: How to compute and interpret CRAP scores, cyclomatic and cognitive complexity and coverage for Go functions with the go-refactor helper, including its JSON fields, thresholds and how the metrics get gamed. Use whenever you are reading or acting on CRAP, complexity or coverage numbers for Go code, or choosing what to refactor.
---

# CRAP analysis for Go

## The metric

CRAP (Change Risk Anti-Patterns) for a function with cyclomatic complexity `c` and statement coverage `cov` (0–1):

    CRAP = c² × (1 − cov)³ + c

- Fully covered code scores just its complexity (`c`); fully uncovered code scores `c² + c`.
- The conventional threshold is **30**. With no coverage that is reached at complexity 5; with full coverage, never below complexity 30.
- So CRAP can be lowered two ways: add tests (cheap, safe) or reduce complexity (refactor). Choose deliberately.

The helper also reports **cognitive complexity** (SonarSource rules, as in gocognit). Cyclomatic counts paths; cognitive estimates how hard the code is to read, penalising nesting and mixed `&&`/`||`. Use cognitive to decide *whether* refactoring will help:

| Pattern | Reading |
| --- | --- |
| high CRAP, low coverage, cognitive ≲ 10 | write tests, refactoring is optional |
| cognitive ≳ 15 | refactor candidate whatever the coverage |
| cyclomatic high, cognitive low | flat switch/dispatch: usually fine as is |
| high CRAP, churn 0 | risky but dormant: low priority |

## Commands

All via `${CLAUDE_PLUGIN_ROOT}/scripts/refactor-tool.sh` (the first call builds the helper; Go is required):

- `crap [flags] [packages]`: runs `go test -coverprofile` itself (or use `-coverprofile file`) and ranks functions. It refuses to score a failing suite.
- `hotspots [flags] [packages]`: same plus churn from `git log --since` (default "6 months ago"); `priority = crap × log2(1 + commits to the file)`.
- `compare -before a.json -after b.json [-match id]`: diff two reports written with `-out`.

Common flags: `-format text|json` (json default), `-top N` (0 = all), `-match substr` (filters printed output only), `-out file` (full unfiltered JSON), `-threshold 30`.

Function ids are `importpath.Name`, `importpath.Type.Method` or `importpath.(*Type).Method`. Function literals count towards their enclosing function. Generated files (`// Code generated ... DO NOT EDIT.`) and test files are skipped.

JSON per function: `id, package, name, file, line, cyclomatic, cognitive, statements, covered, coverage, crap`, plus `churn` and `priority` from hotspots. `no_coverage_data: true` means the file was absent from the profile (treated as 0% covered).

`compare` returns before/after/delta summaries, a `verdict`, and lists of `regressions`, `new_over_threshold`, `improved`, `added` and `removed`.

## Reading results honestly

- Judge a refactor by **max CRAP** and **over_threshold**, not `total_crap`: extracting functions adds each one's complexity floor, so the total can rise while the code gets better.
- Coverage is statement coverage, so it says nothing about whether tests *assert* anything. Pair it with mutation testing before trusting it as a safety net.
- Splitting a function always lowers its score; that alone proves nothing. Check that the new pieces have good names, few parameters and a single reason to change.
- Table-driven code and big flat switches score high cyclomatic complexity but can be the clearest form. Don't refactor them just for the number.
