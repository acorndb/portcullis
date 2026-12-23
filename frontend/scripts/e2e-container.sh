#!/usr/bin/env bash
# Runs the screenshot regression suite (tests/e2e/screenshots*.spec.ts).
# `run` asserts the committed baselines; `update` rewrites them for review.
set -euo pipefail

cd "$(dirname "$0")/.."

mode="${1:-run}"
case "$mode" in
  run)
    exec pnpm exec playwright test \
      tests/e2e/screenshots.spec.ts \
      tests/e2e/screenshots-business.spec.ts
    ;;
  update)
    exec pnpm exec playwright test \
      tests/e2e/screenshots.spec.ts \
      tests/e2e/screenshots-business.spec.ts \
      --update-snapshots
    ;;
  *)
    echo "usage: $0 run|update" >&2
    exit 2
    ;;
esac
