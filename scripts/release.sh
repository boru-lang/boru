#!/usr/bin/env bash
#
# release.sh — publish the boru modules so `go install …@latest` works.
#
# Releases core/go, parser/go, check/go, basic/go, pure/go, pure/format/go,
# pure/query/go, host/go, host/term/go, praxis/go, praxis/sqlite/go,
# praxis/sdk/go, lang/go and cmd/go
# in DEPENDENCY ORDER (the kernel pieces first — design/legacy/ENG-FOUR-PIECE.0.ignore;
# the compiler lane's modules left with design/COMPILER-LANE-REMOVAL.0.md).
# For each module it:
#   1. auto-bumps the PATCH from the module's latest `<module>/vX.Y.Z` tag
#      (or v0.0.1 if the module has never been tagged);
#   2. strips the local `replace github.com/boru-lang/boru/… => ../…` directives
#      (a published go.mod MUST NOT contain replace directives, or
#      `go install …@version` refuses it);
#   3. pins the sibling `require` lines to the versions just released;
#   4. `go mod tidy` + commits the module's go.mod/go.sum (and cmd/go's
#      main.go version stamp);
#   5. tags `<module>/vX.Y.Z` and pushes the tag.
#
# It cuts from RELEASE_COMMIT (default HEAD), which must be on main and must
# contain the last release. The pins and tags are made on top of it; then
# the `release` branch fast-forwards to the result, and the result is
# merged back into main, so main always contains the release and the
# release branch stays a snapshot of main plus its version pins. A fix to a
# release is a fix on main and a new release (RELEASING.md).
#
# The run is gated by a full `make test` up front — nothing is tagged
# unless the entire suite passes — except under RELEASE_GATED=1, which the
# Release workflow sets once scripts/release-gate.sh has shown the commit
# passed CI and the daily build. Local development keeps building via the
# committed `go.work` (which supplies in-tree sibling source on top of the
# now-replace-free, real-version go.mods).
#
# Usage:  gh workflow run release.yml      # the Release workflow (RELEASING.md)
#         make release                     # or: scripts/release.sh, locally
#         DRY_RUN=1 make release           # print what would happen, tag/push nothing
#
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$(pwd)
DRY_RUN=${DRY_RUN:-0}

run() { if [ "$DRY_RUN" = 1 ]; then echo "  [dry-run] $*"; else eval "$*"; fi; }

