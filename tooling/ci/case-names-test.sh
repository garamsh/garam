#!/bin/sh
# case-names-test runs tooling/ci/case-names.sh against a scratch
# repository: a tree of distinct names passes and each kind of clash
# fails. Run from the repository root.

set -eu

root=$(pwd)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT INT TERM

failed=0
# expect <pass|fail> <path>...: a repository tracking those paths. They
# go into the index alone, so a disk that folds case holds them too.
expect() {
	want=$1
	shift
	repo=$(mktemp -d "$scratch/XXXXXX")
	git -C "$repo" init -q
	mkdir -p "$repo/tooling/ci"
	cp "$root/tooling/ci/case-names.sh" "$repo/tooling/ci/"
	blob=$(git -C "$repo" hash-object -w --stdin </dev/null)
	for path in "$@"; do
		git -C "$repo" -c core.ignoreCase=false update-index --add --cacheinfo "100644,$blob,$path"
	done
	if (cd "$repo" && tooling/ci/case-names.sh) >"$scratch/out" 2>&1; then got=pass; else got=fail; fi
	[ "$got" = "$want" ] || {
		echo "case-names-test: $*: expected $want, got $got: $(cat "$scratch/out")" >&2
		failed=$((failed + 1))
	}
}

expect pass src/teamCore.ts src/Teams.tsx src/Teams.test.tsx
expect pass .gitignore src/.env.example
expect fail src/teams.ts src/Teams.tsx
expect fail src/teams.go src/Teams.go
expect fail src/cowork/window.ts src/Cowork.tsx
expect fail src/ui/a.ts src/UI/b.ts

[ "$failed" -eq 0 ] || {
	echo "case-names-test: $failed cases failed" >&2
	exit 1
}
echo 'case-names-test: ok'
