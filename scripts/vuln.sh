#!/usr/bin/env bash
# scripts/vuln.sh — the vulnerability gate (`make vuln`).
#
# govulncheck over every Go module at its symbol level: a finding is a
# known vulnerability whose vulnerable function the module's own code
# REACHES, not one that merely sits in a module it requires. What a
# finding does depends on who can fix it:
#
#   in a dependency          FAILS. The fix is a file in this repository:
#                            raise the requirement in the go.mod that
#                            carries it.
#   in the standard library  reported, never fails. The fix is the Go
#                            release a binary is BUILT with — the builder's
#                            choice, and no file here. CI scans with the
#                            newest patch release of the modules' minimum
#                            Go line (scripts/go-version.sh), where the
#                            list is normally empty; one that stays means
#                            the line is out of support and the `go`
#                            directive is due to rise.
#
# Each module is scanned on ITS OWN go.mod (GOWORK=off): that is the
# requirement graph a consumer of the published module resolves, and the
# one `go install` builds the CLI from. The workspace would answer for a
# union of every module's requirements that nobody builds — it resolves
# golang.org/x/text three minor versions above what lang/go asks for.
#
# A scan that does not run (packages that do not load, no database) fails
# the gate: an unscanned module is not a clean one.
#
#   scripts/vuln.sh [-m "dir dir …"]    default: every module the Makefile lists
#   VULNDB=<url> scripts/vuln.sh        another database (file:// for a local copy)
#   VULN_HEARTBEAT=<seconds>            how often a running scan says so (20)
#   VULN_ROOT=<dir>                     the tree to scan (default: this
#                                       repository) — another checkout, with
#                                       its own Makefile's module list, or
#                                       the modules of it that -m names. The
#                                       release watch scans the last release
#                                       this way, with today's gate: the
#                                       modules that release publishes
#                                       (.github/workflows/release-watch.yml;
#                                       scripts/ci-steps.sh, vuln-release).
#
# The report is on stdout. Progress is on stderr: a line as each module's
# scan ends, and the heartbeat. test/go/docexamples/vulngate_test.go runs
# this script against recorded scans — the findings a real one seldom shows.
#
# The go command on PATH must be the toolchain the modules build with.
# govulncheck asks it for its version with module mode off — where no
# toolchain switch happens — and type-checks the standard library as that
# version, so an older go on PATH fails every module with "requires
# go1.27 or later". CI's setup installs the right one; locally, put it
# first on PATH.
set -uo pipefail
cd "${VULN_ROOT:-$(dirname "$0")/..}" || exit 1

modules=""
while [ $# -gt 0 ]; do
  case "$1" in
    -m) modules=$2; shift 2 ;;
    *) echo "usage: scripts/vuln.sh [-m \"dir dir …\"]" >&2; exit 2 ;;
  esac
done
[ -n "$modules" ] || modules=$(sed -n 's/^MODULES := //p' Makefile)

for tool in govulncheck jq; do
  command -v "$tool" > /dev/null || {
    echo "vuln: $tool is not on PATH" >&2
    [ "$tool" != govulncheck ] || echo "  go install golang.org/x/vuln/cmd/govulncheck@latest" >&2
    exit 1
  }
done

tmp=$(mktemp -d); beat=""
trap '[ -z "$beat" ] || kill "$beat" 2> /dev/null; rm -rf "$tmp"' EXIT

# The scans run side by side and say nothing until every one is in — over
# a minute here, and silence that long reads as a hang (AGENTS.md,
# "Transient tasks report progress"). So: a line on stderr as each
# module's scan ends, and a heartbeat for the stretch in which none does.
total=$(printf '%s\n' $modules | grep -c .)
start=$(date +%s)
progress() { # progress <what> — how far the scans are
  local n
  n=$(find "$tmp" -name '*.rc' | grep -c . || true)
  echo "==> vuln: $1 [$n/$total modules scanned, $((n * 100 / total))%, $(($(date +%s) - start))s elapsed]" >&2
}

