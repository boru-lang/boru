#!/usr/bin/env bash
# scripts/release-verify.sh — install the released CLI from outside the
# repository, the way a user does, and run it (RELEASING.md).
#
#   scripts/release-verify.sh [VERSION]    default: the newest cmd/go tag
#                                          where the release is
#
#   RELEASE_REPO=<directory>   where the release is, when it is not on
#                              GitHub: a repository on this machine — the
#                              release as scripts/release.sh built it,
#                              before it pushes anything, or the scratch
#                              remote of scripts/release-rehearsal.sh.
#   RELEASE_MODCACHE=<dir>     with RELEASE_REPO: the module cache to use,
#                              one that read the release from the same
#                              repository (the release script's own), so
#                              that nothing is unpacked twice.
#
# An install by version, from an empty directory: the go command then
# reads no go.mod and no workspace around it, so nothing in the checkout
# can stand in for the published modules, and a go.mod that still carries
# a replace, or pins a sibling version that was never tagged, fails here
# as it would for a user. This repository's modules are read straight from
# the repository, by the go command's own VCS code — no proxy and no
# checksum database, each of which fetches a new version on its first
# request, so that a tag just pushed may not be there yet. Read from a
# repository on this machine they go into a module cache of the run's own:
# in the machine's, a version that is never pushed would stand in for the
# real one for good.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "release-verify: $*" >&2; exit 1; }

# The repository's module path is the command's, less its directory.
path=$( ( cd cmd/go && go mod edit -json ) \
          | sed -n 's/^[[:space:]]*"Path": "\([^"]*\)".*$/\1/p' | sed -n 1p)
repo_path=${path%/cmd/go}

where=${RELEASE_REPO:-origin}
version=${1:-}
if [ -z "$version" ]; then
  tags=$(git ls-remote "$where" 'refs/tags/cmd/go/v*') || fail "the tags of $where cannot be read"
  version=$(awk '{ print substr($2, length("refs/tags/cmd/go/v") + 1) }' <<< "$tags" \
              | grep -E '^[0-9]+\.[0-9]+\.[0-9]+$' | sort -t. -k1,1n -k2,2n -k3,3n | tail -1) || true
  [ -n "$version" ] || fail "no cmd/go tag to verify in $where"
  version=v$version
fi

tmp=$(mktemp -d "${TMPDIR:-/tmp}/boru-verify.XXXXXX")
tmp=$(cd "$tmp" && pwd -P)
trap 'rm -rf -- "$tmp"' EXIT
mkdir "$tmp/empty"

# as_a_user <command…> — run it in the empty directory, with this
# repository's modules read from where the release is. With a module cache
# of the run's own, every other module comes from the machine's downloads
# where it has them: they are asked for before the cache is named anew.
have=$(go env GOMODCACHE)
proxy=$(go env GOPROXY)
as_a_user() {
  local repo
  if [ -n "${RELEASE_REPO:-}" ]; then
    repo=$(cd "$RELEASE_REPO" && pwd -P)
    ( cd "$tmp/empty" &&
      GOFLAGS=-modcacherw GOBIN="$tmp/bin" \
      GOPRIVATE="$repo_path" GONOPROXY="$repo_path" GONOSUMDB="$repo_path" \
      GOMODCACHE="${RELEASE_MODCACHE:-$tmp/modcache}" GOPROXY="file://$have/cache/download,$proxy" \
      GIT_CONFIG_COUNT=1 \
      GIT_CONFIG_KEY_0="url.file://$repo.insteadOf" GIT_CONFIG_VALUE_0="https://$repo_path" \
      "$@" )
  else
    ( cd "$tmp/empty" &&
      GOFLAGS='' GOBIN="$tmp/bin" \
      GOPRIVATE="$repo_path" GONOPROXY="$repo_path" GONOSUMDB="$repo_path" \
      "$@" )
  fi
}

# -trimpath: the build is the same, less the directories it was built in —
# so that a second check, from another module cache, builds nothing again.
# The go command names every module it reads and then builds in silence,
# a minute of it with nothing built before: its words are kept for a
# failure, and the heartbeat says the build still runs.
# shellcheck disable=SC2016 # the inner shell expands its own arguments
if ! as_a_user bash "$PWD/scripts/with-heartbeat.sh" "release-verify: installing boru $version" \
       sh -c 'exec "$@" 2> "$0"' "$tmp/install.log" \
       go install -trimpath "$repo_path/cmd/go/boru@$version"; then
  cat "$tmp/install.log" >&2
  fail "boru $version does not install from $where"
fi
says=$("$tmp/bin/boru" -version) || fail "boru $version, installed, does not run: 'boru -version' failed"
case "$says" in
  *"${version#v}"*) ;;
  *) fail "boru installed at $version says its version is '$says'" ;;
esac
"$tmp/bin/boru" help > /dev/null || fail "boru $version, installed, does not run: 'boru help' failed"
echo "release-verify: boru $version installs from outside the repository and runs ($says)"
