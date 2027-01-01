# Tasks

## 1. Test fixtures

- [x] 1.1 In `tool/hooks_test.go`, change `go 1.22` to `go 1.21` in the temporary `go.mod` of `TestPostEditNoGoFiles`, `TestPostEditTimesOut` and `TestBuildAfterEditHonoursDeadline`. Verify `grep -n 'go 1\.22' tool/*_test.go` returns nothing.

## 2. Final check

- [x] 2.1 From `tool/`, run `GOWORK=off GOTOOLCHAIN=<version> go test -count=1 ./...` with `go1.21.13` and `go1.22.12` (`GOWORK=off` because `go.work` requires 1.27.4). The runs are independent, so run them at the same time. Verify both pass.
- [x] 2.2 From `tool/`, run the CI checks on the pinned toolchain: `go vet ./...` and `go test -race ./...`. Verify both pass.
- [x] 2.3 Verify `git diff --stat -- . ':!openspec'` lists only `tool/hooks_test.go`, with three lines changed.
