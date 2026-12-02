#!/usr/bin/env bash
# Prints the next release version (x.y.z, no "v") from the commits since the
# latest x.y.z tag, using Conventional Commits:
#   type!: ... or "BREAKING CHANGE" in a body  -> x+1.0.0
#   feat: ...                                  -> x.y+1.0
#   anything else (fix, docs, ci, ...)         -> x.y.z+1
# With no x.y.z tag yet it prints INITIAL_VERSION (default 0.2.0).
# Prints nothing when there are no new commits since the latest tag.
#
# Usage: scripts/next-version.sh [git-ref]   (default HEAD)
set -euo pipefail

ref="${1:-HEAD}"
initial="${INITIAL_VERSION:-0.2.0}"

last="$(git tag --list --merged "$ref" | grep -E '^[0-9]+\.[0-9]+\.[0-9]+$' | sort -t. -k1,1n -k2,2n -k3,3n | tail -n1 || true)"
if [ -z "$last" ]; then
  echo "$initial"
  exit 0
fi

if [ -z "$(git rev-list "$last..$ref")" ]; then
  exit 0 # nothing new to release
fi

messages="$(git log "$last..$ref" --format='%s%n%b')"
IFS=. read -r major minor patch <<<"$last"

if grep -qE '^[a-z]+(\([^)]*\))?!:|^BREAKING[ -]CHANGE' <<<"$messages"; then
  echo "$((major + 1)).0.0"
elif grep -qE '^feat(\([^)]*\))?:' <<<"$messages"; then
  echo "$major.$((minor + 1)).0"
else
  echo "$major.$minor.$((patch + 1))"
fi
