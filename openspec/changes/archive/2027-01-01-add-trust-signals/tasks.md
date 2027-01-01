# Tasks

"The tracker" below means `https://<self-hosted>/go-refactor/issues`. Run commands from the repository root.

## 1. CONTRIBUTING.md

- [x] 1.1 Create `CONTRIBUTING.md` with a level-one heading and a "Reporting a bug" section. Link to the tracker and say that opening an issue needs an account on that self-hosted server, which anyone can register. Ask for the plugin version, the command that was run, what happened and what was expected, and the output of `claude --version`, `go version` and, for mutation testing problems, `gremlins --version`. Verify the tracker link returns 200 without signing in and that each listed version command runs.
- [x] 1.2 Add a "Making a change" section. Suggest opening an issue before starting a large change, and link to `docs/development.md` for setup instead of repeating it. List the checks to run before opening a pull request against `main`: `go vet ./...` and `go test -race ./...` from `tool/`, then `shellcheck scripts/*.sh` and `claude plugin validate .` from the repository root. Say that CI runs the first three. Verify those three match `<self-hosted CI>/workflows/ci.yml` and that all four commands exit 0. shellcheck wasn't installed on this machine when the plan was written, so install it first or report that check as not run.
- [x] 1.3 In the same section, ask for tests with any change to the helper in `tool/`, and for commit messages in the style the history already uses, with one real example such as `fix(scripts): quote shell arguments flagged by shellcheck`. Verify the example appears in `git log --format=%s` and that the whole file is no longer than 40 lines.

## 2. README.md

- [x] 2.1 Add `[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)` on the line directly below the CI badge. Leave the CI badge as it is. Verify the image URL returns 200 with an SVG content type and that `LICENSE` exists and starts with "MIT License".
- [x] 2.2 Add an "Issues and contributing" section after Documentation, in two sentences at most: report bugs and request features on the tracker (linked, noting that a self-hosted account is needed), and see `CONTRIBUTING.md` (linked) before sending a change. Verify it is the last section and that both links resolve.

## 3. Final check

- [x] 3.1 Verify every relative link in `README.md` and `CONTRIBUTING.md` points to an existing file, and that `git status --short` shows no changes from this work outside `README.md`, `CONTRIBUTING.md` and `openspec/`.
