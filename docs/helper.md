# The helper

`tool/` is a stdlib-only Go program, run through `scripts/refactor-tool.sh`:

```
refactor-tool.sh crap      [-format text] [-top N] [-match id] [-out file.json] [-coverprofile f] [pkgs]
refactor-tool.sh hotspots  [-since "6 months ago"] [same flags] [pkgs]
refactor-tool.sh compare   -before a.json -after b.json [-match id]
refactor-tool.sh mutants   -report gremlins.json [-match id]
refactor-tool.sh state     start -target id -packages ./pkg | phase safety-net|refactor | show | end
refactor-tool.sh hook      pre-edit|post-edit|stop
```

`mutate.sh` wraps gremlins: `mutate.sh [-m function-match] [-d git-ref] [-c timeout-coeff] [-w workers] <package-dir>`.

To run the helper's tests, see [Development](development.md).

## Scripts: who runs them and when

You rarely run these yourself. Claude and the hooks call them.

| Script | Run by | When |
| --- | --- | --- |
| `scripts/check-deps.sh` | you, or Claude | Before first use, and in the preflight of `assess` and `refactor`. Exits non-zero if go or git is missing. |
| `scripts/refactor-tool.sh` | Claude (via Bash), and `hook.sh` | Every `crap` / `hotspots` / `compare` / `mutants` / `state` command. The first call builds the helper from `tool/` and caches it in `~/.cache/go-refactor`. |
| `scripts/mutate.sh` | the `mutation-runner` subagent | At baseline, after each batch of safety-net tests, and at verify. Writes the full gremlins log and report to `.refactor/`. |
| `scripts/hook.sh` | Claude Code hooks (`hooks/hooks.json`) | Before and after every Edit/Write/MultiEdit, and when Claude tries to stop. It exits immediately unless `.refactor/state.json` exists. |
