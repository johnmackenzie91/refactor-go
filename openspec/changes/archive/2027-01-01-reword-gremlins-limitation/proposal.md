# Proposal

## Why

"Known limitations" in the README says the gremlins JSON schema and flags are "assumed from current gremlins releases". They have now been checked, so the wording makes working behaviour sound like a guess. It also points readers only to `scripts/mutate.sh`, although the JSON report is parsed in `tool/mutants.go`.

Checked on 2027-01-01 against gremlins v0.6.0:

- `gremlins unleash --help` lists `--output`, `--diff`, `--timeout-coefficient` and `--workers`.
- `scripts/mutate.sh` ran successfully on a scratch module with all four flags, and its summary matched the gremlins report.
- Every JSON field and status string that `tool/mutants.go` reads exists in the v0.6.0 source.

## What Changes

- The gremlins bullet under "Known limitations" in `README.md` is replaced with:

  > - Mutation testing is checked against gremlins v0.6.0. If another version changes its flags (`--output`, `--diff`, `--timeout-coefficient`, `--workers`), adjust `scripts/mutate.sh`; if it changes its JSON report, adjust `tool/mutants.go`.

The bullet stays because the real limitation remains: the install command uses `@latest`, and nothing checks the gremlins version.

Out of scope: pinning gremlins in the install commands, adding a version check to `check-deps.sh`, and changing `mutate.sh` or the report parser.

## Capabilities

### New Capabilities

None. This is a documentation-only change, so `.openspec.yaml` sets `skip_specs: true`.

### Modified Capabilities

None.

## Impact

- `README.md`: one bullet under "Known limitations".
- No code, scripts, skills, manifests or CI are affected.
