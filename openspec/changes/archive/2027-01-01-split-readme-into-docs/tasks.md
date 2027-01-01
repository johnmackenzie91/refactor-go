# Tasks

Move text from the working-tree `README.md`, not from `HEAD`: it may hold an uncommitted edit to the gremlins limitation. Each new page starts with a level-one heading.

## 1. Create the docs pages

- [x] 1.1 Copy the current `README.md` to a temporary file outside the repository, for the comparison in 3.1. Verify the copy contains `checked against gremlins v0.6.0`.
- [x] 1.2 Create `docs/guard.md` from "How the guard works". Verify it has the three-row hook table and the bold warning about abandoning a refactor partway.
- [x] 1.3 Create `docs/multi-module.md` from "Multi-module repos and custom builds". Verify it has the three pattern examples, the `.go-refactor.json` example and the `build`/`test` table.
- [x] 1.4 Create `docs/helper.md` from "The helper" followed by "Scripts: who runs them and when". Replace the command that runs the helper's tests with a link to `development.md`. Verify it has all six `refactor-tool.sh` commands, the `mutate.sh` usage line and the four-row scripts table.
- [x] 1.5 Create `docs/development.md` from "Try it locally", plus the line `` Run the helper's tests with `cd tool && go test ./...`. `` Verify every command on the page except `claude --plugin-dir .` exits 0 from the repository root, and that `claude --plugin-dir .` offers the `/go-refactor:*` skills.
- [x] 1.6 Create `docs/usage.md` from Quick start steps 3 and 4, "Skills and agents", and "What happens during `/go-refactor:refactor`". Link the "Guard phase" stages to `guard.md` with one sentence. Verify it has the five-row skills table, the seven-stage table and the list of when Claude stops to ask.
- [x] 1.7 Create `docs/limitations.md` from "Known limitations". Verify it has all five bullets and that the gremlins bullet names v0.6.0.

## 2. Shorten the README

- [x] 2.1 Reduce `README.md` to the title and badge, the pitch, and the sections Features, Requirements, Install and Documentation, in that order. Features holds the existing three bullets. Requirements changes only "see Quick start" to "see Install". Verify `grep -n '^## ' README.md` lists exactly those four headings in order.
- [x] 2.2 Write Install as three numbered steps: `/plugin marketplace add …` with the self-hosted URL, `/plugin install go-refactor@johnmackenzie91`, and the optional `go install …/gremlins@latest`. Keep the sentence saying the skills check for go, git and gremlins when they start. Verify the three commands match the copy from 1.1 exactly.
- [x] 2.3 Write Documentation as a list linking all six pages, each with a one-line description. Put `docs/usage.md` first and name `/go-refactor:assess ./...` as the first command to run. Say in the `docs/guard.md` entry that it covers switching the guard off after an abandoned refactor. Verify the list has six links.

## 3. Final check

- [x] 3.1 Verify no content was lost: run `cat README.md docs/*.md | grep -vxFf /dev/stdin <copy from 1.1>`. Every line it prints must be a heading, a Quick start line that was reworded or re-indented, the gremlins line under Requirements, or a line that gained a link.
- [x] 3.2 Verify every relative link in `README.md` and `docs/*.md` points to an existing file, resolved from the folder of the page that contains it.
- [x] 3.3 Verify `claude plugin validate .` passes and `git status --short` shows no changes from this work outside `README.md`, `docs/` and `openspec/`.
