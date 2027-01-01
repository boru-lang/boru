#!/usr/bin/env bash
#
# scripts/release.sh — release the published Go modules (RELEASING.md).
#
#   scripts/release.sh              the release
#   DRY_RUN=1 scripts/release.sh    all of it but the push: what would be released
#
# The modules are the Makefile's PUBLISHED_MODULES, in that order — each
# after the ones it requires. Every one of them gets the next patch after
# its last tag on the remote (v0.0.1 if it has none) — or the version
# RELEASE_VERSIONS names for it — and the tag <module>/vX.Y.Z.
#
# What is tagged. On main a module requires its siblings at v0.0.0 and
# replaces each with the directory beside it: one commit can change two
# modules at once, and every check that builds a module on its own go.mod
# sees the sibling that is in the tree. Nobody outside the repository can
# build from such a go.mod, so the release is a line of its own on top of
# the commit released: for each module in turn a commit that drops the
# replaces, requires each sibling at the version this release gives it, and
# sets `var Version` in the module's main.go where there is one — tagged.
# The `release` branch moves to the end of that line. main takes the line
# as history only, by a merge that keeps main's own files: its go.mod files
# stay as they were, and the tags are among its ancestors.
#
# Nothing is published until all of it is made and checked:
#
#   1. the remote is read: main, the release branch, the tags;
#   2. the line is built in a scratch repository — this checkout's files,
#      branches and tags are not touched — where the go command reads this
#      repository's modules from the tags just made, by its own VCS code,
#      into a module cache of the run's own;
#   3. scripts/release-verify.sh checks it there the way a user would,
#      and says what changed in each module's API since the release
#      before — on the Release workflow's page, below the versions, or
#      here where there is no such page;
#   4. the tags, the release branch and main go out in ONE atomic push:
#      all of them, or none.
#
# A failure anywhere before the push leaves the remote as it was, and a
# refused push publishes nothing. (The script this replaces pushed each tag
# as it went: a failure at the ninth module left eight tags out for good.)
#
#   RELEASE_COMMIT=<commit>  what to release (default HEAD). It must be on
#                            the remote's main and contain its release
#                            branch.
#   RELEASE_REMOTE=<remote>  the remote (default origin).
#                            scripts/release-rehearsal.sh names a scratch
#                            one.
#   RELEASE_GATED=1          the suite has passed on the commit
#                            (scripts/release-gate.sh says so in the
#                            Release workflow); without it `make test` runs
#                            on the commit first, in the scratch
#                            repository, and what it leaves there is no
#                            part of the release.
#   RELEASE_VERSIONS="core/go=0.2.0 lang/go=0.2.0"
#                            a module's version where it is not to be the
#                            next patch: a minor step, or the first 1.0.0.
#                            It must be above the module's last version.
#
# DRY_RUN and RELEASE_GATED are 1 or 0, and any other value is refused
# before anything is read: taken for "not 1", DRY_RUN=true would be the
# release. So is a RELEASE_REMOTE that is set and empty, which is not
# origin: whatever set it meant to name another.
#
# test/go/release/release_test.go runs this script on a repository made
# for it; scripts/release-rehearsal.sh runs it on this one, against a
# scratch remote.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$(pwd)
fail() { echo "release: $*" >&2; exit 1; }

# An empty DRY_RUN is refused with the rest: it is what `DRY_RUN=$dry`
# gives where nothing set `dry`, and it would be the release. An empty
# RELEASE_GATED is 0, which runs the suite.
DRY_RUN=${DRY_RUN-0}
GATED=${RELEASE_GATED:-0}
case "$DRY_RUN" in 0 | 1) ;; *) fail "DRY_RUN is 1 or 0, not '$DRY_RUN'" ;; esac
case "$GATED" in 0 | 1) ;; *) fail "RELEASE_GATED is 1 or 0, not '$GATED'" ;; esac
REMOTE=${RELEASE_REMOTE-origin}
[ -n "$REMOTE" ] || fail "RELEASE_REMOTE is set and empty: name the remote, or leave it unset for origin"

# ---- 1. the remote, and the commit --------------------------------------
# The remote is asked, not this checkout's copy of it: a tag left here by
# an experiment, or one not fetched yet, would give a module the wrong
# next version.
refs=$(git ls-remote "$REMOTE" 'refs/heads/main' 'refs/heads/release' 'refs/tags/*') \
  || fail "the remote ($REMOTE) cannot be read"