# scan_one <module dir> — the scan's JSON stream in $tmp/<label>.json, what
# it wrote to stderr in .err, its exit status in .rc. With -format json the
# status says whether the scan RAN; the findings are classified below.
scan_one() {
  local dir=$1 label rc=0
  label=$(echo "$dir" | tr / _)
  ( cd "$dir" && GOWORK=off govulncheck ${VULNDB:+-db "$VULNDB"} -format json ./... ) \
    > "$tmp/$label.json" 2> "$tmp/$label.err" || rc=$?
  if [ "$dir" = wpg ]; then # the playground's entry point builds only for js/wasm
    ( cd "$dir" && GOWORK=off GOOS=js GOARCH=wasm govulncheck ${VULNDB:+-db "$VULNDB"} -format json ./wasm/ ) \
      >> "$tmp/$label.json" 2>> "$tmp/$label.err" || rc=$?
  fi
  echo "$rc" > "$tmp/$label.rc"
  progress "$dir done"
}
export -f scan_one progress
export tmp VULNDB total start
# The heartbeat's sleep keeps none of this script's output open: killed
# mid-sleep it would otherwise hold a pipe the caller is reading to its end.
( while sleep "${VULN_HEARTBEAT:-20}" > /dev/null 2>&1; do progress "scanning"; done ) &
beat=$!
printf '%s\n' $modules | xargs -P "$(nproc 2>/dev/null || echo 4)" -I{} bash -c 'scan_one "$1"' _ {}
kill "$beat" 2> /dev/null; wait "$beat" 2> /dev/null; beat=""

