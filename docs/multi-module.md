# Multi-module repos and custom builds

go.mod doesn't have to be at the repository root. Package patterns (`-packages`, `crap` arguments) are written relative to the repository root, and the helper runs each go command from the module that owns the package:

- `./svc/billing` becomes `go test .`, run in `svc/billing` if `svc/billing/go.mod` exists, and `./svc/...` becomes `go test ./...` in `svc/`.
- `./...` at a root without go.mod runs once in every module found below it (skipping `vendor`, `testdata` and dot-dirs).
- After a production edit the hook runs `go build -o /dev/null ./...` in the edited file's module. Under a `go.work` it runs in every workspace module, so broken callers in sibling modules are caught.

To replace the auto-detected commands, commit an optional `.go-refactor.json` at the repository root:

```json
{
  "build": "make build",
  "test": "go test -tags integration ./svc/... ./tool/..."
}
```

| Key | Replaces | Runs |
| --- | --- | --- |
| `build` | the refactor-phase build after each production edit | `sh -c`, from the repo root, 150s timeout |
| `test` | the stop hook's `go test <session packages>` | `sh -c`, from the repo root, 280s timeout |

Both keys are optional, and unknown keys are rejected. The per-package `go test` after every edit always stays automatic, so feedback stays fast. `state start` fails on an invalid config file. Hooks that meet a broken config warn and fall back to auto-detection.
