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
#   RELEASE_PUBLIC=1           the fourth check too: the public proxy and
#                              the checksum database, asked for a release
#                              that is on GitHub. Not with RELEASE_REPO:
#                              nobody else can fetch a release that is on
#                              this machine.
#   RELEASE_PUBLIC_WAIT=<s>    how long the two are given to have every
#                              module (2100: the proxy keeps a "no such
#                              version" it once gave for up to half an
#                              hour).
#   RELEASE_PUBLIC_EVERY=<s>   how long between two askings (20).
#   RELEASE_PUBLIC_PROXY=<url>, RELEASE_PUBLIC_SUMDB=<a GOSUMDB>
#                              the two, where they are not the go
#                              command's own (https://proxy.golang.org,
#                              sum.golang.org): one proxy, not a list,
#                              and a database, not `off`.
#   RELEASE_API_REPORT=<file>  the API too: what changed in each module's
#                              since the release before, as Markdown,
#                              added to the end of <file> — a file named
#                              by its full path. scripts/release.sh asks
#                              for it, for the Release workflow's page.
#
# Three checks, and a fourth where it is asked for:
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
#   the public routes
#                  every module once more, as somebody gets it who has set
#                  nothing: through the public proxy, and held by the go
#                  command to what the checksum database has for it. Each
#                  of the two fetches a version when it is first asked
#                  for, so they are asked until they have them all, or
#                  the time given is up — each wait saying what the go
#                  command was told. And what they give is what the
#                  tag holds, by the two hashes the go command takes of a
#                  module. Neither ever takes other content for a version
#                  it has: one that was asked for before its tag was
#                  moved is served as it was then, to everybody, for good.
#
# And, where a file is named for it, a report that is no check:
#
#   the API        what another module can import of each one — the
#                  exported names of its packages that are not internal —
#                  against the same of the module as the release before
#                  had it, which is its highest tag among that release's
#                  commits and the ones before them. apidiff says what
#                  changed (golang.org/x/exp/cmd/apidiff, at the version
#                  named below), and which of the changes a program built
#                  on the old version may not build with. It reads the
#                  packages the system it runs on builds. A module the
#                  release before did not have is said to be new, and one
#                  this release no longer has, to be published no more. A
#                  first release has nothing to be compared with. The
#                  report is for whoever reads the release, and the check
#                  does not depend on it: a tool that cannot be built, or
#                  a module it cannot read, is said in the report and on
#                  the error stream, and the check passes or fails as it
#                  would have.
#
# Each runs in a directory that has no go.mod and no workspace around it
# but what the check puts there, so nothing in the checkout can stand in
# for a published module, and a go.mod that still carries a replace, or
# pins a sibling version that was never tagged, fails here as it would for
# a user. This repository's modules are read straight from the repository,
# by the go command's own VCS code — no proxy and no checksum database,
# each of which fetches a new version on its first request, so that a tag
# just pushed may not be there yet (the fourth check is of those two). They
# go into a module cache of the run's own, wherever the release is. Read
# from a repository on this machine, a version that is never pushed would
# stand in for the real one in the machine's, for good. Read from GitHub,
# the machine's may hold the version already, from wherever it first came,
# and a check answered from there has read nothing.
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

# The API tool: apidiff, of this module at this version. It reads what the
# Go release in use writes of a package it has compiled, so a new Go line
# may want a newer one: test/go/release runs it, and fails where it cannot
# read. (No update bot sees this line.)
APIDIFF=golang.org/x/exp@v0.0.0-20261221221335-b60be12c2001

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

