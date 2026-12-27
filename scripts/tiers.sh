#!/usr/bin/env bash
# scripts/tiers.sh — the tier examples (examples/go, the code of the guide
# "Building a CLI on boru": a CLI on each tier, and tier 2 at a terminal)
# and the published libraries on every platform boru supports
# (design/CLI-BASE-LAYER.0.md §8 and the `tiers` item): the examples'
# tests, each example linked for each platform, and every package of every
# library compiled for each platform it is said to build for. CI runs the
# groups as the legs of one job, each under the three-minute ceiling
# (ci.yml, `tiers`); with no group named, every group runs.
#
# Usage: scripts/tiers.sh [group…]
#   native          the examples' tests (make test-module M=examples/go, so
#                   COVER=1 writes their profile), the tests of tiers 0 to 4
#                   and of the terminal example again as linux/386
#                   binaries, which an amd64 Linux host runs as they are,
#                   and the builds for linux/386 and linux/arm
#   darwin-windows  the builds for darwin and windows, amd64 and arm64
#   other           the builds for linux/arm64, freebsd/amd64, js/wasm and
#                   wasip1/wasm
#
# A build, with cgo off, links each example's binary — the binary a builder
# copies to a machine whose C library nobody checked — and compiles every
# package of each published library (the Makefile's PUBLISHED_MODULES but
# the command, cmd/go) that builds for the platform: what the libraries'
# READMEs say they build for, and `packages` below is where it is written
# down. The amd64 Linux the other jobs run on is not built again here.
#
# The terminal example links the terminal module (host/term/go), whose
# line editor is there for Unix and Windows; on the other platforms the
# module has the same API with no terminal behind it, so the example
# links everywhere and reads a script there.
set -euo pipefail
cd "$(dirname "$0")/.."

tiers="tier0 tier1 tier2 tier3 tier4 tier5 terminal"
libs=$(sed -n 's/^PUBLISHED_MODULES := //p' Makefile | tr ' ' '\n' | grep -vx 'cmd/go' | tr '\n' ' ')

# packages MODULE PLATFORM — the package patterns of MODULE that build for
# PLATFORM (goos/goarch), or nothing where none does. Every package of
# every library builds for every platform but:
#   praxis/sqlite/go for wasip1/wasm: the SQLite driver's C library,
#     modernc.org/libc, has no files for it;
#   praxis/sdk/go for linux/386 and linux/arm: voxgig/struct, which the API
#     words' SDK library (voxgig/udk) requires, does not compile for a
#     32-bit platform (it assigns math.MinInt64 to an int); its package
#     model links no udk and builds there;
#   lang/go, which requires both, for all three; and so tier 5, which
#     installs the whole language.
packages() {
  case "$1 $2" in
    "praxis/sqlite/go wasip1/wasm" | "lang/go wasip1/wasm" | "lang/go linux/386" | "lang/go linux/arm") ;;
    "praxis/sdk/go linux/386" | "praxis/sdk/go linux/arm") echo ./model/... ;;
    *) echo ./... ;;
  esac
}

# build PLATFORM — link every example that builds for PLATFORM into a
# scratch directory, and remove it; then compile every package of every
# library that builds for it.
build() {
  local platform=$1 goos=${1%/*} goarch=${1#*/} pkgs="" t m p out
  for t in $tiers; do
    if [ "$t" = tier5 ] && [ -z "$(packages lang/go "$platform")" ]; then
      echo "==> [tiers] $platform: tier5 does not build here (lang/go does not; scripts/tiers.sh says why)"
      continue
    fi
    pkgs="$pkgs ./$t"
  done
  echo "==> [tiers] $platform: link$pkgs"
  out=$(mktemp -d)
  if ! (cd examples/go && CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -o "$out/" $pkgs); then
    rm -rf -- "$out"
    return 1
  fi
  rm -rf -- "$out"
  echo "==> [tiers] $platform: compile the libraries"
  for m in $libs; do
    p=$(packages "$m" "$platform")
    if [ -z "$p" ]; then
      echo "==> [tiers] $platform: $m does not build here (scripts/tiers.sh says why)"
      continue
    fi
    (cd "$m" && CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build $p)
  done
}

group() {
  local p
  case $1 in
    native)
      make --no-print-directory test-module M=examples/go
      echo "==> [tiers] linux/386: test tier0 to tier4 and the terminal example"
      (cd examples/go && GOOS=linux GOARCH=386 go test -count=1 -timeout 10m ./tier0 ./tier1 ./tier2 ./tier3 ./tier4 ./terminal)
      for p in linux/386 linux/arm; do build "$p"; done ;;
    darwin-windows)
      for p in darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do build "$p"; done ;;
    other)
      for p in linux/arm64 freebsd/amd64 js/wasm wasip1/wasm; do build "$p"; done ;;
    *)
      echo "scripts/tiers.sh: unknown group '$1' (native, darwin-windows, other)" >&2
      exit 2 ;;
  esac
}

[ $# -gt 0 ] || set -- native darwin-windows other
for g in "$@"; do group "$g"; done
echo "==> [tiers] ok: $*"