# next_patch <module-path> — echo the next vMAJOR.MINOR.(PATCH+1) for the
# module's tag namespace, or 0.0.1 when it has never been released.
next_patch() {
  local m=$1 latest v
  latest=$(git tag -l "$m/v*" --sort=-version:refname | head -1)
  if [ -z "$latest" ]; then echo "0.0.1"; return; fi
  v=${latest#"$m"/v}
  echo "${v%%.*}.$(echo "$v" | cut -d. -f2).$(( $(echo "$v" | cut -d. -f3) + 1 ))"
}

# edit_module runs a go.mod-rewriting function only for a real release; in a
# dry run it prints the intent and leaves the working tree untouched.
edit_module() { # $1 = description, $2 = function name
  if [ "$DRY_RUN" = 1 ]; then echo "  [dry-run] $1"; else "$2"; fi
}

# ---- preflight ----
[ -z "$(git status --porcelain)" ] || { echo "ERROR: working tree not clean"; exit 1; }
# Fetch tags so next_patch sees releases cut on another machine / in CI —
# otherwise a fresh or shallow checkout recomputes a stale (or duplicate) patch.
git fetch --tags --quiet origin || true
git fetch --quiet origin main
git fetch --quiet origin release 2>/dev/null || true
BASE=$(git rev-parse --verify "${RELEASE_COMMIT:-HEAD}^{commit}")
git merge-base --is-ancestor "$BASE" origin/main || { echo "ERROR: ${BASE:0:9} is not on main"; exit 1; }
if git rev-parse --quiet --verify origin/release > /dev/null; then
  git merge-base --is-ancestor origin/release "$BASE" \
    || { echo "ERROR: the last release (origin/release) is not merged into ${BASE:0:9}; merge release into main first"; exit 1; }
fi
# The pins and tags are made on a work branch at the commit being released;
# main and the release branch are only ever pushed to at the end. A local
# run returns to the branch it started on.
ORIG=$(git rev-parse --abbrev-ref HEAD)
run "git checkout --quiet -B release-work $BASE"
echo "==> Releasing from ${BASE:0:9} ($(git log -1 --format=%s "$BASE"))"

COREV=$(next_patch core/go); PARSERV=$(next_patch parser/go)
CHECKV=$(next_patch check/go)
BASICV=$(next_patch basic/go); PUREV=$(next_patch pure/go)
FORMATV=$(next_patch pure/format/go); QUERYV=$(next_patch pure/query/go)
HOSTV=$(next_patch host/go); TERMV=$(next_patch host/term/go)
PRAXISV=$(next_patch praxis/go); SQLITEV=$(next_patch praxis/sqlite/go)
SDKV=$(next_patch praxis/sdk/go)
LANGV=$(next_patch lang/go); CMDV=$(next_patch cmd/go)
echo "==> Releasing  core/go v$COREV  ·  parser/go v$PARSERV  ·  check/go v$CHECKV"
echo "==>            basic/go v$BASICV  ·  pure/go v$PUREV  ·  pure/format/go v$FORMATV"
echo "==>            pure/query/go v$QUERYV  ·  host/go v$HOSTV  ·  host/term/go v$TERMV"
echo "==>            praxis/go v$PRAXISV  ·  praxis/sqlite/go v$SQLITEV  ·  praxis/sdk/go v$SDKV"
echo "==>            lang/go v$LANGV  ·  cmd/go v$CMDV"

# sibling_version maps a module path to the version just computed for it.
# Every pin below goes through this, so adding a module means adding ONE
# line here and its own stanza — never editing six argument lists.
sibling_version() {
  case "$1" in
    core/go)     echo "$COREV" ;;
    parser/go)   echo "$PARSERV" ;;
    check/go)    echo "$CHECKV" ;;
    basic/go)    echo "$BASICV" ;;
    pure/go)     echo "$PUREV" ;;
    pure/format/go) echo "$FORMATV" ;;
    pure/query/go) echo "$QUERYV" ;;
    host/go)     echo "$HOSTV" ;;
    host/term/go) echo "$TERMV" ;;
    praxis/go)   echo "$PRAXISV" ;;
    praxis/sqlite/go) echo "$SQLITEV" ;;
    praxis/sdk/go) echo "$SDKV" ;;
    lang/go)     echo "$LANGV" ;;
    cmd/go)      echo "$CMDV" ;;
    *) echo "ERROR: no release version for sibling $1" >&2; return 1 ;;
  esac
}

# pin_siblings <module dir> — drop every local boru replace and pin every
# boru sibling the module actually REQUIRES, read from its own go.mod.
#
# Derived rather than listed because the hand-written lists went stale
# three times without anyone noticing: the four-piece cut, the parser
# extraction and the facade re-pointing each changed who requires whom,
# while the pin functions still named eng for modules that had stopped
# requiring it and no module at all for parser. A published go.mod that
# keeps a replace, or carries a v0.0.0 sibling, cannot be `go install`ed.
#
# A module's directory may be more than one level deep (pure/format/go),
# so every pattern below takes one or more path elements before the
# final /go: written for one element, the deeper module's replace
# would have stayed and its pin would have been skipped.
pin_siblings() {
  local dir=$1 sib ver
  ( cd "$dir"
    for sib in $(grep -oE 'github\.com/boru-lang/boru/[a-z]+(/[a-z]+)*/go' go.mod | sort -u); do
      go mod edit -dropreplace="$sib"
    done
    for sib in $(go mod edit -json | grep -oE '"Path": "github\.com/boru-lang/boru/[a-z]+(/[a-z]+)*/go"' \
                   | grep -oE 'boru/[a-z]+(/[a-z]+)*/go' | sed 's|^boru/||' | sort -u); do
      # `go mod edit -json` reports the module's OWN path alongside its
      # requires; pinning that would emit a self-require.
      [ "$sib" = "$dir" ] && continue
      ver=$(sibling_version "$sib") || exit 1
      go mod edit -require="github.com/boru-lang/boru/$sib@v$ver"
    done
    GOFLAGS=-mod=mod GOWORK=off go mod tidy
  )
}

# assert_publishable <module dir> — the invariant the release exists to
# uphold, checked instead of assumed. This is what a stale pin list
# actually costs: a tagged CLI whose advertised `go install` fails.
assert_publishable() {
  local dir=$1
  if grep -qE '^\s*replace\s+github\.com/boru-lang/boru' "$dir/go.mod"; then
    echo "ERROR: $dir/go.mod still has a boru replace directive — unpublishable" >&2
    grep -nE '^\s*replace\s+github\.com/boru-lang/boru' "$dir/go.mod" >&2
    exit 1
  fi
  if grep -qE 'github\.com/boru-lang/boru/[a-z]+(/[a-z]+)*/go v0\.0\.0' "$dir/go.mod"; then
    echo "ERROR: $dir/go.mod requires an unpublished v0.0.0 sibling" >&2
    grep -nE 'github\.com/boru-lang/boru/[a-z]+(/[a-z]+)*/go v0\.0\.0' "$dir/go.mod" >&2
    exit 1
  fi
}

