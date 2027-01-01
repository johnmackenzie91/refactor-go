# Usage

1. Find a target, then refactor it:

   ```text
   /go-refactor:assess ./...                 # read-only ranked report + a suggested target
   /go-refactor:refactor pricing.Discount    # the guarded refactor loop on that target
   ```

2. Review and commit. Claude suggests two commits, tests first and then the refactor. It doesn't commit unless you ask.

## Skills and agents

| Name | Type | How it's invoked |
| --- | --- | --- |
| `assess` | skill | `/go-refactor:assess [pattern]` (default `./...`), or automatically when you ask things like "where should I refactor?" or "what's the riskiest code here?". Never edits files. |
| `refactor` | skill | Only by typing `/go-refactor:refactor <target>`. Claude can't start it on its own (`disable-model-invocation: true`). `<target>` is a function id substring (`pricing.Discount`) or a package path. |
| `crap-analysis` | reference skill | Loads automatically whenever CRAP, complexity or coverage numbers are being read. Explains the metric, thresholds and helper output. |
| `mutation-testing` | reference skill | Loads automatically when gremlins, mutants or mutation efficacy come up. Explains how to triage and kill survivors. |
| `mutation-runner` | subagent | Claude delegates every mutation run to it so the slow, noisy output stays out of the main conversation. It's read-only and returns a short summary of the survivors. |

## What happens during `/go-refactor:refactor`

| Stage | What Claude does / runs | Guard phase |
| --- | --- | --- |
| 0. Preflight | `check-deps.sh`, `git status --short`, `refactor-tool.sh crap -match <target>` to resolve the target | off |
| 1. Baseline | `refactor-tool.sh state start -target <id> -packages <pkg>`, `refactor-tool.sh crap -out .refactor/baseline.json`, then a mutation run (mutation-runner → `mutate.sh`) | safety-net |
| 2. Safety net | Writes characterisation tests (`_test.go` only) until the surviving mutants in the target are killed or justified, rerunning mutation testing after each batch (up to 3 rounds) | safety-net |
| 3. Plan | Shows you a 2–6 step refactor plan | safety-net |
| 4. Refactor | `refactor-tool.sh state phase refactor`, then one small production edit per step | refactor |
| 5. Verify | `refactor-tool.sh crap -out .refactor/after.json`, `refactor-tool.sh compare -before … -after …`, another mutation run | refactor |
| 6. Finish | `refactor-tool.sh state end`, then a before/after report | off |

[How the guard works](guard.md) explains what each guard phase blocks.

Claude stops and asks you when:

- there are unrelated uncommitted changes
- the target matches more than one function
- gremlins is missing (it can continue with a weaker, coverage-only safety net)
- mutants still survive after 3 rounds
- the refactor would change an exported API
