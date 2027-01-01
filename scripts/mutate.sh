#!/usr/bin/env bash
# Runs gremlins on a scoped target and prints a compact JSON summary of
# surviving mutants (full gremlins output goes to .refactor/).
#
# Usage: mutate.sh [-d git-ref] [-m function-match] [-c timeout-coefficient] [-w workers] <package-dir>
#   -d  only mutate code changed since this git ref (gremlins --diff)
#   -m  only report mutants inside functions whose id contains this text
# <package-dir> is relative to the current directory and may sit inside a
# nested module; gremlins runs from that module's root.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
diff_ref="" match="" coeff="" workers=""
while getopts "d:m:c:w:" opt; do
  case "$opt" in
    d) diff_ref="$OPTARG" ;;
    m) match="$OPTARG" ;;
    c) coeff="$OPTARG" ;;
    w) workers="$OPTARG" ;;
    *) sed -n '2,10p' "$0" >&2; exit 2 ;;
  esac
done
shift $((OPTIND - 1))
target="${1:-.}"

if ! command -v gremlins >/dev/null 2>&1; then
  echo "gremlins is not installed. Install with:" >&2
  echo "  go install github.com/go-gremlins/gremlins/cmd/gremlins@latest" >&2
  exit 1
fi

top="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"

# gremlins only finds packages from inside their module, so locate the
# nearest go.mod at or above the target and pass the target relative to it.
if ! target_abs="$(cd "$target" 2>/dev/null && pwd -P)"; then
  echo "mutate.sh: $target is not a directory" >&2
  exit 2
fi
top_abs="$(cd "$top" && pwd -P)"
moddir="$target_abs"
until [[ -f "$moddir/go.mod" ]]; do
  if [[ "$moddir" == "$top_abs" || "$moddir" == "/" ]]; then
    echo "mutate.sh: no go.mod found at or above $target" >&2
    exit 1
  fi
  moddir="$(dirname "$moddir")"
done
rel=".${target_abs#"$moddir"}"

outdir="$top/.refactor"
mkdir -p "$outdir"
printf '*\n' > "$outdir/.gitignore"
stamp="$(date +%Y%m%d-%H%M%S)"
report="$outdir/mutants-$stamp.json"
log="$outdir/gremlins-$stamp.log"

args=(unleash --output "$report")
[[ -n "$diff_ref" ]] && args+=(--diff "$diff_ref")
[[ -n "$coeff" ]] && args+=(--timeout-coefficient "$coeff")
[[ -n "$workers" ]] && args+=(--workers "$workers")
args+=("$rel")

echo "running in $moddir: gremlins ${args[*]}  (log: $log)" >&2
set +e
(cd "$moddir" && gremlins "${args[@]}") >"$log" 2>&1
status=$?
set -e

if [[ ! -s "$report" ]]; then
  echo "gremlins produced no report (exit $status). Last lines of $log:" >&2
  tail -n 30 "$log" >&2
  exit 1
fi
# A non-zero exit with a report usually means a configured threshold was missed.
[[ $status -ne 0 ]] && echo "note: gremlins exited $status; summarising the report anyway" >&2

summary_args=(mutants -report "$report")
[[ -n "$match" ]] && summary_args+=(-match "$match")
"$HERE/refactor-tool.sh" "${summary_args[@]}"
echo "full report: $report" >&2
