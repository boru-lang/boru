#!/usr/bin/env bash
# scripts/test-modcache.sh — the published modules' tests, run where a
# consumer runs them (`make test-modcache`).
#
# A consumer has a module from the module cache: its zip — the module's own
# directory and the repository's LICENSE, nothing else of the repository —
# unpacked read-only at <module>@<version>. `go test` of a dependency runs
# there, so a test that reads a file the repository keeps beside the module
# (a spec corpus, another module's fixture, a document) finds nothing, and
# one that writes into its own directory is refused. Such a test asks for
# its file through fromRepo (fromrepo_test.go, one copy per test package)
# and is skipped outside the repository; this script is what finds the test
# that does not ask.
#
# It builds what the go command would for a commit, and tests from it:
#
#   1. each published module's zip, from `git archive` of its directory —
#      how the go command itself reads a module out of a repository — with
#      the root LICENSE added, as the go command adds it;
#   2. a file:// module proxy that serves every one of them, each at a
#      version that names its content (below: "the version is the content");
#   3. a scratch module that requires them all, with a `replace` to that
#      version for whatever version a go.mod asks of a sibling (the
#      `replace` lines in the modules' own go.mod files count only where the
#      module is the main one; here it is not);
#   4. `go test <module>/...` for each module asked for, from a module cache
#      of the run's own.
#
# The go command checks each zip as it unpacks it, so a file a module zip
# cannot carry (a name Windows refuses, a go.mod below the module's root)
# fails here and not at the first `go get` of a release.
#
#   scripts/test-modcache.sh [-r <rev>] [-m "dir dir …"] [-- <go test flag>…]
#     -r   the commit to test (default HEAD). A zip is built from a commit:
#          what is not committed is not tested.
#     -m   the modules to test (default: PUBLISHED_MODULES in the Makefile).
#          Every published module is in the proxy whichever are tested.
#     --   passed on to go test: `-- -v` lists the tests that skip,
#          `-- -run TestCoreSpec` runs one.
#
# Third-party modules come from the download cache of the module cache
# already on this machine where it has them, and from GOPROXY where not.
# One run at a time per user: the run's directory is a fixed path (below).
# Progress is on stderr: a line as each module starts and ends, and a
# heartbeat (MODCACHE_HEARTBEAT seconds, default 20) while one runs.
#
# test/go/docexamples/modcachelane_test.go runs this script on a repository
# made for it, across two commits: what a green run here never shows — a
# test that reads beside its module failing the run, one run's directory
# serving the next commit.
set -uo pipefail
cd "$(dirname "$0")/.."

rev=HEAD modules=""
while [ $# -gt 0 ]; do
  case "$1" in
    -r) rev=${2:?-r needs a commit}; shift 2 ;;
    -m) modules=${2:?-m needs module directories}; shift 2 ;;
    --) shift; break ;;
    *) echo "usage: scripts/test-modcache.sh [-r <rev>] [-m \"dir dir …\"] [-- <go test flag>…]" >&2; exit 2 ;;
  esac
done
published=$(sed -n 's/^PUBLISHED_MODULES := //p' Makefile)
[ -n "$published" ] || { echo "test-modcache: the Makefile has no PUBLISHED_MODULES line" >&2; exit 1; }
[ -n "$modules" ] || modules=$published
for m in $modules; do
  case " $published " in
    *" $m "*) ;;
    *) echo "test-modcache: $m is not a published module (PUBLISHED_MODULES: $published)" >&2; exit 2 ;;
  esac
done
commit=$(git rev-parse --verify --quiet "$rev^{commit}") \
  || { echo "test-modcache: no such commit: $rev" >&2; exit 2; }

# One directory for the run, at the same path every time: the build cache
# keys a compiled package by the directory its sources are in, so at a
# fresh path a run would compile every dependency again, every run. It is
# removed on the way out, and on the way in when the run that left it is
# gone. The module cache is read-only, directories included: made writable
# to be removed.
tmp=${TMPDIR:-/tmp}/boru-test-modcache-$(id -u) beat=""
sweep() { chmod -R u+w "$tmp" 2> /dev/null; rm -rf "$tmp"; }
if [ -e "$tmp" ]; then
  other=$(cat "$tmp/pid" 2> /dev/null || true)
  if [ -n "$other" ] && kill -0 "$other" 2> /dev/null; then
    echo "test-modcache: another run (pid $other) is at work in $tmp — one at a time" >&2
    exit 1
  fi
  sweep
fi
mkdir -m 700 "$tmp" || { echo "test-modcache: cannot make $tmp" >&2; exit 1; }
echo $$ > "$tmp/pid"
trap '[ -z "$beat" ] || kill "$beat" 2> /dev/null; sweep' EXIT

# ---- 1 and 2: the zips, in a proxy ---------------------------------------
# The version is the content. The go command takes what a module cache
# holds at <module>@<version> to be that version for good: it keeps an index
# of the directory's packages — which files, what each imports — in the
# build cache, under the directory's PATH and nothing of what is in it. The
# run's directory is the same path every run, and the build cache outlives
# the run. Were every commit served as one version, the next run would read
# this run's index: a test file the next commit adds would not be compiled,
# and its tests would pass by not running. So a module's version here is
# v0.0.0-t<a hash of its tree and of the licence added to it> — the same
# directory for the same content, where the index and the compiled packages
# are both right, and another directory for anything else.
proxy=$tmp/proxy
when=$(TZ=UTC git show -s --format=%cd --date=format-local:%Y-%m-%dT%H:%M:%SZ "$commit")
path_of() { git show "$commit:$1/go.mod" | awk '$1 == "module" { print $2; exit }'; }
licence="" licence_id=""
if licence_id=$(git rev-parse --verify --quiet "$commit:LICENSE"); then
  git show "$commit:LICENSE" > "$tmp/LICENSE"
  licence=$tmp/LICENSE
