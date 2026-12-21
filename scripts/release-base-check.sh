#!/usr/bin/env bash
# Usage: scripts/release-base-check.sh [VERSION]
# Fails when HEAD drops a published release: every v* tag must be an ancestor of HEAD,
# and every tag must have its .changes/<tag>.md. With VERSION, it must sort after every tag.
set -euo pipefail

version="${1:-}"
repo_root="$(git rev-parse --show-toplevel)"
failed=0

while read -r tag; do
  if ! git merge-base --is-ancestor "$tag" HEAD; then
    echo "release-base-check: tag $tag is not an ancestor of HEAD; merge its release line first" >&2
    failed=1
  fi
  if [[ ! -f "$repo_root/.changes/$tag.md" ]]; then
    echo "release-base-check: tag $tag has no .changes/$tag.md" >&2
    failed=1
  fi
done < <(git tag --list 'v*' --sort=v:refname)

latest="$(git tag --list 'v*' --sort=-v:refname | head -n 1)"
if [[ -n "$version" && -n "$latest" ]]; then
  newest="$(printf '%s\n%s\n' "$latest" "$version" | sort -V | tail -n 1)"
  if [[ "$version" == "$latest" || "$newest" != "$version" ]]; then
    echo "release-base-check: version $version does not sort after the latest tag $latest" >&2
    failed=1
  fi
fi

exit "$failed"
