#!/usr/bin/env bash
# scripts/install-lint.sh — golangci-lint, for CI (.github/actions/setup).
#
#   scripts/install-lint.sh VERSION DIR     e.g. v2.14.0 ~/.cache/boru-lint
#
# Leaves DIR/golangci-lint at VERSION, from the first of three sources
# that has it, so that no one host's bad minute fails a job:
#
#   1. DIR itself     the binary is there and says it is that version (CI
#                     keeps DIR in a cache keyed by the version): nothing
#                     is fetched.
#   2. the release    the project's own archive for this system, through
#                     scripts/fetch-pinned.sh: fetched only if this
#                     repository holds its checksum
#                     (scripts/pinned-checksums.txt), and installed only
#                     if it is that file.
#   3. the Go proxy   `go install` at the same version: built from source,
#                     a minute and more, but through another host and its
#                     checksum database.
#
# No other project's script is fetched and run (scripts/fetch-pinned.sh
# says what was, and what came of it).
#
#   LINT_RELEASES=<url>   where the archives are (default: the project's
#                         releases). The checksums are listed by URL, so
#                         archives anywhere else need lines of their own.
#
# test/go/docexamples/installlint_test.go runs a copy of this script, of
# fetch-pinned.sh and of with-heartbeat.sh beside a checksum list of its
# own, against a local release.
set -uo pipefail

if [ $# -ne 2 ]; then
  echo "usage: scripts/install-lint.sh VERSION DIR" >&2
  exit 2
fi
version=$1
dir=$2
case "$version" in
  v[0-9]*.[0-9]*.[0-9]*) ;;
  *) echo "install-lint: '$version' is not a version (vMAJOR.MINOR.PATCH)" >&2; exit 2 ;;
esac
number=${version#v}
releases=${LINT_RELEASES:-https://github.com/golangci/golangci-lint/releases/download}

# has_version — DIR's binary runs, and says it is this version.
has_version() {
  local says
  [ -x "$dir/golangci-lint" ] || return 1
  says=$("$dir/golangci-lint" version 2> /dev/null) || return 1
  case "$says" in
    *"version $number "*) return 0 ;;
  esac
  return 1
}

# from_release — the release's archive for this system, as pinned, and its
# binary put in DIR.
from_release() {
  local system machine archive tmp
  system=$(uname -s | tr '[:upper:]' '[:lower:]')
  machine=$(uname -m)
  case "$machine" in
    x86_64) machine=amd64 ;;
    aarch64) machine=arm64 ;;
  esac
  archive="golangci-lint-$number-$system-$machine.tar.gz"
  tmp=$(mktemp -d) || return 1
  if ! bash "$(dirname "$0")/fetch-pinned.sh" "$releases/$version/$archive" "$tmp/$archive"; then
    rm -rf -- "$tmp"
    return 1
  fi
  if ! tar -xzf "$tmp/$archive" -C "$tmp" || ! mkdir -p "$dir" ||
     ! mv -f -- "$tmp/${archive%.tar.gz}/golangci-lint" "$dir/golangci-lint"; then
    echo "install-lint: $archive could not be unpacked into $dir" >&2
    rm -rf -- "$tmp"
    return 1
  fi
  rm -rf -- "$tmp"
}

# from_proxy — built from source at the same version. With nothing of it
# built before, that is over a minute in which the go command says
# nothing, so the heartbeat says the build still runs (AGENTS.md,
# "Transient tasks report progress").
from_proxy() {
  local bin
  mkdir -p "$dir" && bin=$(cd "$dir" && pwd) || return 1
  GOBIN=$bin GOFLAGS='' GOWORK=off \
    bash "$(dirname "$0")/with-heartbeat.sh" "install-lint: building golangci-lint $version" \
    go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$version"
}

if has_version; then
  echo "==> install-lint: golangci-lint $version is in $dir already"
  exit 0
fi
if from_release && has_version; then
  echo "==> install-lint: golangci-lint $version from its release"
  exit 0
fi
echo "==> install-lint: not from the release; building $version from source through the Go proxy" >&2
if from_proxy && has_version; then
  echo "==> install-lint: golangci-lint $version built from source through the Go proxy"
  exit 0
fi
echo "install-lint: golangci-lint $version could not be installed" >&2
exit 1