# The public routes are asked only for a release they can fetch, and the
# settings are read before anything is built: the check that uses them is
# the last one, minutes on.
public=${RELEASE_PUBLIC:-0}
public_proxy=${RELEASE_PUBLIC_PROXY:-https://proxy.golang.org}
public_sumdb=${RELEASE_PUBLIC_SUMDB:-sum.golang.org}
limit=${RELEASE_PUBLIC_WAIT:-2100} pause=${RELEASE_PUBLIC_EVERY:-20}
case "$public" in
  0) ;;
  1)
    [ -z "${RELEASE_REPO:-}" ] \
      || fail "RELEASE_PUBLIC asks the public proxy for a release that is on GitHub: the one in $RELEASE_REPO is on this machine, and nobody else can fetch it"
    # One proxy, and a database. From a list, or from `direct`, the go
    # command gets a module that the proxy does not have; and with no
    # database nothing holds the proxy to what it first gave.
    case "$public_proxy" in
      *[,\|]*) fail "RELEASE_PUBLIC_PROXY is one proxy, not the list '$public_proxy': what the first does not have, the go command would get from the next" ;;
      http://?* | https://?*) ;;
      *) fail "RELEASE_PUBLIC_PROXY is the URL of a proxy, not '$public_proxy'" ;;
    esac
    [ "$public_sumdb" != off ] \
      || fail "RELEASE_PUBLIC_SUMDB names the checksum database to ask, and 'off' is none"
    for seconds in "$limit" "$pause"; do
      case "$seconds" in
        *[!0-9]*) fail "RELEASE_PUBLIC_WAIT and RELEASE_PUBLIC_EVERY are whole numbers of seconds, not '$seconds'" ;;
      esac
    done
    # As written in tens: 060 is sixty, and no number in eights.
    limit=$((10#$limit)) pause=$((10#$pause)) ;;
  *) fail "RELEASE_PUBLIC is 1 or 0, not '$public'" ;;
esac

# The API report goes to a file named by its full path — this script works
# in the repository's root, which is not where its caller is — and one that
# can be written to: said now, and not when the three checks have passed.
api=${RELEASE_API_REPORT:-}
case "$api" in
  '') ;;
  /*) { : >> "$api"; } 2> /dev/null || fail "RELEASE_API_REPORT names a file that cannot be written to: $api" ;;
  *) fail "RELEASE_API_REPORT names a file by its full path, not '$api'" ;;
esac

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
before="" before_version="" aside=0 passed=0
while read -r v commit; do
  if [ "$passed" = 1 ] && released merge-base --is-ancestor "$commit" "$at" 2> /dev/null; then
    before=$commit before_version=v$v
    break
  fi
  [ "$passed" = 0 ] || aside=1 # a lower version, left aside: the API report says so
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
# modules read from where the release is, into a module cache of the run's
# own. Every other module comes from the machine's downloads where it has
# them: they are asked for before the cache is named anew — as a proxy, a
# file:// URL in a list. The list is split at commas and bars, a URL's
# path ends at ? or #, and a % begins an escape: a directory's name can
# hold any of them, and what followed a comma would be read as the next
# proxy, a host to ask.
downloads=$(go env GOMODCACHE)/cache/download
downloads=${downloads//\%/%25}; downloads=${downloads//,/%2C}; downloads=${downloads//|/%7C}
downloads=${downloads//\?/%3F}; downloads=${downloads//\#/%23}
proxy=$(go env GOPROXY)
# A release on this machine: git is told that the repository's address is
# that directory, and the module cache may be one that read it from there
# before.
modcache=$tmp/modcache
there=(env)
if [ -n "${RELEASE_REPO:-}" ]; then
  modcache=${RELEASE_MODCACHE:-$modcache}
  there=(env GIT_CONFIG_COUNT=1
         "GIT_CONFIG_KEY_0=url.file://$repo.insteadOf" "GIT_CONFIG_VALUE_0=https://$repo_path")
fi
as_a_user() {
  local dir=$1
  shift
  ( cd "$dir" &&
    GOFLAGS=-modcacherw GOBIN="$tmp/bin" GOWORK=off \
    GOPRIVATE="$repo_path" GONOPROXY="$repo_path" GONOSUMDB="$repo_path" \
    GOMODCACHE="$modcache" GOPROXY="file://$downloads,$proxy" \
    "${there[@]}" "$@" )
}

# as_the_public <directory> <command…> — run it there as somebody who has
# set nothing and fetched nothing: every module through the public proxy,
# each held to what the checksum database has for it, into a module cache
# that holds nothing yet, with no note of what the database said before
# (the go command keeps one under GOPATH). What this machine's owner set
# is not in it — neither in the environment nor with `go env -w`, which
# an empty variable does not undo (the go command takes an empty one for
# unset, and reads the file): a GOPRIVATE that covers this repository
# sends the go command to GitHub itself, past the proxy and the database
# both.
as_the_public() {
  local dir=$1
  shift
  ( cd "$dir" &&
    GOENV=off GOFLAGS=-modcacherw GOWORK=off \
    GOPRIVATE='' GONOPROXY='' GONOSUMDB='' \
    GOPATH="$tmp/gopath" GOMODCACHE="$tmp/public" \
    GOPROXY="$public_proxy" GOSUMDB="$public_sumdb" \
    "$@" )
}

# go_as <who> <directory> <label> <arg…> — `go <arg…>` there, as_a_user
# or as_the_public. The go command names every module it reads and then
# works in silence, a minute of it where nothing was built before: what
# it writes to standard error is kept, in $tmp/go.log, for a failure, and
# the heartbeat says under <label> that it still runs.
go_as() {
  local who=$1 dir=$2 label=$3
  shift 3
  # shellcheck disable=SC2016 # the inner shell expands its own arguments
  "$who" "$dir" bash "$ROOT/scripts/with-heartbeat.sh" "release-verify: $label" \
    sh -c 'exec "$@" 2> "$0"' "$tmp/go.log" go "$@"
}
go_as_a_user() { go_as as_a_user "$@"; }

# field <name> <file> — a string among what the go command printed as
# JSON, a member a line: "Name": "value".
field() { sed -n 's/^[[:space:]]*"'"$1"'": "\(.*\)",\{0,1\}$/\1/p' "$2"; }

# requiring <module path> <version> <its directory> — the go.mod, in
# $tmp/requires, of a module that requires that one and has nothing else.
# It is on the Go release the module names, as a module of today is, and
# so reads no more of the requirement graph than one does.
requiring() {
  { echo "module release-verify.invalid/requires"
    echo
    grep -E '^go[[:space:]]' "$3/go.mod" || true
    echo
    echo "require $1 $2"
  } > "$tmp/requires/go.mod"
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
  dir=$(field Dir "$tmp/fetched")
  [ -s "$dir/LICENSE" ] \
    || fail "$m v$v is published without a LICENSE file: pkg.go.dev shows no documentation for it, and a licence scanner flags it"
  # What the module is, by the go command's two hashes: of its files, and
  # of its go.mod. The public routes are held to them — so a go command
  # that prints neither is one this check cannot read: two hashes that are
  # not there are equal.
  sum=$(field Sum "$tmp/fetched") modsum=$(field GoModSum "$tmp/fetched")
  case "$sum $modsum" in
    h1:?*' 'h1:?*) ;;
    *) fail "the go command says no hashes for $m v$v: 'go mod download -json' gives Sum as '$sum' and GoModSum as '$modsum'" ;;
  esac
  echo "$m $v $sum $modsum" >> "$tmp/hashes"
  # Required, by a module that has nothing else, and built there: every
  # package, the ones no command of the repository's uses among them.
  requiring "$module" "v$v" "$dir"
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

# ---- the API ----------------------------------------------------------------
# A report, and no check: from here to the public routes nothing fails the
# script, and on a good day nothing is said but in the report. What cannot
# be done is said there and on the error stream, and the three checks above
# stand as they came out.

# api_of <module> <version> <file> — what another module can import of it,
# written to <file> in the tool's own form: the module fetched, required by
# a module that has nothing else, and read there by the tool, which has the
# go command list and compile its packages. Where that fails, the report
# and the error stream get what the go command or the tool said.
api_of() {
  local m=$1 v=$2 file=$3 dir
  if go_as_a_user "$tmp/empty" "fetching $m v$v" mod download -json "$repo_path/$m@v$v" > "$tmp/fetched"; then
    dir=$(field Dir "$tmp/fetched")
    requiring "$repo_path/$m" "v$v" "$dir"
    : > "$tmp/fetched"
    # shellcheck disable=SC2016 # the inner shell expands its own arguments
    as_a_user "$tmp/requires" env GOFLAGS='-modcacherw -mod=mod -trimpath' \
      bash "$ROOT/scripts/with-heartbeat.sh" "release-verify: reading the API of $m v$v" \
      sh -c 'exec "$@" 2> "$0"' "$tmp/go.log" "$tmp/bin/apidiff" -m -w "$file" "$repo_path/$m" && return 0
  fi
  not_read "\`$m\` v$v could not be read:" "the API of $m v$v could not be read, and is not compared" \
    "$tmp/go.log" "$tmp/fetched"
  return 1
}

# not_read <heading> <sentence> <file…> — something of the API could not
# be read: what the files hold of it, under <heading> in the report and
# before <sentence> on the error stream.
not_read() {
  local heading=$1 sentence=$2
  shift 2
  { echo
    echo "$heading"
    echo
    cat "$@" | sed 's/^/    /' || true
  } >> "$tmp/api/lists"
  cat "$@" >&2 || true
  echo "release-verify: $sentence. The check does not depend on it" >&2
}

# was <module> — its version at the release before, less the v: its
# highest tag among that release's commits and the ones before them.
# Nothing, if it has none there.
was() {
  local o commit
  while read -r o commit; do
    if released merge-base --is-ancestor "$commit" "$before" 2> /dev/null; then
      echo "$o"
      return 0
    fi
  done < <(versions "$1")
}

if [ -n "$api" ] && [ -z "$before" ]; then
  { echo "### The API"
    echo
    if [ "$aside" = 1 ]; then
      echo "Not compared: the command has lower versions tagged, and none is among the commits of boru $version that this repository holds — another line of history, or a checkout that has part of it."
    else
      echo "boru $version is the first release: there is nothing before it to compare with."
    fi
  } >> "$api"
elif [ -n "$api" ]; then
  mkdir "$tmp/api" "$tmp/tool"
  : > "$tmp/api/rows"
  : > "$tmp/api/lists"
  # The tool is built as a module is tried: by a module that requires its
  # own and has nothing else, on the Go release in use.
  { echo "module release-verify.invalid/tool"
    echo
    echo "go $(go env GOVERSION | sed 's/^go//')"
    echo
    echo "require ${APIDIFF%@*} ${APIDIFF#*@}"
  } > "$tmp/tool/go.mod"
  if ! go_as_a_user "$tmp/tool" "building the API tool" \
         build -mod=mod -trimpath -o "$tmp/bin/apidiff" "${APIDIFF%@*}/cmd/apidiff"; then
    { echo "### The API"
      echo
      echo "Not compared with the release before (boru $before_version): \`apidiff\`, of \`$APIDIFF\`, could not be built."
      echo
      sed 's/^/    /' "$tmp/go.log"
    } >> "$api"
    cat "$tmp/go.log" >&2
    echo "release-verify: the API is not compared with the release before: apidiff, of $APIDIFF, could not be built. The check does not depend on it" >&2
  else
    while read -r m v <&3; do
      old=$(was "$m")
      if [ -z "$old" ]; then
        echo "| \`$m\` | | \`v$v\` | a new module |" >> "$tmp/api/rows"
        continue
      fi
      if ! api_of "$m" "$old" "$tmp/api/old" || ! api_of "$m" "$v" "$tmp/api/new"; then
        echo "| \`$m\` | \`v$old\` | \`v$v\` | not read: see below |" >> "$tmp/api/rows"
        continue
      fi
      # Compared. Of two that are the same the tool says nothing; of two
      # that are not, a list under each of two headings, a change a line.
      # Anything else is not a report this script can count.
      if ! "$tmp/bin/apidiff" -m "$tmp/api/old" "$tmp/api/new" > "$tmp/api/diff" 2> "$tmp/go.log" \
         || ! counts=$(awk '
              /^Incompatible changes:$/ { kind = 1; next }
              /^Compatible changes:$/ { kind = 2; next }
              kind && /^- / { n[kind]++; next }
              { other = 1 }
              END { if (other) exit 1; print n[1] + 0, n[2] + 0 }' "$tmp/api/diff"); then
        echo "| \`$m\` | \`v$old\` | \`v$v\` | not read: see below |" >> "$tmp/api/rows"
        not_read "\`$m\`, v$old and v$v, could not be compared:" "the API of $m v$old and v$v could not be compared" \
          "$tmp/go.log" "$tmp/api/diff"
        continue
      fi
      if [ "$counts" = "0 0" ]; then
        echo "| \`$m\` | \`v$old\` | \`v$v\` | nothing |" >> "$tmp/api/rows"
        continue
      fi
      echo "| \`$m\` | \`v$old\` | \`v$v\` | ${counts% *} incompatible, ${counts#* } compatible |" >> "$tmp/api/rows"
      { echo
        echo "\`$m\`, v$old to v$v:"
        echo
        sed 's/^/    /' "$tmp/api/diff"
      } >> "$tmp/api/lists"
    done 3< "$tmp/release"
    # And the modules the release before was made from that this one is
    # not: whoever requires one gets no further version of it.
    for m in $(released show "$before:Makefile" 2> /dev/null | sed -n 's/^PUBLISHED_MODULES := //p'); do
      [ -z "$(version_of "$m")" ] || continue
      old=$(was "$m")
      echo "| \`$m\` | ${old:+\`v$old\`} | | no longer published |" >> "$tmp/api/rows"
    done
    { echo "### The API"
      echo
      echo "What another module can import of each one, against what it could at the release before (boru $before_version): as \`apidiff\` reads them, on $(go env GOOS)/$(go env GOARCH). An incompatible change is one that a program built on the version before may not build with."
      echo
      echo "| module | before | now | what changed |"
      echo "|---|---|---|---|"
      cat "$tmp/api/rows" "$tmp/api/lists"
    } >> "$api"
  fi
fi

# ---- the public routes ------------------------------------------------------
[ "$public" = 1 ] || exit 0
sumdb=${public_sumdb%%[+ ]*}
began=$(date +%s)
cp "$tmp/hashes" "$tmp/asking"
while :; do
  # One asking: every module not given yet. A module given is not asked
  # for again: what the two have for a version, they have for good.
  missing=""
  : > "$tmp/missing"
  : > "$tmp/said"
  while read -r m v sum modsum <&3; do
    if go_as as_the_public "$tmp/empty" "asking the public proxy for $m v$v" \
         mod download -json "$repo_path/$m@v$v" > "$tmp/asked"; then
      # Given, and the database has it so: the go command has compared.
      got="$(field Sum "$tmp/asked") $(field GoModSum "$tmp/asked")"
      [ "$got" = "$sum $modsum" ] \
        || fail "$m v$v from the public proxy ($public_proxy) is not what its tag holds: by the go command's hashes of its files and of its go.mod, the proxy gives $got, and the repository $sum $modsum. The checksum database ($sumdb) has the version as the proxy gives it, and neither takes other content for a version it has: the tag was moved, or made again, after the version was first asked for, and nobody who uses the proxy gets what it holds now. Release again: every module gets a new version"
    elif grep -q 'checksum mismatch' "$tmp/asked" "$tmp/go.log"; then
      cat "$tmp/go.log" "$tmp/asked" >&2
      fail "$m v$v from the public proxy ($public_proxy) is not what the checksum database ($sumdb) has for that version, and the go command refuses it. The database keeps a version as it was when it was first asked for: the tag was moved, or made again, since. Release again: every module gets a new version"
    else
      # Not given: not fetched yet, or not to be had today. The go command
      # says which — in what it prints, or else on its error stream. Its
      # first line on the first such module goes with the wait, and all it
      # said at the last asking is kept for the end.
      if [ -z "$missing" ]; then
        why=$(field Error "$tmp/asked")
        why=${why%%\\n*}
        [ -n "$why" ] || why=$(sed -n 1p "$tmp/go.log")
      fi
      cat "$tmp/go.log" "$tmp/asked" >> "$tmp/said"
      echo "$m $v $sum $modsum" >> "$tmp/missing"
      missing="$missing${missing:+, }$m v$v"
    fi
  done 3< "$tmp/asking"
  [ -n "$missing" ] || break
  # Another asking, if it begins within the time given.
  if [ $(($(date +%s) - began + pause)) -gt "$limit" ]; then
    cat "$tmp/said" >&2
    fail "the public proxy ($public_proxy) or the checksum database ($sumdb) did not give $missing within $limit s. The release is pushed and stands. Both fetch a version when it is asked for, and the proxy keeps a 'no such version' for up to half an hour: ask again later, with RELEASE_PUBLIC=1 scripts/release-verify.sh $version"
  fi
  echo "release-verify: the public proxy or the checksum database does not give $missing yet — asking again in $pause s. The go command: $why" >&2
  bash "$ROOT/scripts/with-heartbeat.sh" "release-verify: waiting to ask the public proxy again" sleep "$pause"
  mv "$tmp/missing" "$tmp/asking"
done
echo "release-verify: the public proxy ($public_proxy) and the checksum database ($sumdb) give all $count modules as their tags hold them"
