#!/usr/bin/env bash
# scripts/with-heartbeat.sh — run a command that says nothing while it
# works, and say for it that it still does.
#
#   scripts/with-heartbeat.sh <label> <command> [arg…]
#   HEARTBEAT=<seconds>    how often (20); 0 runs the command with none
#
# While the command runs, a line on stderr every HEARTBEAT seconds:
#
#   ==> kg graph: still running, 40s elapsed
#
# The command's own output, its input and its exit status pass through
# untouched. A signal sent to the process group — Ctrl-C, `timeout`, a
# cancelled CI step — ends the command and the wrapper together; one sent
# to the wrapper alone ends the wrapper and its heartbeat and leaves the
# command to finish, as under any script that runs one.
#
# This is for a task with no unit to count: one program that computes for
# a minute and prints at the end. AGENTS.md ("Transient tasks report
# progress") asks every task for a line at least every 30 seconds, and of
# such a task for the phase and the elapsed time. A task that walks a list
# says how far down the list it is instead — scripts/vuln.sh does.
set -uo pipefail
if [ $# -lt 2 ]; then
  echo "usage: scripts/with-heartbeat.sh <label> <command> [arg…]" >&2
  exit 2
fi
label=$1; shift
every=${HEARTBEAT:-20}
case "$every" in
  ''|*[!0-9]*)
    echo "with-heartbeat: HEARTBEAT is a whole number of seconds, not '$every'" >&2
    exit 2 ;;
esac
[ "$every" != 0 ] || exec "$@"

start=$(date +%s)
# Two things the heartbeat must not do. Hold the caller's pipe: its sleep
# keeps none of this script's output open, or killed mid-sleep it would
# hold a pipe the caller is reading to its end. Outlive this script: it
# looks for it ($$) before every line, so a wrapper killed outright, with
# no chance to stop its heartbeat, is not followed by "still running" for
# good (once whoever ran the wrapper has collected it, as make and a shell
# do at once: until then a killed process still has its entry).
( while sleep "$every" > /dev/null 2>&1 && kill -0 $$ 2> /dev/null; do
    echo "==> $label: still running, $(( $(date +%s) - start ))s elapsed" >&2
  done ) &
beat=$!
trap 'kill "$beat" 2> /dev/null' EXIT
"$@"
rc=$?
kill "$beat" 2> /dev/null; wait "$beat" 2> /dev/null
trap - EXIT
exit "$rc"
