#!/usr/bin/env bash
# Only files deliberately written to this per-command directory are disposable.
set -euo pipefail
if (( $# == 0 )); then echo 'Usage: bash scripts/scratch.sh command [args...]' >&2; exit 2; fi
scratch=$(mktemp -d "${TMPDIR:-/tmp}/frameport.XXXXXXXX")
trap 'rm -rf -- "$scratch"' EXIT
export FP_SCRATCH="$scratch"
"$@"
