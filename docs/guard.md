# How the guard works

`/go-refactor:refactor` creates `.refactor/state.json` in the repository (the directory gitignores itself). While it exists:

| Hook | Behaviour |
| --- | --- |
| PreToolUse (Edit/Write/MultiEdit) | **safety-net** phase: blocks edits to non-test `.go` files. **refactor** phase: blocks edits to `_test.go` files. |
| PostToolUse (Edit/Write/MultiEdit) | Runs `go test` for the edited file's package. In the refactor phase it also builds the edited module, or every workspace module under a `go.work` (or runs your configured `build`). Failures are fed back to Claude. |
| Stop | Refuses to finish while the session's packages fail (once per turn, to avoid loops). Runs `go test` per module, or your configured `test`. |

Without a state file every hook exits immediately, so the plugin costs nothing in normal sessions. `refactor-tool.sh state end` (or deleting `.refactor/state.json`) switches it off. **If you abandon a refactor partway, do one of these**, otherwise the hooks stay active in that project.