if [ "$DRY_RUN" = 1 ]; then
  echo "==> [dry-run] skipping the full test gate"
elif [ "${RELEASE_GATED:-0}" = 1 ]; then
  echo "==> Full test gate already passed: CI and the daily build ran on ${BASE:0:9} (scripts/release-gate.sh)"
else
  echo "==> Full test suite (release gate)"
  make test
fi

# The actual go.mod surgery, run only for a real release (see edit_module).
# NOTE: `go mod tidy` runs with GOWORK=off, where a DEPENDENCY module's own
# replace directives are ignored — so every sibling a module requires must
# already be pinned to a published version, which is why the kernel pieces
# release before basic, pure, pure/format, pure/query, host, praxis and lang,
# and host before host/term.
check_pin()    { pin_siblings check/go; }
parser_pin()   { pin_siblings parser/go; }
basic_pin()    { pin_siblings basic/go; }
pure_pin()     { pin_siblings pure/go; }
format_pin()   { pin_siblings pure/format/go; }
query_pin()    { pin_siblings pure/query/go; }
host_pin()     { pin_siblings host/go; }
term_pin()     { pin_siblings host/term/go; }
praxis_pin()   { pin_siblings praxis/go; }
sqlite_pin()   { pin_siblings praxis/sqlite/go; }
sdk_pin()      { pin_siblings praxis/sdk/go; }
lang_pin()     { pin_siblings lang/go; }
cmd_pin()      { ( pin_siblings cmd/go
  # Version lives in cmd/go/main.go (boru/main.go is a thin entrypoint).
  cd cmd/go && perl -i -pe 's{(^var Version = )"[^"]*"}{$1"'"$CMDV"'"}' main.go ); }

# ---- core/go (leaf: no sibling deps, no go.mod change) ----
echo "==> core/go v$COREV"
run "git tag core/go/v$COREV"
run "git push origin core/go/v$COREV"

# ---- parser/go (requires core/go; a leaf over the kernel) ----
# Must precede basic, lang and cmd — all three require it. It was
# absent from this script entirely until the module existed, which would
# have tagged a CLI whose `go install` could not resolve parser/go.
echo "==> parser/go v$PARSERV"
edit_module "cd parser/go: drop core replace, pin core@v$COREV, go mod tidy" parser_pin
[ "$DRY_RUN" = 1 ] || assert_publishable parser/go
run "git add parser/go/go.mod parser/go/go.sum"
run "git commit -m 'parser/go: v$PARSERV (core/go v$COREV)'"
run "git tag parser/go/v$PARSERV"
run "git push origin parser/go/v$PARSERV"

# ---- check/go (requires core/go) ----
echo "==> check/go v$CHECKV"
edit_module "cd check/go: drop core replace, pin core@v$COREV, go mod tidy" check_pin
[ "$DRY_RUN" = 1 ] || assert_publishable check/go
run "git add check/go/go.mod check/go/go.sum"
run "git commit -m 'check/go: v$CHECKV (core/go v$COREV)'"
run "git tag check/go/v$CHECKV"
run "git push origin check/go/v$CHECKV"

# ---- basic/go (requires core/go + parser/go; NOT check) ----
echo "==> basic/go v$BASICV"
edit_module "cd basic/go: drop core+parser replaces, pin core@v$COREV parser@v$PARSERV, go mod tidy" basic_pin
[ "$DRY_RUN" = 1 ] || assert_publishable basic/go
run "git add basic/go/go.mod basic/go/go.sum"
run "git commit -m 'basic/go: v$BASICV (core/go v$COREV, parser/go v$PARSERV)'"
run "git tag basic/go/v$BASICV"
run "git push origin basic/go/v$BASICV"

