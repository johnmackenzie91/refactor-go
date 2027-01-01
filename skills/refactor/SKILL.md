---
name: refactor
description: Guarded, metrics-driven refactor of a Go function or package. Pins current behaviour with characterisation tests until mutation testing shows the safety net holds, then refactors in small steps while hooks run the tests after every edit and stop tests and production code changing in the same phase. Use when the user runs /go-refactor:refactor or explicitly asks for a safe, CRAP- or mutation-guided refactor of Go code.
argument-hint: "<function id substring, e.g. pricing.Discount, or a package path>"
disable-model-invocation: true
---

# Guarded Go refactor

Target: **$ARGUMENTS**

The helper is `${CLAUDE_PLUGIN_ROOT}/scripts/refactor-tool.sh` (written as `refactor-tool.sh` below; always call it by its full path through Bash). Read the `crap-analysis` and `mutation-testing` skills of this plugin for how to interpret their output.

The session has two phases, and hooks enforce them while it is active:

- **safety-net**: only `_test.go` files may be edited. Production edits are blocked.
- **refactor**: only production code may be edited. Test edits are blocked.

After every Edit/Write to a `.go` file a hook runs that package's tests (and `go build ./...` in the refactor phase) and reports failures to you. A Stop hook refuses to finish while the session's packages fail. Hooks only see the Edit, Write and MultiEdit tools, so **never change Go files through Bash** (`sed -i`, `cat >`, `gofmt -w`, `go fix`): that silently bypasses the guard.

## 0. Preflight

1. Run `${CLAUDE_PLUGIN_ROOT}/scripts/check-deps.sh`. If gremlins is missing, give the user the install command and ask whether to continue without mutation testing (coverage-only safety net is weaker; say so).
2. Run `git status --short`. If there are unrelated uncommitted changes, tell the user, because they will be mixed into the refactor diff, and ask how to proceed.
3. Resolve the target. Run `refactor-tool.sh crap -format text -match "<target>" <pkg pattern>`. If it matches several functions, ask which one. Note the package directory (e.g. `./internal/pricing`).

## 1. Start the session and record a baseline

```bash
refactor-tool.sh state start -target "<full function id>" -packages "./internal/pricing"
refactor-tool.sh crap -out .refactor/baseline.json -match "<target>" -format text ./internal/pricing
```

Give `-packages` and the `crap` patterns relative to the repository root, even when go.mod sits in a subdirectory or the repo holds several modules (e.g. `./services/billing/...`). The helper runs each go command from the right module. If `state start` reports an invalid `.go-refactor.json`, show the error to the user; don't edit that file yourself.

`-out` stores the whole package (needed later, because extracted helpers show up as new functions); `-match` only filters what is printed.

Then delegate a mutation run to the **mutation-runner** subagent with the package directory and the target as the match. Keep its summary: mutant counts, efficacy and the survivor list.

## 2. Safety net (phase: safety-net)

Goal: every LIVED and NOT COVERED mutant inside the target function is either killed by a test or explicitly justified as equivalent.

- Write **characterisation tests**: assert what the code does today, not what you think it should do. If current behaviour looks like a bug, still pin it, mark the case with a `// current behaviour; possible bug:` comment, and tell the user. Fixing it is a separate change.
- Kill mutants through observable behaviour (return values, errors, side effects visible through the API). Do not reach into internals just to make a mutant die.
- Prefer table-driven tests in the package's existing style. Use the package's existing test helpers and assertion library; don't introduce new dependencies.
- Re-run the mutation-runner scoped to the target after each batch of tests. Stop after three rounds: list what still survives with your classification (equivalent / not worth testing / needs the user's judgement) and ask the user whether to proceed.

When done, re-run `refactor-tool.sh crap -match "<target>" -format text <pkg>` to confirm coverage rose. This is a natural checkpoint: suggest the user commits the tests on their own. Do not commit unless the user has asked you to.

## 3. Plan the refactor

Before switching phase, write a short plan (shown to the user):

- What drives the complexity. High **cognitive** relative to cyclomatic means nesting and tangled control flow; high cyclomatic with low cognitive usually means a flat switch, which may already be fine.
- 2–6 concrete steps, each small enough to be verified on its own.
- Whether any **exported** identifier, signature or behaviour visible outside the package would change. If so, stop and get the user's agreement first.

## 4. Refactor (phase: refactor)

```bash
refactor-tool.sh state phase refactor
```

Make one step per edit and let the hook verify it. If the hook reports failing tests, fix that before anything else; if the cause isn't clear within two attempts, undo the step by editing the code back to its previous form and try a different step.

Moves that usually pay off in Go:

- Guard clauses and early returns instead of nested `if`/`else`.
- Extract cohesive, well-named functions (a rule, a calculation, a validation), especially ones that are pure.
- Replace boolean flag parameters with separate functions or a small options type.
- Replace an `if`/`else if` ladder over one value with a `switch`, or a lookup table when the branches are pure data.
- Split a function that does several jobs (parse, validate, act) into those jobs.
- Lean on the standard library where it already says the thing (`min`/`max`, `slices`, `strings.Cut`, `errors.Join`).

Things that game the metrics without helping, so avoid them:

- Mechanically chopping a function into `helper1/helper2` pieces with weak names, or functions with long parameter lists that just pass state around.
- New interfaces, generics or abstraction layers with one implementation.
- Hiding branches inside closures or maps of funcs to lower the score.
- Renaming or reordering things that aren't part of the plan; it makes review harder.

Readability is the goal; a lower score with worse names is a failed refactor.

## 5. Verify

```bash
refactor-tool.sh crap -out .refactor/after.json -top 0 ./internal/pricing > /dev/null
refactor-tool.sh compare -before .refactor/baseline.json -after .refactor/after.json
```

Then run the mutation-runner again on the package (match the original target and also check the extracted helpers by name).

Success criteria:

1. All tests pass (the hooks have been checking, but confirm with `go test` on the package).
2. The target's CRAP is below the threshold (30 by default) or clearly reduced, and **max CRAP** and **over_threshold** did not increase. `total_crap` often rises when you extract functions because every function carries a floor of its own complexity; do not treat that as a regression.
3. Mutation efficacy for the original code paths did not drop. New survivors in extracted helpers are expected occasionally: report them, and if the user wants, switch back to the safety-net phase to cover them (adding tests after the refactor is fine).
4. No exported API change unless agreed.

## 6. Finish

```bash
refactor-tool.sh state end
```

Report to the user, briefly:

- Before/after for the target and any new functions (CRAP, cyclomatic, cognitive, coverage), plus the compare verdict.
- Mutation results before and after, and any mutants left alive with the reason.
- Suspected bugs you pinned rather than fixed.
- Suggested commit split (tests first, then the refactor) if they have not committed yet.

If the user abandons the session partway, still run `state end`, otherwise the hooks stay active in this project.
