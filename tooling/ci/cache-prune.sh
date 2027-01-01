#!/bin/sh
# Leaves one go-root, one go-bot and one gradle-mobile cache on dev: the
# newest of each, which is the one a restore by prefix takes
# (tooling/ci/cache-key.sh). A cache is saved under each new day and
# digest and the old one stays, so without this they take the
# repository's quota and GitHub drops what runs still read.
#
# It deletes only keys cache-key.sh names, and only those `dev` saved: a
# key of another shape stays.
#
# Usage: GITHUB_REPOSITORY=<owner>/<name> tooling/ci/cache-prune.sh,
# with `gh` signed in by a token that may write actions.
set -eu

repo=${GITHUB_REPOSITORY:?cache-prune: GITHUB_REPOSITORY is not set}
list=$(mktemp)
trap 'rm -f "$list"' EXIT INT TERM

# Newest first, so the first of a family is the one kept.
gh api --paginate "repos/$repo/actions/caches?ref=refs/heads/dev&sort=created_at&direction=desc&per_page=100" \
	--jq '.actions_caches[] | "\(.id) \(.size_in_bytes) \(.key)"' >"$list"

kept=' ' deleted=0 bytes=0 read=0
while read -r id size key; do
	read=$((read + 1))
	# The shapes cache-key.sh writes; anything else is another's key.
	family=$(printf '%s\n' "$key" | sed -nE \
		-e 's/^(go-root|go-bot)-[0-9a-f]{16}-[0-9]{8}(-fresh)?$/\1/p' \
		-e 's/^(gradle-mobile)-[0-9a-f]{16}$/\1/p')
	test -n "$family" || continue
	case $kept in
	*" $family "*) ;;
	*)
		kept="$kept$family "
		echo "cache-prune: keeping $key"
		continue
		;;
	esac
	echo "cache-prune: deleting $key ($((size / 1048576)) MB)"
	gh api -X DELETE "repos/$repo/actions/caches/$id" </dev/null
	deleted=$((deleted + 1))
	bytes=$((bytes + size))
done <"$list"

echo "cache-prune: read $read caches of dev, deleted $deleted ($((bytes / 1048576)) MB)"
