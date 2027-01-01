# Proposal

## Why

The README tells readers to run commands against `./go-refactor`, but the plugin lives at the repository root, so that folder doesn't exist and the commands fail (`claude plugin validate ./go-refactor` exits 1 with "File not found"). The first of them is in step 1 of Quick start, before the reader has installed or cloned anything.

The marketplace commands in Quick start don't work for the public either. They install from `github.com/johnmackenzie91/golang-refactor-claude-code-plugin`, which isn't publicly reachable (checked 2027-01-01); the plugin does install without credentials from the self-hosted repository.

## What Changes

- Quick start begins with installing the plugin from the self-hosted marketplace URL, `https://<self-hosted>/go-refactor.git`. The local-clone alternative (`claude --plugin-dir /path/to/go-refactor`) is removed. Installing the optional gremlins tool becomes step 2.
- `./go-refactor/scripts/check-deps.sh` is removed from Quick start. Marketplace users have no local checkout to run it from, and the `assess` and `refactor` skills already run it in their preflight. Quick start says so instead.
- "Try it locally" uses paths that work from the root of a clone: `./scripts/check-deps.sh`, `claude plugin validate .` and `claude --plugin-dir .`. It says to run them from there.

Out of scope: moving the plugin into a `go-refactor/` folder, changing any script, skill or manifest, publishing on GitHub, the GitHub links in `plugin.json`, and the README's CI badge, which points at GitHub and needs a workflow in `.github/workflows/` (the repo only has `<self-hosted CI>/workflows/`).

## Capabilities

### New Capabilities

None. This is a documentation-only change, so `.openspec.yaml` sets `skip_specs: true`.

### Modified Capabilities

None.

## Impact

- `README.md`: the "Quick start" and "Try it locally" sections.
- Installing depends on the self-hosted repository staying publicly readable.
- No code, hooks, skills, manifests or CI are affected.
