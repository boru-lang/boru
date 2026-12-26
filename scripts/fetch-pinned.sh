#!/usr/bin/env bash
# scripts/fetch-pinned.sh — fetch a file this repository pinned.
#
#   scripts/fetch-pinned.sh URL FILE
#
# Fetches URL and leaves it as FILE, if its sha256 is the one
# scripts/pinned-checksums.txt holds for that URL. A URL with no line
# there is not fetched; a fetch that fails is tried again, for two
# minutes; what comes with another checksum is not kept. Each of those is
# exit 1 with the reason on stderr, and FILE is as it was.
#
# It is how CI gets what it runs from another project's release — the lint
# tool (scripts/install-lint.sh) and the Lean tool (the spec job of
# ci.yml). The file is the one that was read into the list, whatever a
# host serves on the day; and no other project's script is fetched and
# run to do the fetching. CI used to fetch two such installers from the
# raw-content host, one of them from a default branch; that host answered
# 503 for a whole retry window three times on 2026-12-26, each time
# failing a job before anything of the repository had run.
#
#   PINNED_FETCH_RETRIES=<n>   how often a failed fetch is tried again (7,
#                              the wait doubling from a second: two
#                              minutes in all)
#
# test/go/docexamples/fetchpinned_test.go runs a copy of this script and
# of with-heartbeat.sh beside a list of its own.
set -uo pipefail

if [ $# -ne 2 ]; then
  echo "usage: scripts/fetch-pinned.sh URL FILE" >&2
  exit 2
fi
url=$1
file=$2
checksums=$(dirname "$0")/pinned-checksums.txt

sha256_of() { # sha256_of <file> — sha256sum where there is one, shasum on macOS
  if command -v sha256sum > /dev/null; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

# The URL is compared whole, as text: awk reads it from the environment,
# where nothing in it is taken for an escape or a pattern.
want=$(PINNED_URL=$url awk '$2 == ENVIRON["PINNED_URL"] { print $1 }' "$checksums") || exit 1
case "$want" in
  '')
    echo "fetch-pinned: no checksum for $url in scripts/pinned-checksums.txt: not fetched" >&2
    exit 1 ;;
  *$'\n'*)
    echo "fetch-pinned: scripts/pinned-checksums.txt names $url more than once: not fetched" >&2
    exit 1 ;;
esac

fetching=$file.fetching
rm -f -- "$fetching"
# A host that is busy is asked again after 1, 2, 4 … 64 seconds, and curl
# says nothing between two tries: the heartbeat says the fetch still runs.
if ! bash "$(dirname "$0")/with-heartbeat.sh" "fetch-pinned: fetching ${url##*/}" \
     curl -sSfL --connect-timeout 20 --max-time 120 \
       --retry "${PINNED_FETCH_RETRIES:-7}" --retry-all-errors --retry-max-time 150 \
       -o "$fetching" "$url"; then
  echo "fetch-pinned: could not be fetched: $url" >&2
  rm -f -- "$fetching"
  exit 1
fi
have=$(sha256_of "$fetching")
if [ "$have" != "$want" ]; then
  echo "fetch-pinned: what $url serves is not the file this repository pinned: not kept" >&2
  echo "    sha256 $have" >&2
  echo "    pinned $want" >&2
  rm -f -- "$fetching"
  exit 1
fi
mv -f -- "$fetching" "$file" || exit 1
echo "==> fetch-pinned: $(basename "$file") is the file pinned for $url"
