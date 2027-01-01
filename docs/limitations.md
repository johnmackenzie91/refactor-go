# Known limitations

- Go only.
- The hooks only see the Edit, Write and MultiEdit tools. Edits made through Bash (`sed -i`, `cat >`) bypass the guard; the skills tell Claude not to do that, but it isn't enforced.
- Phase changes are made by Claude itself through `refactor-tool.sh state phase`, so the guard prevents accidents, not deliberate circumvention. Phase switches are visible in the transcript.
- Mutation testing is checked against gremlins v0.6.0. If another version changes its flags (`--output`, `--diff`, `--timeout-coefficient`, `--workers`), adjust `scripts/mutate.sh`; if it changes its JSON report, adjust `tool/mutants.go`.
- Coverage is statement coverage from `go test -covermode=set`; integration tests behind build tags aren't included unless you pass your own `-coverprofile`.