fi
for d in $published; do
  path=$(path_of "$d")
  [ -n "$path" ] || { echo "test-modcache: $d has no go.mod at ${commit:0:9}" >&2; exit 1; }
  at=$proxy/$path/@v
  mkdir -p "$at"
  add=$licence add_id=$licence_id
  if git cat-file -e "$commit:$d/LICENSE" 2> /dev/null; then add="" add_id=""; fi # the module's own wins
  v=v0.0.0-t$(printf '%s\n%s\n' "$(git rev-parse "$commit:$d")" "$add_id" | git hash-object --stdin | cut -c1-12)
  # core.autocrlf and core.eol as the go command sets them for this read.
  # The tree is the module's directory alone, so of .gitattributes only the
  # files inside it apply; the repository's root one asks for LF, which the
  # blobs already are.
  git -c core.autocrlf=input -c core.eol=lf archive --format=zip \
    --prefix="$path@$v/" ${add:+--add-file="$add"} "$commit:$d" > "$at/$v.zip" \
    || { echo "test-modcache: could not archive $d at ${commit:0:9}" >&2; exit 1; }
  git show "$commit:$d/go.mod" > "$at/$v.mod"
  printf '{"Version":"%s","Time":"%s"}\n' "$v" "$when" > "$at/$v.info"
  echo "$v" > "$at/list"
  echo "$path $v" >> "$tmp/versions"
done
cut -d' ' -f1 "$tmp/versions" > "$tmp/paths"

# ---- 3: the consumer ------------------------------------------------------
# Its go.sum starts as the modules' own, so a third-party module the
# download cache already holds is verified against the line the repository
# committed and nothing is asked of the checksum database.
have=$(go env GOMODCACHE)/cache/download
mkdir "$tmp/consumer"
{
  echo "module example.test/consumer"
  echo
  echo "go $(git show "$commit:${published%% *}/go.mod" | awk '$1 == "go" { print $2; exit }')"
  echo
  sed 's/^/require /' "$tmp/versions"
  echo
  sed 's/^\([^ ]*\) \(.*\)$/replace \1 => \1 \2/' "$tmp/versions"
} > "$tmp/consumer/go.mod"
for d in $published; do git show "$commit:$d/go.sum" 2> /dev/null || true; done | sort -u > "$tmp/consumer/go.sum"

export GOWORK=off GOFLAGS=-mod=mod GOMODCACHE=$tmp/modcache
GONOSUMDB=$(paste -sd, "$tmp/paths")${GONOSUMDB:+,$GONOSUMDB}
GOPROXY=file://$proxy,file://$have,$(go env GOPROXY)
export GONOSUMDB GOPROXY

# ---- 4: the tests ---------------------------------------------------------
total=$(printf '%s\n' $modules | grep -c .)
start=$(date +%s) done_n=0 now=""
progress() { # progress <what>
  echo "==> test-modcache: $1 [$done_n/$total modules, $((done_n * 100 / total))%, $(($(date +%s) - start))s elapsed]" >&2
}
echo "==> test-modcache: ${commit:0:9} — $total of $(grep -c . "$tmp/paths") published modules, from a module cache" >&2
if [ "$(id -u)" = 0 ]; then
  echo "==> test-modcache: running as root, which a read-only directory does not stop: a test that writes into its own package directory passes here and fails for a consumer (CI runs this unprivileged)" >&2
fi

failed=""
for m in $modules; do
  now=$m pattern=$(path_of "$m")/...
  progress "$m: go test $pattern"
  # The heartbeat's sleep keeps none of this script's output open: killed
  # mid-sleep it would otherwise hold a pipe the caller is reading to its end.
  ( while sleep "${MODCACHE_HEARTBEAT:-20}" > /dev/null 2>&1; do progress "$now: testing"; done ) &
  beat=$!
  rc=0
  # -count=1, as on every lane's go test (the Makefile says why, at `test`):
  # the tests are run, whatever result the go command has kept.
  ( cd "$tmp/consumer" && go test -count=1 ${1+"$@"} "$pattern" ) || rc=$?
  kill "$beat" 2> /dev/null; wait "$beat" 2> /dev/null; beat=""
  done_n=$((done_n + 1))
  if [ "$rc" = 0 ]; then
    progress "$m: ok"
  else
    failed="$failed $m"
    progress "$m: FAILED (go test exit $rc)"
    [ -z "${GITHUB_ACTIONS:-}" ] || echo "::error title=test-modcache::$m: its tests fail from a module cache"
  fi
done

if [ -n "$failed" ]; then
  echo "==> test-modcache: FAILED —$failed. A consumer's \`go test\` of the module fails the same way. A test that reads a file outside its module's directory asks for it through fromRepo (fromrepo_test.go), which skips it where the repository is not; one that writes beside its sources writes to t.TempDir() instead."
  exit 1
fi
echo "==> test-modcache: every test of $(echo $modules | tr ' ' ',') passes or skips from a module cache"
