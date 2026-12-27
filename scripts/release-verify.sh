#!/usr/bin/env bash
# scripts/release-verify.sh — check a release from outside the repository,
# as the people who use it meet it (RELEASING.md).
#
#   scripts/release-verify.sh [VERSION]    the command's version (default:
#                                          the newest cmd/go tag where the
#                                          release is)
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
# Three checks:
#
#   the command    installed by its version, the way a user installs it,
#                  and run: it says the version released.
#   the modules    every published module, at the tag this release gave
#                  it: fetched, and there with its LICENSE file (pkg.go.dev
#                  shows no documentation for a module without one); then
#                  required by a module that has nothing else, and every
#                  package of it built there. A module in the module cache
#                  is not the directory it was in the repository: it has
#                  no file from beside it, its replaces count for nothing,
#                  and the siblings it gets are the ones its go.mod names.
#   the examples   examples/go as the release has it — the programs a host
#                  is written after — with each directory beside it
#                  replaced by the published module: every one builds, to
#                  a program, go vet passes them, and their own tests
#                  pass.
#
# Each runs in a directory that has no go.mod and no workspace around it
# but what the check puts there, so nothing in the checkout can stand in
# for a published module, and a go.mod that still carries a replace, or
# pins a sibling version that was never tagged, fails here as it would for
# a user. This repository's modules are read straight from the repository,
# by the go command's own VCS code — no proxy and no checksum database,
# each of which fetches a new version on its first request, so that a tag
# just pushed may not be there yet. Read from a repository on this machine
# they go into a module cache of the run's own: in the machine's, a version
# that is never pushed would stand in for the real one for good.
#
# Which tags are the release's: the command's is the one named, and a
# module's is its highest among the commits that the command's tag has and
# the release before it has not — the release's own commits, and main's
# since the last one. A module's tag from an earlier release is not this
# one's, however new the command: a release tags every module.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD

fail() { echo "release-verify: $*" >&2; exit 1; }

# paths <directory> — every module path the go.mod there names, its own
# first.
paths() {
  ( cd "$1" && go mod edit -json ) \
    | sed -n 's/^[[:space:]]*"Path": "\([^"]*\)".*$/\1/p'
}
# The repository's module path is the command's, less its directory.
path=$(paths cmd/go | sed -n 1p)
repo_path=${path%/cmd/go}

where=${RELEASE_REPO:-origin}

# ---- the release ---------------------------------------------------------
# Every tag where the release is, with the commit it names: an annotated
# tag's is the commit it points at.
listed=$(git ls-remote "$where" 'refs/tags/*') || fail "the tags of $where cannot be read"
tags=$(awk '{ name = substr($2, length("refs/tags/") + 1)
              peeled = (substr(name, length(name) - 2) == "^{}")
              if (peeled) name = substr(name, 1, length(name) - 3)
              if (!(name in seen)) { seen[name] = 1; names[++n] = name }
              if (peeled || !(name in commit)) commit[name] = $1 }
            END { for (i = 1; i <= n; i++) print names[i], commit[names[i]] }' <<< "$listed")

# versions <module> — "<X.Y.Z> <commit>" for each of its vX.Y.Z tags, the
# highest first. The numbers are compared as numbers: v0.3.10 is after
# v0.3.9. A tag that is no release (v0.5.0-rc.1) is left aside.
VERSION='(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)'
versions() {
  awk -v p="$1/v" 'index($1, p) == 1 { print substr($1, length(p) + 1), $2 }' <<< "$tags" \
    | grep -E "^$VERSION " | sort -t. -k1,1nr -k2,2nr -k3,3nr || true
}

version=${1:-}
if [ -z "$version" ]; then
  version=$(versions cmd/go | sed -n '1s/ .*$//p')
  [ -n "$version" ] || fail "no cmd/go tag to verify in $where"
