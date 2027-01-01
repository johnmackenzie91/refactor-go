# Proposal

## Why

The README and `tool/go.mod` promise Go 1.21 or newer, but `TestPostEditNoGoFiles` fails on Go 1.21.13, which makes that promise look false. The cause is the test, not the post-edit hook: its temporary module declares `go 1.22`, so Go 1.21 refuses to run there (`go.mod requires go >= 1.22`) and the hook correctly reports the failure.

Checked on 2027-01-01 with scratch copies:

| Fixtures declare | Go 1.21.13 | Go 1.22.12 |
| --- | --- | --- |
| `go 1.22` (today) | `TestPostEditNoGoFiles` fails | pass |
| `go 1.21` | pass | pass |

For folders with no buildable Go files, both versions print the same messages, and the hook already recognises them.

## What Changes

- The three temporary modules in `tool/hooks_test.go` that declare `go 1.22` declare `go 1.21`, matching `tool/go.mod` and the fixtures in the other test files. They are in `TestPostEditNoGoFiles`, `TestPostEditTimesOut` and `TestBuildAfterEditHonoursDeadline`. Only the first fails today; the other two expect a failure, so they pass on Go 1.21 whatever the module declares.

The stated minimum stays at Go 1.21.

Out of scope: raising the minimum to 1.22 (considered, but nothing in the helper needs it), changing the hook, and adding Go 1.21 to CI. CI tests only the version in `go.work`, so it would not catch a similar regression.

## Capabilities

### New Capabilities

None. Only test fixtures change, so `.openspec.yaml` sets `skip_specs: true`.

### Modified Capabilities

None.

## Impact

- `tool/hooks_test.go`: three fixture strings.
- `scripts/refactor-tool.sh` includes test files in its cache key, so the helper is rebuilt once on next use.
- No README, `go.mod`, hook, script or CI changes.
