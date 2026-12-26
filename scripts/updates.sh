#!/usr/bin/env bash
# scripts/updates.sh — what keeps a dependency update mergeable.
#
# The update bot (.github/dependabot.yml) raises third-party requirements
# in the workspace's Go modules, a group of them at a time, and opens one
# pull request for the group. For that pull request to be right on its
# own, two things have to hold, and this script checks both.
#
#   modules      the workspace's Go modules (the `use` lines of go.work),
#                one a line, each after every module it requires. That is
#                the order the bot is given: it updates a directory with
#                the files it has already changed in the ones before it,
#                so a module is updated against its siblings as updated.
#   bot-check    the bot's configuration names exactly those directories,
#                in that order, between its BEGIN and END marks. A module
#                the list misses is never updated, and nothing else would
#                say so.
#   bot-sync     writes that list.
#   tidy-check   every module's go.mod and go.sum are what `go mod tidy`
#                writes, each module on its own go.mod (GOWORK=off: what a
#                consumer of the published module resolves). An update
#                that raises a requirement in one module can leave behind a
#                sibling that names the same requirement; this is where
#                that shows, with the difference.
#   tidy         tidies every module, in the same order, and checks.
#
#   UPDATES_ROOT=<dir>   the tree to work on (default: this repository)
#   HEARTBEAT=<seconds>  how often tidy and tidy-check say they still run
#                        (20); 0 for a caller that says so itself
#
# Needs go and jq, and for tidy and tidy-check the modules' dependencies:
# the module cache, or the network. test/go/docexamples/updates_test.go
# runs every command over a small workspace of its own.
set -uo pipefail

