# Proposal

## Why

The README doesn't show what licence the plugin is under, where to report a problem or how to contribute. The MIT licence and a public issue tracker both exist, but a visitor has to go looking for them.

## What Changes

- **Licence badge**: `README.md` gains an MIT badge after the CI badge, linked to the repository's `LICENSE` file. The image is a static shields.io badge.
- **`CONTRIBUTING.md`**: a new page of about 30 lines at the repository root. It covers reporting a bug, setting up (by linking to `docs/development.md`), the checks to run before a pull request, and the commit message style.
- **Issue links**: `README.md` gains a short "Issues and contributing" section after Documentation. It links to the issue tracker and to `CONTRIBUTING.md`, which also links to the tracker.

Issue links go to the self-hosted tracker, `https://<self-hosted>/go-refactor/issues`. Checked on 2027-01-01:

- The self-hosted tracker is readable without an account. Opening an issue needs one, and the registration page is open, so both pages that link to the tracker say an account is needed.
- The GitHub repository named in `plugin.json` returns 404, so its issue tracker can't be used.

Out of scope:

- The existing CI badge. It points at the same GitHub repository, so its image also returns 404 and it shows as broken beside the new badge. The self-hosted server serves a working one at `https://<self-hosted>/go-refactor/actions/workflows/ci.yml/badge.svg`.
- The GitHub links in `plugin.json` and `marketplace.json`.
- Issue and pull request templates, a code of conduct and a security policy.

## Capabilities

### New Capabilities

None. This is a documentation-only change, so `.openspec.yaml` sets `skip_specs: true`.

### Modified Capabilities

None.

## Impact

- `README.md`: one badge and one short section added.
- `CONTRIBUTING.md`: new file.
- The licence badge image depends on shields.io being available.
- Reporting issues depends on the self-hosted repository staying public and registration staying open.
- No code, scripts, skills, hooks, manifests or CI are affected.