fi
version=v${version#v}
at=$(versions cmd/go | awk -v v="${version#v}" '$1 == v { print $2 }')
[ -n "$at" ] || fail "$where has no release tagged cmd/go/$version"

tmp=$(mktemp -d "${TMPDIR:-/tmp}/boru-verify.XXXXXX")
tmp=$(cd "$tmp" && pwd -P)
trap 'rm -rf -- "$tmp"' EXIT
mkdir "$tmp/empty" "$tmp/requires" "$tmp/consumer"

# What a release holds is read from its commits: in the repository itself
# where that is on this machine, and otherwise in this checkout, which
# fetches the command's tag — as a commit, under no name: no tag and no
# branch of the checkout is made or moved.
if [ -n "${RELEASE_REPO:-}" ]; then
  repo=$(cd "$RELEASE_REPO" && pwd -P)
else
  repo=$ROOT
  git fetch --quiet --no-tags "$where" "refs/tags/cmd/go/$version" \
    || fail "cmd/go/$version could not be fetched from $where"
fi
released() { git -C "$repo" "$@"; }

# The release before this one: the command's highest lower version among
# this one's ancestors. (A tag of some other line of history is not a
# release this one follows.)
before="" passed=0
while read -r v commit; do
  if [ "$passed" = 1 ] && released merge-base --is-ancestor "$commit" "$at" 2> /dev/null; then
    before=$commit
    break
  fi
  [ "v$v" != "$version" ] || passed=1
done < <(versions cmd/go)
# shellcheck disable=SC2086 # the release before is named only if there is one
released rev-list "$at" ${before:+"^$before"} > "$tmp/commits"

# The modules are the list the release was made from, and each one's
# version is its highest tag among those commits.
published=$(released show "$at:Makefile" 2> /dev/null | sed -n 's/^PUBLISHED_MODULES := //p') || true
[ -n "$published" ] || fail "the Makefile of cmd/go/$version has no PUBLISHED_MODULES line"
for m in $published; do
  found=""
  while read -r v commit; do
    if grep -qx "$commit" "$tmp/commits"; then
      found=$v
      break
    fi
  done < <(versions "$m")
  [ -n "$found" ] \
    || fail "$m has no tag in the release of cmd/go/$version: a release tags every published module, on the commits since the release before"
  echo "$m $found"
done > "$tmp/release"
version_of() { awk -v m="$1" '$1 == m { print $2 }' "$tmp/release"; }

# The examples, as the release has them, and their go.mod as a user's
# would be: no replace of a sibling, and each sibling required at the
# version released. What is left after that is a user's too: a replace or
# an exclude of the examples' own is one the published modules were not
# run with here, and a host written after the examples does not have.
released cat-file -e "$at:examples/go/go.mod" 2> /dev/null \
  || fail "the release of cmd/go/$version has no examples/go to try its modules with"
released archive "$at" examples/go | tar -xf - -C "$tmp/consumer"
examples=$tmp/consumer/examples/go
named=$(paths "$examples")
edits=""
for name in $named; do
  case "$name" in
    "$repo_path/examples/go") ;;
    "$repo_path"/*)
      v=$(version_of "${name#"$repo_path"/}")
      [ -n "$v" ] \
        || fail "examples/go requires ${name#"$repo_path"/}, which is not a published module: nobody outside the repository can build the examples"
      edits="$edits -dropreplace=$name -require=$name@v$v" ;;
  esac
done
# shellcheck disable=SC2086 # one flag a word
[ -z "$edits" ] || ( cd "$examples" && go mod edit $edits )
json=$(cd "$examples" && go mod edit -json)
! grep -q '"Replace": \[' <<< "$json" \
  || fail "examples/go/go.mod has a replace directive that is not of a sibling: the examples would not run on what a user gets"
! grep -q '"Exclude": \[' <<< "$json" \
  || fail "examples/go/go.mod has an exclude directive: the examples would not run on what a user gets"

# as_a_user <directory> <command…> — run it there, with this repository's
# modules read from where the release is. With a module cache of the run's
# own, every other module comes from the machine's downloads where it has
# them: they are asked for before the cache is named anew — as a proxy, a
# file:// URL in a list. The list is split at commas and bars, a URL's
# path ends at ? or #, and a % begins an escape: a directory's name can
# hold any of them, and what followed a comma would be read as the next
# proxy, a host to ask.
downloads=$(go env GOMODCACHE)/cache/download
downloads=${downloads//\%/%25}; downloads=${downloads//,/%2C}; downloads=${downloads//|/%7C}
downloads=${downloads//\?/%3F}; downloads=${downloads//\#/%23}
proxy=$(go env GOPROXY)
as_a_user() {
  local dir=$1
  shift
  if [ -n "${RELEASE_REPO:-}" ]; then
    ( cd "$dir" &&
      GOFLAGS=-modcacherw GOBIN="$tmp/bin" GOWORK=off \
      GOPRIVATE="$repo_path" GONOPROXY="$repo_path" GONOSUMDB="$repo_path" \
      GOMODCACHE="${RELEASE_MODCACHE:-$tmp/modcache}" GOPROXY="file://$downloads,$proxy" \
      GIT_CONFIG_COUNT=1 \
      GIT_CONFIG_KEY_0="url.file://$repo.insteadOf" GIT_CONFIG_VALUE_0="https://$repo_path" \
      "$@" )
  else
    ( cd "$dir" &&
      GOFLAGS='' GOBIN="$tmp/bin" GOWORK=off \
      GOPRIVATE="$repo_path" GONOPROXY="$repo_path" GONOSUMDB="$repo_path" \
      "$@" )
  fi
}

# go_as_a_user <directory> <label> <arg…> — `go <arg…>` there. The go
# command names every module it reads and then works in silence, a minute
# of it where nothing was built before: what it writes to standard error
# is kept, in $tmp/go.log, for a failure, and the heartbeat says under
# <label> that it still runs.
go_as_a_user() {
  local dir=$1 label=$2
  shift 2
  # shellcheck disable=SC2016 # the inner shell expands its own arguments
  as_a_user "$dir" bash "$ROOT/scripts/with-heartbeat.sh" "release-verify: $label" \
    sh -c 'exec "$@" 2> "$0"' "$tmp/go.log" go "$@"
}

# ---- the command ----------------------------------------------------------
# -trimpath: the build is the same, less the directories it was built in —
# so that a second check, from another module cache, builds nothing again,
# and neither do the checks below.
if ! go_as_a_user "$tmp/empty" "installing boru $version" \
       install -trimpath "$repo_path/cmd/go/boru@$version"; then
  cat "$tmp/go.log" >&2
  fail "boru $version does not install from $where"
fi
says=$("$tmp/bin/boru" -version) || fail "boru $version, installed, does not run: 'boru -version' failed"
case "$says" in
  *"${version#v}"*) ;;
  *) fail "boru installed at $version says its version is '$says'" ;;
esac
"$tmp/bin/boru" help > /dev/null || fail "boru $version, installed, does not run: 'boru help' failed"
echo "release-verify: boru $version installs from outside the repository and runs ($says)"

# ---- the modules ------------------------------------------------------------
count=0 list=""
while read -r m v <&3; do
  count=$((count + 1))
  module=$repo_path/$m
  # Fetched: what the go command unpacks is the module as it is published.
  # (On a failure it says why in what it prints, not on its error stream.)
  if ! go_as_a_user "$tmp/empty" "fetching $m v$v" mod download -json "$module@v$v" > "$tmp/fetched"; then
    cat "$tmp/go.log" "$tmp/fetched" >&2
    fail "$m v$v cannot be fetched from $where"
  fi
  dir=$(sed -n 's/^[[:space:]]*"Dir": "\(.*\)",\{0,1\}$/\1/p' "$tmp/fetched")
  [ -s "$dir/LICENSE" ] \
    || fail "$m v$v is published without a LICENSE file: pkg.go.dev shows no documentation for it, and a licence scanner flags it"
  # Required, by a module that has nothing else — it is on the Go release
  # the module names, as a module of today is, and so reads no more of the
  # requirement graph than one does — and built there: every package, the
  # ones no command of the repository's uses among them.
  { echo "module release-verify.invalid/requires"
    echo
    grep -E '^go[[:space:]]' "$dir/go.mod" || true
    echo
    echo "require $module v$v"
  } > "$tmp/requires/go.mod"
  if ! go_as_a_user "$tmp/requires" "building $m v$v" build -mod=mod -trimpath "$module/..."; then
    cat "$tmp/go.log" >&2
    fail "$m v$v, required from outside the repository, does not build"
  fi
  list="$list${list:+, }$m v$v"
done 3< "$tmp/release"
echo "release-verify: $count modules, each with its LICENSE, are required and built from outside the repository: $list"

# ---- the examples -----------------------------------------------------------
if ! go_as_a_user "$examples" "examples/go, go mod tidy" mod tidy; then
  cat "$tmp/go.log" >&2
  fail "examples/go cannot be set on the published modules"
fi
# Built to programs, in a directory: with no place named for them the go
# command links nothing where there are several, and writes the program
# into the examples where there is one.
mkdir "$tmp/built"
if ! go_as_a_user "$examples" "examples/go, building" build -trimpath -o "$tmp/built/" ./...; then
  cat "$tmp/go.log" >&2
  fail "examples/go does not build on the published modules"
fi
if ! go_as_a_user "$examples" "examples/go, go vet" vet -trimpath ./...; then
  cat "$tmp/go.log" >&2
  fail "examples/go does not pass go vet on the published modules"
fi
if ! go_as_a_user "$examples" "examples/go, its tests" test -count=1 -trimpath ./... > "$tmp/tests"; then
  cat "$tmp/go.log" "$tmp/tests" >&2
  fail "examples/go fails its tests on the published modules"
fi
echo "release-verify: examples/go builds on them, and passes go vet and its tests"