# One line per vulnerability the module reaches, tab-separated:
#   kind (dep|std)  id  module  version found  version fixed  the vulnerable
#   function  the nearest frame of this repository's own code  summary
# The trace runs from the vulnerable function (frame 0) out to the entry
# point; a finding with no function in frame 0 is one govulncheck could
# only place in an imported package or a required module — not reached.
classify='
  def name: [(.package // ""), (.receiver // empty), (.function // "")] | join(".");
  ( [ .[] | .osv // empty | {key: .id, value: (.summary // "")} ] | from_entries ) as $summary
  | [ .[] | .finding // empty | select((.trace[0].function // "") != "") ]
  | group_by(.osv)[]
  | .[0] as $f
  | ( [ $f.trace[] | select((.module // "") | startswith("github.com/boru-lang/boru/")) ][0] ) as $own
  | [ (if $f.trace[0].module == "stdlib" then "std" else "dep" end),
      $f.osv,
      $f.trace[0].module,
      ($f.trace[0].version // "?"),
      ($f.fixed_version // ""),
      ($f.trace[0] | name),
      (if $own == null then "" else
         ($own | name) + " (" + ($own.position.filename // "?") + ":" + (($own.position.line // 0) | tostring) + ")"
       end),
      ($summary[$f.osv] // "")
    ] | @tsv'

annotate() { # annotate <error|warning> <text> — a GitHub annotation, in CI only
  [ -z "${GITHUB_ACTIONS:-}" ] || echo "::$1 title=vuln::$2"
}

# fields — a tab-separated stream with its tabs turned into the unit
# separator, for `IFS=$us read`. Bash reads a tab as whitespace and folds a
# run of them into one, so an EMPTY field — no fix released, no frame of
# this repository's code in the trace — would hand its place to the next
# one: the vulnerable function printed as the fixed version, and `go get`
# advised with it.
us=$'\037'
fields() { tr '\t' "$us"; }

failed=0
: > "$tmp/dep.all"; : > "$tmp/std.all"
for m in $modules; do
  label=$(echo "$m" | tr / _)
  rc=$(cat "$tmp/$label.rc" 2>/dev/null || echo 1)
  if [ "$rc" != 0 ]; then
    failed=1
    echo "==> vuln $m: THE SCAN DID NOT RUN (govulncheck exit $rc)"
    sed 's/^/    /' "$tmp/$label.err" | head -40
    annotate error "$m: the scan did not run (govulncheck exit $rc)"
    continue
  fi
  if ! jq -rs "$classify" "$tmp/$label.json" > "$tmp/$label.tsv" 2> "$tmp/$label.jqerr"; then
    failed=1
    echo "==> vuln $m: THE SCAN'S OUTPUT DID NOT PARSE"
    sed 's/^/    /' "$tmp/$label.jqerr" | head -10
    annotate error "$m: the scan's output did not parse"
    continue
  fi
  deps=$(grep -c '^dep	' "$tmp/$label.tsv" || true)
  stds=$(grep -c '^std	' "$tmp/$label.tsv" || true)
  echo "==> vuln $m: $deps reached in a dependency, $stds in the standard library"
  while IFS=$us read -r kind id module found fixed symbol own summary; do
    [ "$kind" = dep ] || continue
    failed=1
    echo "    FAIL $id  $module $found${fixed:+, fixed in $fixed} — $summary"
    echo "         $symbol${own:+, reached from $own}"
    annotate error "$m reaches $id in $module $found${fixed:+ (fixed in $fixed)}: $summary"
    printf '%s\t%s\t%s\n' "$id" "$module" "$fixed" >> "$tmp/dep.all"
  done < <(fields < "$tmp/$label.tsv")
  grep '^std	' "$tmp/$label.tsv" | cut -f2,4,5,8 >> "$tmp/std.all" || true
done

# The standard library's findings are the toolchain's, the same in every
# module that reaches them: one list for the run, not one per module.
if [ -s "$tmp/std.all" ]; then
  sort -u "$tmp/std.all" > "$tmp/std.uniq"
  n=$(grep -c . "$tmp/std.uniq")
  have=$(cut -f2 "$tmp/std.uniq" | head -1 | sed 's/^v/go/')
  want=$(cut -f3 "$tmp/std.uniq" | grep . | sort -V | tail -1 | sed 's/^v/go/')
  echo "==> vuln: $n reached in the standard library of $have — not a failure: the fix is the Go release a binary is built with${want:+ ($want clears every one that has a fix)}"
  while IFS=$us read -r id found fixed summary; do
    if [ -n "$fixed" ]; then fix="fixed in $(echo "$fixed" | sed 's/^v/go/')"; else fix="no fix released"; fi
    echo "    note $id  $fix — $summary"
  done < <(fields < "$tmp/std.uniq")
  annotate warning "$n vulnerabilities reached in the standard library of $have${want:+; $want clears every one that has a fix}"
fi

if [ "$failed" != 0 ]; then
  if [ -s "$tmp/dep.all" ]; then
    echo "==> vuln: FAILED — reached in a dependency: $(cut -f1 "$tmp/dep.all" | sort -u | paste -sd' ' -). Raise the requirement in each go.mod that carries it:"
    # One requirement per module — the highest version any of its findings
    # is fixed in — and, apart, what no release fixes: there `go get` has
    # nothing to offer.
    for module in $(cut -f2 "$tmp/dep.all" | sort -u); do
      best=$(awk -F'\t' -v m="$module" '$2 == m && $3 != "" { print $3 }' "$tmp/dep.all" | sort -V | tail -1)
      open=$(awk -F'\t' -v m="$module" '$2 == m && $3 == "" { print $1 }' "$tmp/dep.all" | sort -u | paste -sd' ' -)
      [ -z "$best" ] || echo "    go get $module@$best"
      [ -z "$open" ] || echo "    $module: no release fixes $open — stop reaching it, or replace the dependency"
    done
  else
    echo "==> vuln: FAILED — a scan did not run"
  fi
  exit 1
fi
echo "==> vuln: no module reaches a known vulnerability in a dependency"
