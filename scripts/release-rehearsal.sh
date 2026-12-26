#!/usr/bin/env bash
# scripts/release-rehearsal.sh — release a commit for real, to a remote
# made for the purpose.
#
#   scripts/release-rehearsal.sh [COMMIT]    default HEAD
#
# Everything a release does, the push included: scripts/release.sh, with a
# scratch repository on this machine for its remote — main is COMMIT there,
# and the tags and the release branch are the ones this checkout has — and
# then scripts/release-verify.sh from that remote, as it is run after a
# release. Then the remote is looked at: every published module has its
# tag, with a go.mod a user can build from; the release branch is among
# main's ancestors; and main's files are COMMIT's.
#
# Nothing leaves the machine, and this checkout's files, branches and tags
# are as they were. It is what a dry run of the Release workflow cannot
# show — a dry run stops before the push — and it runs on a commit that is
# not on main yet: CI rehearses the release of every pull request
# (scripts/ci-steps.sh release-rehearsal).
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { echo "release-rehearsal: $*" >&2; exit 1; }

commit=$(git rev-parse --verify --quiet "${1:-HEAD}^{commit}") || fail "no such commit: ${1:-HEAD}"
work=$(mktemp -d "${TMPDIR:-/tmp}/boru-rehearsal.XXXXXX")
work=$(cd "$work" && pwd -P)
trap 'rm -rf -- "$work"' EXIT

# The remote borrows this repository's objects: nothing is copied. Where
# this checkout's history is cut — a CI job's is one commit deep — the
# remote is told where: git would otherwise report, of every walk there,
# the commits it cannot read.
remote=$work/remote.git
gitdir=$(cd "$(git rev-parse --git-common-dir)" && pwd -P)
git init --quiet --bare "$remote"
echo "$gitdir/objects" > "$remote/objects/info/alternates"
[ ! -f "$gitdir/shallow" ] || cp "$gitdir/shallow" "$remote/shallow"
git -C "$remote" update-ref refs/heads/main "$commit"
git for-each-ref --format='create %(refname) %(objectname)' refs/tags \
  | git -C "$remote" update-ref --stdin
if last=$(git rev-parse --verify --quiet refs/remotes/origin/release); then
  git -C "$remote" update-ref refs/heads/release "$last"
fi

# The release's commits need an author. A rehearsal's are thrown away with
# the remote, and a CI job's checkout has no author to give: they are the
# rehearsal's own.
export GIT_AUTHOR_NAME='release rehearsal' GIT_AUTHOR_EMAIL='rehearsal@example.invalid'
export GIT_COMMITTER_NAME=$GIT_AUTHOR_NAME GIT_COMMITTER_EMAIL=$GIT_AUTHOR_EMAIL

echo "==> release-rehearsal: releasing ${commit:0:9} to a scratch remote"
RELEASE_REMOTE="$remote" RELEASE_COMMIT="$commit" RELEASE_GATED=1 DRY_RUN=0 bash scripts/release.sh

echo "==> release-rehearsal: installing from the scratch remote, as after a release"
RELEASE_REPO="$remote" RELEASE_MODCACHE='' bash scripts/release-verify.sh

# What the remote holds now.
published=$(git -C "$remote" show "$commit:Makefile" | sed -n 's/^PUBLISHED_MODULES := //p')
count=0
for m in $published; do
  tag=$(git -C "$remote" for-each-ref --format='%(refname:short)' --sort=-version:refname "refs/tags/$m/v*" | sed -n 1p)
  [ -n "$tag" ] || fail "$m has no tag in the remote"
  git -C "$remote" merge-base --is-ancestor "$tag" refs/heads/release \
    || fail "$tag is not on the release branch"
  # Read as text: the release script asks the go command what a go.mod
  # holds, and this is a second opinion.
  gomod=$(git -C "$remote" show "$tag:$m/go.mod")
  if grep -q '=>' <<< "$gomod"; then
    fail "$m/go.mod at $tag has a replace directive"
  fi
  count=$((count + 1))
done
git -C "$remote" merge-base --is-ancestor refs/heads/release refs/heads/main \
  || fail "the release branch is not among main's ancestors"
[ "$(git -C "$remote" rev-parse 'refs/heads/main^{tree}')" = "$(git rev-parse "$commit^{tree}")" ] \
  || fail "main's files are not ${commit:0:9}'s after the release"
echo "==> release-rehearsal: $count modules released from ${commit:0:9} to a scratch remote and installed from it; main kept its files"
