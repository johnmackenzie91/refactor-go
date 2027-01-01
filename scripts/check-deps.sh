#!/usr/bin/env bash
# Reports which tools the go-refactor workflow needs and whether they exist.
ok=1
check() {
  if command -v "$1" >/dev/null 2>&1; then
    printf 'ok       %-9s %s\n' "$1" "$("$1" "$2" 2>&1 | head -n1)"
  else
    printf 'MISSING  %-9s %s\n' "$1" "$3"
    [[ "$4" == required ]] && ok=0
  fi
}
check go "version" "install from https://go.dev/dl/" required
check git "--version" "needed for churn hotspots and diff-scoped mutation" required
check gremlins "--version" "go install github.com/go-gremlins/gremlins/cmd/gremlins@latest (needed for mutation testing)" optional
[[ $ok == 1 ]] || exit 1
