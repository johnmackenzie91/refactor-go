---
name: assess
description: Read-only refactoring assessment for Go code. Ranks functions by CRAP score (complexity × lack of coverage) weighted by recent git churn and explains which ones need tests, which need refactoring, and where to start. Use when the user asks where to refactor, what the riskiest or most complex Go code is, for a code-health or tech-debt overview of a Go repository, or runs /go-refactor:assess.
argument-hint: "[package pattern, default ./...]"
---

# Refactoring assessment (read-only)

Scope: `$ARGUMENTS` (use `./...` if empty). **Do not edit any files** during an assessment.

1. Run `${CLAUDE_PLUGIN_ROOT}/scripts/check-deps.sh`. Go and git are needed here; gremlins is not.
2. Rank by risk and churn:
   ```bash
   ${CLAUDE_PLUGIN_ROOT}/scripts/refactor-tool.sh hotspots -format text -top 15 <scope>
   ```
   If git history is missing or shallow, use `refactor-tool.sh crap -format text -top 15 <scope>` instead and say churn wasn't available. If the tests fail, the tool refuses to score; report the failure rather than working around it.
3. Read the top 3–5 functions before commenting on them, and classify each (see the `crap-analysis` skill):
   - **Needs tests first**: high CRAP mostly from low coverage, moderate cognitive complexity. Cheapest win.
   - **Needs refactoring**: high cognitive complexity (deep nesting, tangled conditions), whatever the coverage.
   - **Leave alone**: high cyclomatic but low cognitive (a flat switch or dispatch table), or high CRAP with zero churn, unless the user says otherwise.
4. Reply with a short ranked list: function, location, CRAP / cyclomatic / cognitive / coverage / churn, the classification and a one-line reason. Then recommend one starting point and the command for it, e.g. `/go-refactor:refactor pricing.Discount`.

Only run mutation testing during an assessment if the user asks, and then only on a single package via the mutation-runner subagent; it is slow.