# ---- pure/go (requires core/go + check/go, and parser/go for its tests) ----
echo "==> pure/go v$PUREV"
edit_module "cd pure/go: drop core+check+parser replaces, pin core@v$COREV check@v$CHECKV parser@v$PARSERV, go mod tidy" pure_pin
[ "$DRY_RUN" = 1 ] || assert_publishable pure/go
run "git add pure/go/go.mod pure/go/go.sum"
run "git commit -m 'pure/go: v$PUREV (core/go v$COREV, check/go v$CHECKV, parser/go v$PARSERV)'"
run "git tag pure/go/v$PUREV"
run "git push origin pure/go/v$PUREV"

# ---- pure/format/go (requires core/go, parser/go and pure/go; check/go
# comes with pure/go) ----
echo "==> pure/format/go v$FORMATV"
edit_module "cd pure/format/go: drop core+check+parser+pure replaces, pin core@v$COREV check@v$CHECKV parser@v$PARSERV pure@v$PUREV, go mod tidy" format_pin
[ "$DRY_RUN" = 1 ] || assert_publishable pure/format/go
run "git add pure/format/go/go.mod pure/format/go/go.sum"
run "git commit -m 'pure/format/go: v$FORMATV (core/go v$COREV, check/go v$CHECKV, parser/go v$PARSERV, pure/go v$PUREV)'"
run "git tag pure/format/go/v$FORMATV"
run "git push origin pure/format/go/v$FORMATV"

# ---- pure/query/go (requires core/go, check/go and pure/go, and
# parser/go for its tests) ----
echo "==> pure/query/go v$QUERYV"
edit_module "cd pure/query/go: drop core+check+parser+pure replaces, pin core@v$COREV check@v$CHECKV parser@v$PARSERV pure@v$PUREV, go mod tidy" query_pin
[ "$DRY_RUN" = 1 ] || assert_publishable pure/query/go
run "git add pure/query/go/go.mod pure/query/go/go.sum"
run "git commit -m 'pure/query/go: v$QUERYV (core/go v$COREV, check/go v$CHECKV, parser/go v$PARSERV, pure/go v$PUREV)'"
run "git tag pure/query/go/v$QUERYV"
run "git push origin pure/query/go/v$QUERYV"

# ---- host/go (requires core/go, parser/go and check/go; basic/go and
# pure/go for its tests) ----
echo "==> host/go v$HOSTV"
edit_module "cd host/go: drop core+check+parser+basic+pure replaces, pin core@v$COREV check@v$CHECKV parser@v$PARSERV basic@v$BASICV pure@v$PUREV, go mod tidy" host_pin
[ "$DRY_RUN" = 1 ] || assert_publishable host/go
run "git add host/go/go.mod host/go/go.sum"
run "git commit -m 'host/go: v$HOSTV (core/go v$COREV, check/go v$CHECKV, parser/go v$PARSERV, basic/go v$BASICV, pure/go v$PUREV)'"
run "git tag host/go/v$HOSTV"
run "git push origin host/go/v$HOSTV"

# ---- host/term/go (requires host/go and, through it, core/go, parser/go
# and check/go; basic/go and pure/go for its tests; and the line editor,
# chzyer/readline) ----
echo "==> host/term/go v$TERMV"
edit_module "cd host/term/go: drop core+check+parser+basic+pure+host replaces, pin core@v$COREV check@v$CHECKV parser@v$PARSERV basic@v$BASICV pure@v$PUREV host@v$HOSTV, go mod tidy" term_pin
[ "$DRY_RUN" = 1 ] || assert_publishable host/term/go
run "git add host/term/go/go.mod host/term/go/go.sum"
run "git commit -m 'host/term/go: v$TERMV (host/go v$HOSTV, core/go v$COREV, check/go v$CHECKV, parser/go v$PARSERV, basic/go v$BASICV, pure/go v$PUREV)'"
run "git tag host/term/go/v$TERMV"
run "git push origin host/term/go/v$TERMV"

# ---- praxis/go (requires core/go and parser/go) ----
echo "==> praxis/go v$PRAXISV"
edit_module "cd praxis/go: drop core+parser replaces, pin core@v$COREV parser@v$PARSERV, go mod tidy" praxis_pin
[ "$DRY_RUN" = 1 ] || assert_publishable praxis/go
run "git add praxis/go/go.mod praxis/go/go.sum"
run "git commit -m 'praxis/go: v$PRAXISV (core/go v$COREV, parser/go v$PARSERV)'"
run "git tag praxis/go/v$PRAXISV"
run "git push origin praxis/go/v$PRAXISV"