MAIN=$(awk '$2 == "refs/heads/main" { print $1 }' <<< "$refs")
LAST=$(awk '$2 == "refs/heads/release" { print $1 }' <<< "$refs")
[ -n "$MAIN" ] || fail "the remote ($REMOTE) has no main branch"
# shellcheck disable=SC2086 # the release branch is named only if there is one
git fetch --quiet --no-tags "$REMOTE" refs/heads/main ${LAST:+refs/heads/release} \
  || fail "main could not be fetched from the remote ($REMOTE)"

BASE=$(git rev-parse --verify --quiet "${RELEASE_COMMIT:-HEAD}^{commit}") \
  || fail "no such commit: ${RELEASE_COMMIT:-HEAD}"
git merge-base --is-ancestor "$BASE" "$MAIN" || fail "${BASE:0:9} is not on main"
if [ -n "$LAST" ]; then
  git merge-base --is-ancestor "$LAST" "$BASE" \
    || fail "the last release (the release branch, ${LAST:0:9}) is not merged into ${BASE:0:9}; merge release into main first"
fi

# ---- 2. the scratch repository ------------------------------------------
# It borrows this repository's objects and has no branch or tag of it:
# whatever the run makes there — a branch, fourteen tags — is gone with the
# directory.
WORK=$(mktemp -d "${TMPDIR:-/tmp}/boru-release.XXXXXX")
WORK=$(cd "$WORK" && pwd -P)
# What the run did is how it ends: a scratch directory that cannot be
# removed is said, and does not make a failure of a release that was
# pushed.
cleanup() {
  git -C "$ROOT" for-each-ref --format='delete %(refname)' refs/release-in refs/release-out \
    | git -C "$ROOT" update-ref --stdin 2> /dev/null || true
  rm -rf -- "$WORK" || echo "release: the scratch directory $WORK could not be removed" >&2
}
trap cleanup EXIT

gitdir=$(cd "$(git rev-parse --git-common-dir)" && pwd -P)
git init --quiet "$WORK/repo"
echo "$gitdir/objects" > "$WORK/repo/.git/objects/info/alternates"
[ ! -f "$gitdir/shallow" ] || cp "$gitdir/shallow" "$WORK/repo/.git/shallow"
for key in user.name user.email; do
  value=$(git config --get "$key" || true)
  [ -z "$value" ] || git -C "$WORK/repo" config "$key" "$value"
done
cd "$WORK/repo"
git checkout --quiet -B release-work "$BASE"

PUBLISHED=$(sed -n 's/^PUBLISHED_MODULES := //p' Makefile)
[ -n "$PUBLISHED" ] || fail "the Makefile of ${BASE:0:9} has no PUBLISHED_MODULES line"

# paths <module> — every module path its go.mod names, its own first.
paths() {
  ( cd "$1" && go mod edit -json ) \
    | sed -n 's/^[[:space:]]*"Path": "\([^"]*\)".*$/\1/p'
}
# The repository's path is the first module's, less its directory.
first=${PUBLISHED%% *}
[ -f "$first/go.mod" ] || fail "$first, a published module (PUBLISHED_MODULES), has no go.mod in ${BASE:0:9}"
path=$(paths "$first" | sed -n 1p)
REPO_PATH=${path%/"$first"}
[ "$REPO_PATH/$first" = "$path" ] \
  || fail "$first/go.mod names the module $path, which does not end in /$first: the tag $first/vX.Y.Z would not be its tag"

