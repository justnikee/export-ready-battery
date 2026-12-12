#!/usr/bin/env bash
# Deterministic pre-merge gates for the whole monorepo.
# Exit 0 means every selected command exited 0. Go test prints individual skips.
set -u
cd "$(dirname "$0")/.." || exit 1

FAST=0
REQUIRE_POSTGRES=0
for arg in "$@"; do
  case "$arg" in
    --fast) FAST=1 ;;
    --require-postgres) REQUIRE_POSTGRES=1 ;;
    --help|-h)
      printf '%s\n' "Usage: bash scripts/preflight.sh [--fast] [--require-postgres]"
      exit 0 ;;
    *) printf 'Unknown flag: %s\n' "$arg" >&2; exit 2 ;;
  esac
done

FAILED=()

gate() {
  local name="$1" dir="$2"
  shift 2
  echo ""
  echo "=== ${name}"
  if (cd "$dir" && "$@"); then
    echo "=== PASS: ${name}"
  else
    echo "=== FAIL: ${name}"
    FAILED+=("$name")
  fi
}

gate "battery-web vitest" apps/battery-web ./node_modules/.bin/vitest run

if [ "$FAST" -eq 0 ]; then
  gate "battery-web typecheck" apps/battery-web ./node_modules/.bin/tsc --noEmit --incremental false
else
  printf '%s\n' '=== SKIP: battery-web typecheck (--fast)'
fi

if [ "$REQUIRE_POSTGRES" -eq 0 ]; then
  printf '%s\n' '=== PostgreSQL fixtures can skip when tools are absent; use --require-postgres for a full gate.'
fi
gate "battery-api go vet" services/battery-api go vet -mod=readonly ./...
gate "battery-api go test" services/battery-api env PACKLEDGER_REQUIRE_POSTGRES="$REQUIRE_POSTGRES" go test -mod=readonly -count=1 -v ./...

echo ""
echo "========================================"
if [ "${#FAILED[@]}" -eq 0 ]; then
  echo "PREFLIGHT PASS — selected checks exited 0; review any SKIP lines"
  exit 0
else
  echo "PREFLIGHT FAIL — ${#FAILED[@]} gate(s) failed:"
  printf '  - %s\n' "${FAILED[@]}"
  exit 1
fi