# ---- praxis/sqlite/go (requires core/go, pure/go and praxis/go, with
# check/go through pure/go; basic/go and parser/go for its tests) ----
echo "==> praxis/sqlite/go v$SQLITEV"
edit_module "cd praxis/sqlite/go: drop sibling replaces, pin core@v$COREV check@v$CHECKV parser@v$PARSERV basic@v$BASICV pure@v$PUREV praxis@v$PRAXISV, go mod tidy" sqlite_pin
[ "$DRY_RUN" = 1 ] || assert_publishable praxis/sqlite/go
run "git add praxis/sqlite/go/go.mod praxis/sqlite/go/go.sum"
run "git commit -m 'praxis/sqlite/go: v$SQLITEV (core/go v$COREV, pure/go v$PUREV, praxis/go v$PRAXISV)'"
run "git tag praxis/sqlite/go/v$SQLITEV"
run "git push origin praxis/sqlite/go/v$SQLITEV"

# ---- praxis/sdk/go (requires core/go, check/go, pure/go, praxis/go and
# voxgig/udk; basic/go and parser/go for its tests) ----
echo "==> praxis/sdk/go v$SDKV"
edit_module "cd praxis/sdk/go: drop sibling replaces, pin core@v$COREV check@v$CHECKV parser@v$PARSERV basic@v$BASICV pure@v$PUREV praxis@v$PRAXISV, go mod tidy" sdk_pin
[ "$DRY_RUN" = 1 ] || assert_publishable praxis/sdk/go
run "git add praxis/sdk/go/go.mod praxis/sdk/go/go.sum"
run "git commit -m 'praxis/sdk/go: v$SDKV (core/go v$COREV, check/go v$CHECKV, pure/go v$PUREV, praxis/go v$PRAXISV)'"
run "git tag praxis/sdk/go/v$SDKV"
run "git push origin praxis/sdk/go/v$SDKV"

# ---- lang/go (requires basic/go, pure/go, pure/format/go, pure/query/go,
# praxis/go, praxis/sqlite/go, praxis/sdk/go and the kernel pieces) ----
echo "==> lang/go v$LANGV"
edit_module "cd lang/go: drop sibling replaces, pin core/check/parser/basic/pure/pure-format/pure-query/praxis/praxis-sqlite/praxis-sdk, go mod tidy" lang_pin
[ "$DRY_RUN" = 1 ] || assert_publishable lang/go
run "git add lang/go/go.mod lang/go/go.sum"
run "git commit -m 'lang/go: v$LANGV (core/go v$COREV, check/go v$CHECKV, parser/go v$PARSERV, basic/go v$BASICV, pure/go v$PUREV, pure/format/go v$FORMATV, pure/query/go v$QUERYV, praxis/go v$PRAXISV, praxis/sqlite/go v$SQLITEV, praxis/sdk/go v$SDKV)'"
run "git tag lang/go/v$LANGV"
run "git push origin lang/go/v$LANGV"

# ---- cmd/go (requires lang/go + basic/go + the kernel pieces) ----
echo "==> cmd/go v$CMDV"
edit_module "cd cmd/go: drop sibling replaces, pin versions, stamp Version=$CMDV, go mod tidy" cmd_pin
[ "$DRY_RUN" = 1 ] || assert_publishable cmd/go
run "git add cmd/go/go.mod cmd/go/go.sum cmd/go/main.go"
run "git commit -m 'cmd/go: v$CMDV (lang/go v$LANGV)'"
run "git tag cmd/go/v$CMDV"
run "git push origin cmd/go/v$CMDV"

# ---- the release branch, then main ----
# release fast-forwards: it is an ancestor of BASE (checked above), and the
# pins sit on top of BASE. The merge back into main is a merge commit, never
# a squash, so the tagged commits stay ancestors of main and the next
# release's ancestry check holds. If main moved on and the merge conflicts
# (a go.mod edited on main since BASE), the release itself is already out —
# the tags and the release branch are pushed — and only the merge is left
# to finish by hand.
if [ "$DRY_RUN" = 1 ]; then echo "==> release branch -> the pinned commits on ${BASE:0:9}"; else echo "==> release branch -> $(git rev-parse --short HEAD)"; fi
run "git push origin HEAD:refs/heads/release"
echo "==> merging the release back into main"
run "git checkout --quiet -B release-merge origin/main"
run "git merge --no-ff --no-edit -m 'Merge release cmd/go v$CMDV into main' release-work"
run "git push origin release-merge:main"
[ "$ORIG" = HEAD ] || run "git checkout --quiet $ORIG"

echo "==> Done. Install with:"
echo "    go install github.com/boru-lang/boru/cmd/go/boru@v$CMDV"