# tidy and tidy-check are a second with the module cache warm. With it
# cold, or the proxy slow, they fetch for as long as that takes and a tidy
# module has nothing to print. So they name each module as they reach it,
# with how far down the list that is, and run under the heartbeat, which
# speaks while one module takes long (AGENTS.md, "Transient tasks report
# progress"). Before the `cd`: $0 may be a relative path.
case "${1:-}" in
  tidy|tidy-check)
    if [ $# = 1 ] && [ -z "${UPDATES_UNDER_HEARTBEAT:-}" ]; then
      UPDATES_UNDER_HEARTBEAT=1 exec bash "$(dirname "$0")/with-heartbeat.sh" "updates $1" bash "$0" "$1"
    fi ;;
esac
self=$(cd "$(dirname "$0")" && pwd)/$(basename "$0")
cd "${UPDATES_ROOT:-$(dirname "$0")/..}" || exit 1

config=.github/dependabot.yml
begin='# BEGIN modules'
end='# END modules'

usage() { awk 'NR > 1 { if (!/^#/) exit; sub(/^# ?/, ""); print }' "$self" >&2; exit 2; }
[ $# = 1 ] || usage

for tool in go jq; do
  command -v "$tool" > /dev/null || { echo "updates: $tool is not on PATH" >&2; exit 1; }
done

# modules — a directory a line. Read with the go command, which knows what
# a go.work and a go.mod say; ordered here, so that the order is the same
# on every system: of the modules whose requirements are all listed, the
# first by name, again and again.
modules() {
  local dirs dir
  dirs=$(go work edit -json go.work | jq -r '(.Use // [])[].DiskPath' | sed 's|^\./||' | LC_ALL=C sort) || return 1
  [ -n "$dirs" ] || { echo "updates: go.work uses no module" >&2; return 1; }
  for dir in $dirs; do
    # its directory, its path, the paths it requires — of the go.mod in
    # that directory, named: left to look for one, the go command would
    # take a directory's parent's
    go mod edit -json "$dir/go.mod" \
      | jq -r --arg dir "$dir" '[$dir, .Module.Path] + [(.Require // [])[].Path] | join(" ")' || return 1
  done | awk '
    { dir[NR] = $1; at[$2] = $1; n = NR
      for (i = 3; i <= NF; i++) requires[NR] = requires[NR] " " $i }
    END {
      for (left = n; left > 0; left--) {
        chosen = 0
        for (m = 1; m <= n && !chosen; m++) {
          if (listed[dir[m]]) continue
          ready = 1
          k = split(requires[m], r, " ")
          for (i = 1; i <= k; i++)
            if ((r[i] in at) && !listed[at[r[i]]]) ready = 0
          if (ready) { print dir[m]; listed[dir[m]] = 1; chosen = 1 }
        }
        if (!chosen) { print "updates: the modules require each other in a circle" > "/dev/stderr"; exit 1 }
      }
    }'
}

# The list as the configuration holds it, and as it should.
bot_wanted() { modules | sed 's|^|      - /|'; }
bot_listed() {
  awk -v b="$begin" -v e="$end" '
    index($0, e) { if (!inside) bad = 1; inside = 0; ends++ }
    inside { print }
    index($0, b) { inside = 1; begins++ }
    END { if (bad || begins != 1 || ends != 1) exit 3 }' "$config"
}
marks_missing() {
  echo "updates: $config needs one '$begin' line and, after it, one '$end' line" >&2
}

bot_check() {
  local want have
  [ -f "$config" ] || { echo "updates: $config is missing" >&2; return 1; }
  want=$(bot_wanted) || return 1
  have=$(bot_listed) || { marks_missing; return 1; }
  if [ "$want" = "$have" ]; then
    echo "==> updates: $config names the workspace's $(printf '%s\n' "$want" | grep -c .) modules"
    return 0
  fi
  echo "==> updates: $config does not name the workspace's modules, each after the ones it requires"
  diff <(printf '%s\n' "$have") <(printf '%s\n' "$want") \
    | sed -n 's/^< *- /    listed, and no module of the workspace or out of place: /p; s/^> *- /    missing or out of place: /p'
  echo "    run: scripts/updates.sh bot-sync"
  return 1
}

bot_sync() {
  local want scratch
  [ -f "$config" ] || { echo "updates: $config is missing" >&2; return 1; }
  want=$(bot_wanted) || return 1
  bot_listed > /dev/null || { marks_missing; return 1; }
  scratch=$(mktemp)
  WANT=$want awk -v b="$begin" -v e="$end" '
    index($0, e) { inside = 0 }
    !inside { print }
    index($0, b) { inside = 1; print ENVIRON["WANT"] }' "$config" > "$scratch" && cat "$scratch" > "$config"
  rm -f -- "$scratch"
  bot_check
}

# reached <n> <total> <what> — how far down the list, on stderr.
reached() { echo "    [$1/$2, $(( $1 * 100 / $2 ))%] $3" >&2; }

tidy_check() {
  local mods m out untidy="" n=0 total
  mods=$(modules) || return 1
  total=$(printf '%s\n' "$mods" | grep -c .)
  for m in $mods; do
    n=$((n + 1))
    reached "$n" "$total" "tidy? $m"
    if out=$(cd "$m" && GOWORK=off go mod tidy -diff 2>&1); then continue; fi
    untidy="$untidy $m"
    echo "==> updates: $m is not tidy"
    printf '%s\n' "$out" | sed 's/^/    /' | head -60
  done
  if [ -n "$untidy" ]; then
    echo "==> updates: not tidy:$untidy"
    echo "    run: make tidy"
    return 1
  fi
  echo "==> updates: $total modules, every go.mod and go.sum tidy"
}

# One round, in that order: a module is tidied after everything it
# requires, so nothing it settled is unsettled later. The check that
# follows says whether it was enough.
tidy() {
  local mods m n=0 total
  mods=$(modules) || return 1
  total=$(printf '%s\n' "$mods" | grep -c .)
  for m in $mods; do
    n=$((n + 1))
    reached "$n" "$total" "go mod tidy: $m"
    ( cd "$m" && GOWORK=off go mod tidy ) || return 1
  done
  tidy_check
}

case "$1" in
  modules)    modules ;;
  bot-check)  bot_check ;;
  bot-sync)   bot_sync ;;
  tidy-check) tidy_check ;;
  tidy)       tidy ;;
  *)          usage ;;
esac
