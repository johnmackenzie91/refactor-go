# Tasks

## 1. Self-hosted marketplace (prerequisite)

- [x] 1.1 With `CLAUDE_CONFIG_DIR` set to an empty temporary folder, run `claude plugin marketplace add https://<self-hosted>/go-refactor.git` and `claude plugin install go-refactor@johnmackenzie91`. Verify both succeed and `claude plugin list` shows `go-refactor` enabled. If either fails, stop before group 2.

## 2. Quick start

- [x] 2.1 In `README.md`, make the marketplace install step 1, using the self-hosted URL, and delete the "Or, from a local clone" sentence with its `claude --plugin-dir /path/to/go-refactor` block. Verify `grep -n '/path/to/go-refactor' README.md` returns nothing and nothing in Quick start needs a clone.
- [x] 2.2 Make the optional `go install …/gremlins@latest` command step 2, remove the `check-deps.sh` line, and state that `/go-refactor:assess` and `/go-refactor:refactor` check for go, git and gremlins when they start. Verify the steps still run 1–4 in order and that the "optional, see Quick start" reference under Requirements still holds.

## 3. Try it locally

- [x] 3.1 Say the commands run from the root of a clone, and add `./scripts/check-deps.sh` there. Verify it exits 0 from the repo root when go and git are installed.
- [x] 3.2 Replace `./go-refactor` with `.` in the validate and `--plugin-dir` commands. Verify `claude plugin validate .` passes from the repo root and that `claude --plugin-dir .` offers the `/go-refactor:*` skills.

## 4. Final check

- [x] 4.1 Verify `grep -n '\./go-refactor' README.md` returns nothing and `git diff --stat -- . ':!openspec'` lists only `README.md`.
