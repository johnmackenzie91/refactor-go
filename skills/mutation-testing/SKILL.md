---
name: mutation-testing
description: How to run scoped Go mutation testing with gremlins through the go-refactor plugin, read its results, triage surviving mutants (including equivalent mutants) and write tests that kill them. Use whenever mutation testing, gremlins, mutation score/efficacy or surviving mutants come up for Go code, or when checking whether tests really protect code before refactoring.
---

# Mutation testing for Go (gremlins)

Mutation testing changes the code in small ways (a mutant) and runs the tests. If the tests still pass, the mutant **lived** and the tests don't pin that behaviour down. It is the check that coverage actually asserts something.

## Running it

Run mutation testing through the **mutation-runner** subagent so the slow, noisy output stays out of the main conversation. The subagent calls:

```bash
${CLAUDE_PLUGIN_ROOT}/scripts/mutate.sh [-m function-match] [-d git-ref] [-c timeout-coeff] [-w workers] <package-dir>
```

- Always scope to a package directory; never run it on a whole large module.
- `-m` restricts the summary to functions whose id contains the text (same ids as the CRAP report).
- `-d main` mutates only code changed since `main`, useful after a refactor.
- Full gremlins output and JSON land in `.refactor/` (gitignored).

If gremlins is missing: `go install github.com/go-gremlins/gremlins/cmd/gremlins@latest`. If a flag is rejected, the installed version may differ: check `gremlins unleash --help` and adjust.

## Reading the summary

| Status | Meaning | Action |
| --- | --- | --- |
| KILLED | a test failed: good | none |
| TIMED OUT | the mutant hung or slowed tests: counted as detected | none, unless timeouts dominate (raise `-c`) |
| LIVED | covered but no test noticed | write a test, or justify as equivalent |
| NOT COVERED | no test executes this code | write a test that reaches it |
| NOT VIABLE | the mutant didn't compile | ignore |

`efficacy = (killed + timed_out) / (killed + timed_out + lived)`; `mutant_coverage` is the share of mutants any test reached. Each survivor includes the source line, which usually tells you what is missing.

## Killing survivors, by mutator

- **CONDITIONALS_BOUNDARY** (`<` ↔ `<=`): add a case exactly at the boundary value.
- **CONDITIONALS_NEGATION** (`==` ↔ `!=`, `<` ↔ `>=`): a case for each side of the condition with distinguishable outcomes.
- **ARITHMETIC_BASE** (`+` ↔ `-`, `*` ↔ `/`): assert the computed value with inputs where the operators give different answers (avoid 0 and 1, which hide `*`/`/` and `+`/`-` swaps).
- **INCREMENT_DECREMENT** (`++` ↔ `--`): assert on counts or loop effects, not just "no error".
- **INVERT_NEGATIVES** (`-x` → `x`): use a non-zero input and assert the sign.
- Optional mutators (e.g. INVERT_LOGICAL, INVERT_LOOPCTRL) follow the same idea: find an input where the mutated code would behave differently and assert that difference.

Kill mutants through behaviour a caller can observe. A test that inspects private state purely to kill a mutant is brittle and makes future refactoring harder.

## Equivalent mutants

Some mutants can't be killed because they don't change behaviour, e.g. `i < len(s)` vs `i <= len(s)-1`, a boundary change on a value that can never reach the boundary, or arithmetic on a result that's discarded. Don't chase 100%. For each one you leave alive, write a one-line justification in your report to the user. If a mutant is equivalent because the code is redundant, that's a refactoring hint, not a testing task.

## Cost

Mutation runs take roughly (number of mutants × test time). Keep test packages fast, scope with `-m` or `-d`, and run it at milestones (baseline, after the safety net, after the refactor), not after every edit.
