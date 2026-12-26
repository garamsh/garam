#!/bin/sh
# Holds the list of public skills to the list at <ref> (ADR-0431
# decision 6): a skill whose text, source or licence changed carries a
# higher version. Usage: catalog-versions.sh <ref>
set -eu

test $# -eq 1 ||
	{
		echo 'catalog-versions: takes <ref>' >&2; exit 2
	}
git rev-parse --verify --quiet "$1^{commit}" >/dev/null ||
	{
		echo "catalog-versions: $1 is no commit here" >&2; exit 1
	}

before=$(mktemp -d)
trap 'rm -rf "$before"' EXIT INT TERM
# A ref without the folder has an empty list.
if git cat-file -e "$1:skills/catalog" 2>/dev/null; then
	git archive --output "$before/list.tar" "$1" skills/catalog
	tar -x -C "$before" -f "$before/list.tar"
fi
go run ./tooling/skills-catalog check skills/catalog "$before/skills/catalog"
echo "catalog-versions: skills/catalog holds against $1"
