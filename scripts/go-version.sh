#!/usr/bin/env bash
# scripts/go-version.sh — the Go release CI builds with.
#
# The modules' minimum Go is the `go` directive of lang/go/go.mod; every
# go.mod of the workspace and go.work itself carry the same one
# (test/go/docexamples, TestOneGoDirective). CI builds with the NEWEST
# PATCH RELEASE of that line — `go 1.27.0` gives `1.27.x`, which
# actions/setup-go resolves against the published releases
# (check-latest) — for two reasons:
#
#   - it is what a builder who keeps their toolchain patched compiles
#     with, so it is the toolchain worth testing on every change;
#   - the standard library the vulnerability gate reads (scripts/vuln.sh)
#     then has every fix its line has, and what the gate still lists
#     there is a real signal: the line has gone out of support.
#
# The exact minimum is built and tested as well: the floor leg of
# .github/workflows/platforms.yml, the daily full suite and the nightly
# coverage run install the directive itself (go-version-file).
#
#   scripts/go-version.sh         1.27.x   what CI installs
#   scripts/go-version.sh exact   1.27.0   the minimum, as go.mod states it
set -euo pipefail
cd "$(dirname "$0")/.."

exact=$(sed -n 's/^go \([0-9][0-9]*\.[0-9][0-9]*\(\.[0-9][0-9]*\)\{0,1\}\)[[:space:]]*$/\1/p' lang/go/go.mod)
[ -n "$exact" ] || { echo "scripts/go-version.sh: no go directive in lang/go/go.mod" >&2; exit 1; }

case "${1:-}" in
  '')    echo "$exact" | sed 's/^\([0-9][0-9]*\.[0-9][0-9]*\).*/\1.x/' ;;
  exact) echo "$exact" ;;
  *)     echo "usage: scripts/go-version.sh [exact]" >&2; exit 2 ;;
esac
