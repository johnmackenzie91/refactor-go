#!/usr/bin/env bash
# Entry point for Claude Code hooks. Exits immediately unless a refactor
# session is active, so the plugin costs nothing in ordinary sessions.
PROJECT="${CLAUDE_PROJECT_DIR:-$PWD}"
TOP="$(git -C "$PROJECT" rev-parse --show-toplevel 2>/dev/null || echo "$PROJECT")"
[[ -f "$TOP/.refactor/state.json" ]] || exit 0
exec "$(dirname "${BASH_SOURCE[0]}")/refactor-tool.sh" hook "$@"