# go_release runs the go command the way the release needs it: with this
# repository's modules read from the scratch repository — which has the
# tags no remote has yet — and nothing of them kept in the machine's module
# cache, where a version that is never pushed would stand in for the real
# one for good. Other modules come from the machine's download cache where
# it has them: it is named as a proxy, a file:// URL in a list. The list
# is split at commas and bars, a URL's path ends at ? or #, and a %
# begins an escape: a directory's name can hold any of them, and what
# followed a comma would be read as the next proxy, a host to ask. The
# redirect is set for the go command alone: set for this script, its own
# push would go to the scratch repository too.
#
# go_release <label> <log> <arg…> — `go <arg…>`. It names every module it
# reads and is otherwise silent, for as long as a cold machine takes to
# fetch them: its words go to <log>, for a failure, and the heartbeat says
# under <label> that it still runs.
DOWNLOADS=$(go env GOMODCACHE)/cache/download
DOWNLOADS=${DOWNLOADS//\%/%25}; DOWNLOADS=${DOWNLOADS//,/%2C}; DOWNLOADS=${DOWNLOADS//|/%7C}
DOWNLOADS=${DOWNLOADS//\?/%3F}; DOWNLOADS=${DOWNLOADS//\#/%23}
PROXY=$(go env GOPROXY)
go_release() {
  local label=$1 log=$2
  shift 2
  # shellcheck disable=SC2016 # the inner shell expands its own arguments
  GOFLAGS=-modcacherw \
  GOPRIVATE="$REPO_PATH" GONOPROXY="$REPO_PATH" GONOSUMDB="$REPO_PATH" \
  GOMODCACHE="$WORK/modcache" GOPROXY="file://$DOWNLOADS,$PROXY" \
  GIT_CONFIG_COUNT=1 \
  GIT_CONFIG_KEY_0="url.file://$WORK/repo.insteadOf" GIT_CONFIG_VALUE_0="https://$REPO_PATH" \
  bash "$ROOT/scripts/with-heartbeat.sh" "$label" sh -c 'exec "$@" 2> "$0"' "$log" go "$@"
}

# siblings <module> — the modules of this repository its go.mod names, in a
# require or a replace, as directories.
siblings() {
  local own="$REPO_PATH/$1" path
  paths "$1" \
    | while IFS= read -r path; do
        case "$path" in
          "$own") ;;
          "$REPO_PATH"/*) echo "${path#"$REPO_PATH"/}" ;;
        esac
      done | sort -u
}

# pins <module> — the siblings its go.mod requires, with their versions:
# "core/go v0.0.1, check/go v0.0.1".
pins() {
  awk -v p="$REPO_PATH/" '
    { for (i = 1; i < NF; i++)
        if (index($i, p) == 1 && $(i + 1) ~ /^v[0-9]/)
          printf "%s%s %s", (n++ ? ", " : ""), substr($i, length(p) + 1), $(i + 1) }
    END { if (n) print "" }' "$1/go.mod"
}

# The list is data, and so is the order it must be in: a module's siblings
# are read from its own go.mod, and each has to be a published module that
# comes before it — its tag is what the module's pin resolves to.
seen=""
for m in $PUBLISHED; do
  [ -f "$m/go.mod" ] || fail "$m, a published module (PUBLISHED_MODULES), has no go.mod in ${BASE:0:9}"
  path=$(paths "$m" | sed -n 1p)
  [ "$path" = "$REPO_PATH/$m" ] \
    || fail "$m/go.mod names the module $path, not $REPO_PATH/$m: the tag $m/vX.Y.Z would not be its tag"
  required=$(siblings "$m")
  for s in $required; do
    case " $seen " in
      *" $s "*) continue ;;
    esac
    case " $PUBLISHED " in
      *" $s "*) fail "PUBLISHED_MODULES lists $m before $s, which it requires: a module comes after the ones it requires" ;;
      *) fail "$m requires $s, which is not a published module (PUBLISHED_MODULES in the Makefile)" ;;
    esac
  done
  seen="$seen $m"
done

# The tags the remote has of these modules come into the scratch repository
# too, and of the modules the last release was made from: the release is
# built beside the ones before it, as it will stand on the remote. The
# check tells this release's tags from theirs, and reads each module as the
# release before had it. They come by way of this repository — it has the
# remote, and whatever credentials reach it — under names of their own: no
# tag of this checkout is made or moved. (A run that was killed may have
# left such names: they are not the remote's tags of today, and go first.)
git -C "$ROOT" for-each-ref --format='delete %(refname)' refs/release-in \
  | git -C "$ROOT" update-ref --stdin
specs="" wanted="" theirs=""
[ -z "$LAST" ] || theirs=$(git show "$LAST:Makefile" 2> /dev/null | sed -n 's/^PUBLISHED_MODULES := //p') || true
for m in $PUBLISHED $theirs; do
  case " $wanted " in *" $m "*) continue ;; esac
  wanted="$wanted $m"
  specs="$specs +refs/tags/$m/*:refs/release-in/tags/$m/*"
done
# shellcheck disable=SC2086 # one refspec a word
git -C "$ROOT" fetch --quiet --no-tags "$REMOTE" $specs \
  || fail "the tags of the remote ($REMOTE) could not be fetched"
git -C "$ROOT" for-each-ref --format='create refs/tags/%(refname:lstrip=3) %(objectname)' refs/release-in/tags \
  | git update-ref --stdin

# last_version <module> — its last vX.Y.Z tag on the remote, less the v;
# nothing for a module never tagged. The numbers are compared as numbers:
# v0.3.10 is after v0.3.9.
VERSION='(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)'
last_version() {
  awk -v p="refs/tags/$1/v" 'index($2, p) == 1 { print substr($2, length(p) + 1) }' <<< "$refs" \
    | grep -E "^$VERSION\$" | sort -t. -k1,1n -k2,2n -k3,3n | tail -1 || true
}

# The versions asked for. Each is looked at before anything is made: a
# module of the release, a version, above the module's last — a tag never
# goes back — and below 2, where Go wants the major version in the module's
# path as well.
asked=""
for entry in ${RELEASE_VERSIONS:-}; do
  m=${entry%%=*}
  v=${entry#*=}
  v=${v#v}
  [ "$entry" != "$m" ] || fail "RELEASE_VERSIONS: '$entry' is not <module>=<version>"
  case " $PUBLISHED " in
    *" $m "*) ;;
    *) fail "RELEASE_VERSIONS names $m, which is not a published module (PUBLISHED_MODULES in the Makefile)" ;;
  esac
  case " $asked " in
    *" $m="*) fail "RELEASE_VERSIONS names $m twice" ;;
  esac
  grep -qE "^$VERSION\$" <<< "$v" || fail "RELEASE_VERSIONS: '${entry#*=}' is not a version (X.Y.Z) for $m"
  [ "${v%%.*}" -lt 2 ] \
    || fail "RELEASE_VERSIONS gives $m v$v: a major version above 1 belongs in the module's path too (…/v${v%%.*}), which this script does not write"
  last=$(last_version "$m")
  if [ -n "$last" ]; then
    newest=$(printf '%s\n%s\n' "$last" "$v" | sort -t. -k1,1n -k2,2n -k3,3n | tail -1)
    if [ "$newest" != "$v" ] || [ "$v" = "$last" ]; then
      fail "RELEASE_VERSIONS gives $m v$v, which is not above its last version, v$last"
    fi
  fi
  asked="$asked $m=$v"
done

# The plan: a module, its version, and a word where the version was asked
# for. The next patch otherwise; 0.0.1 for a module never tagged.
for m in $PUBLISHED; do
  last=$(last_version "$m")
  case " $asked " in
    *" $m="*)
      v=${asked##* "$m"=}
      echo "$m ${v%% *} as asked${last:+ (its last is v$last)}" ;;
    *)
      if [ -z "$last" ]; then
        echo "$m 0.0.1"
      else
        echo "$m ${last%.*}.$(( 10#${last##*.} + 1 ))"
      fi ;;
  esac
done > "$WORK/plan"
version_of() { awk -v m="$1" '$1 == m { print $2 }' "$WORK/plan"; }

count=$(wc -l < "$WORK/plan" | tr -d ' ')
echo "==> release: $count modules from ${BASE:0:9} ($(git log -1 --format=%s "$BASE"))"
awk '{ note = ""; for (i = 3; i <= NF; i++) note = note " " $i
       line = sprintf("    %-20s v%s", $1, $2); print (note == "" ? line : line " " note) }' "$WORK/plan"

if [ "$DRY_RUN" = 1 ]; then
  echo "==> release: a dry run does not run the suite"
elif [ "$GATED" = 1 ]; then
  echo "==> release: CI and the daily build passed ${BASE:0:9} (scripts/release-gate.sh)"
else
  echo "==> release: the full suite, on ${BASE:0:9}"
  make test || fail "the suite failed on ${BASE:0:9}: nothing is released"
  # A release is the commit's files and the pins: nothing of what a suite
  # leaves in the tree it ran in.
  git reset --quiet --hard
  git clean --quiet -fd
fi

# pin <module> — its go.mod as a user gets it: no replace of a sibling, and
# each sibling required at the version this release gives it.
pin() {
  local m=$1 s required edits=""
  required=$(siblings "$m")
  for s in $required; do
    edits="$edits -dropreplace=$REPO_PATH/$s -require=$REPO_PATH/$s@v$(version_of "$s")"
  done
  : > "$WORK/tidy.log"
  # shellcheck disable=SC2086 # one flag a word
  ( cd "$m" &&
    { [ -z "$edits" ] || go mod edit $edits 2> "$WORK/tidy.log"; } &&
    go_release "release: $m, go mod tidy" "$WORK/tidy.log" mod tidy
  ) || { cat "$WORK/tidy.log" >&2; fail "$m: its go.mod could not be pinned and tidied"; }
}

# publishable <module> — its go.mod has no replace and no exclude left: of
# a module that is not a sibling, the pin drops neither. `go install`
# refuses a command whose go.mod has one, and a library's are ignored by
# whoever requires it, who then builds with something else than the
# library was tested with.
publishable() {
  local m=$1 json
  json=$(cd "$m" && go mod edit -json)
  ! grep -q '"Replace": \[' <<< "$json" \
    || fail "$m/go.mod has a replace directive that is not of a sibling: nobody outside the repository gets it"
  ! grep -q '"Exclude": \[' <<< "$json" \
    || fail "$m/go.mod has an exclude directive: nobody outside the repository gets it"
}

# stamp <module> <version> — a main.go that says its version says this one.
stamp() {
  local file="$1/main.go"
  [ -f "$file" ] || return 0
  sed "s/^var Version = \"[^\"]*\"/var Version = \"$2\"/" "$file" > "$WORK/stamped"
  cat "$WORK/stamped" > "$file"
}

tags=""
while read -r m v _ <&3; do
  echo "==> release: $m v$v"
  pin "$m"
  publishable "$m"
  stamp "$m" "$v"
  if [ -n "$(git status --porcelain)" ]; then
    git add -A
    required=$(pins "$m")
    if [ -n "$required" ]; then
      git commit --quiet -m "$m: v$v" -m "Requires $required."
    else
      git commit --quiet -m "$m: v$v"
    fi
  fi
  git tag "$m/v$v"
  tags="$tags $m/v$v"
done 3< "$WORK/plan"
LINE=$(git rev-parse HEAD)

# main takes the line as history: `ours` keeps every file of main as it
# is, so main moves on with the siblings beside it, the merge cannot
# conflict whatever main has gained since the commit released, and the
# release branch is an ancestor of the next commit to be released. (`ours`
# never fast-forwards: main gets a merge of its own even where it is the
# commit released.)
git checkout --quiet -B release-merge "$MAIN"
git merge --quiet -s ours release-work \
  -m "Merge the release of ${BASE:0:9} into main" \
  -m "$(awk '{ printf "%s v%s\n", $1, $2 }' "$WORK/plan")" \
  -m "History only: main keeps its own files. The go.mod files that pin these versions, and the version the command says, are on the release branch and under the tags."
MERGED=$(git rev-parse HEAD)

# ---- 3. the check, before anything is out --------------------------------
# (Of what is on this machine: the public proxy is asked once the release
# is pushed, whatever the environment says — the Release workflow does.)
echo "==> release: checking the release as built, before it is pushed"
RELEASE_REPO="$WORK/repo" RELEASE_MODCACHE="$WORK/modcache" RELEASE_PUBLIC=0 \
  RELEASE_API_REPORT="$WORK/api.md" bash "$ROOT/scripts/release-verify.sh"
# What changed in each module's API since the release before, as the check
# read it: on the workflow's page, below the versions (summary, below) —
# or here, where there is no such page.
[ -n "${GITHUB_STEP_SUMMARY:-}" ] || cat "$WORK/api.md"

# ---- 4. the push ----------------------------------------------------------
# The refs come into this repository under names of their own — no tag and
# no branch of it changes — because this is the repository that can push:
# it has the remote, and whatever credentials reach it.
cd "$ROOT"
out="+refs/heads/release-work:refs/release-out/release +refs/heads/release-merge:refs/release-out/main"
push="refs/release-out/release:refs/heads/release refs/release-out/main:refs/heads/main"
for t in $tags; do # this release's: the scratch repository has the earlier ones too
  out="$out +refs/tags/$t:refs/release-out/tags/$t"
  push="$push refs/release-out/tags/$t:refs/tags/$t"
done
# shellcheck disable=SC2086 # one refspec a word
git fetch --quiet --no-tags "$WORK/repo" $out

summary() { # summary <heading> — the versions and the API, for the workflow's page
  [ -n "${GITHUB_STEP_SUMMARY:-}" ] || return 0
  { echo "### $1"
    echo
    echo "From \`${BASE:0:9}\`. The release branch: \`${LINE:0:9}\`."
    echo
    echo "| module | version |"
    echo "|---|---|"
    awk '{ printf "| `%s` | `v%s` |\n", $1, $2 }' "$WORK/plan"
    echo
    cat "$WORK/api.md"
  } >> "$GITHUB_STEP_SUMMARY"
}

if [ "$DRY_RUN" = 1 ]; then
  echo "==> release: a dry run pushes nothing. The release would push to $REMOTE:"
  list=${tags# }
  echo "    $count tags    ${list// /, }"
  echo "    release    ${LINE:0:9}"
  echo "    main       ${MERGED:0:9}, the release merged in as history"
  summary "Dry run: what a release would tag"
  exit 0
fi
# shellcheck disable=SC2086 # one refspec a word
git push --quiet --atomic "$REMOTE" $push \
  || fail "the push was refused: nothing is released"
echo "==> release: pushed to $REMOTE — $count tags, the release branch (${LINE:0:9}) and main (${MERGED:0:9})"
summary "Released"
