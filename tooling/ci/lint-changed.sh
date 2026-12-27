#!/bin/sh
# lint-changed lints the Go packages a change reaches, for a quick look
# on a contributor's machine. `make lint` and CI lint every package and
# stay the check a change lands on; this reads Go alone, so a shell
# script, a workflow or web code is theirs.
#
# Usage: tooling/ci/lint-changed.sh [module...], from the repository
# root. With no module, every Go module of go.work. The change is
# everything between the merge base of LINT_BASE (origin/dev) and HEAD
# and the working tree, untracked files included.
#
# A package is reached when the change touches a file of it, or of
# anything it or its tests import. A module is linted whole where the
# change touches a go.mod, go.sum, go.work, Makefile, *.mk, lint
# configuration or this script, and where it holds a changed Go file
# that no listed package takes: a deleted package, or a file a build tag
# leaves out.

set -eu

fail() { echo "lint-changed: $*" >&2; exit 1; }

test -f go.work || fail 'go.work not found — run from the repository root'
root=$(pwd -P)
base=${LINT_BASE:-origin/dev}
make=${MAKE:-make}

modules=$*
if test -z "$modules"; then
	modules=$(sed -n 's|^[[:space:]]*\./\([^[:space:]]*\).*|\1|p' go.work)
fi
test -n "$modules" || fail 'go.work lists no module'

mergebase=$(git merge-base "$base" HEAD) || fail "git found no merge base of $base and HEAD"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
{
	git diff --name-only --no-renames "$mergebase" --
	git ls-files --others --exclude-standard
} | sort -u >"$work/files"
echo "lint-changed: $(grep -c '' "$work/files" || true) files changed since $base (merge base $(printf '%.12s' "$mergebase"))"

every=''
while read -r f; do
	case ${f##*/} in
	go.mod | go.sum | go.work | go.work.sum | Makefile | *.mk | .golangci.y*ml | .custom-gcl.yml | lint-changed.sh)
		every=$f
		break
		;;
	esac
done <"$work/files"

# The build tags the module's lint configuration reads files under.
tags_of() {
	test -f "$1/.golangci.yml" || return 0
	sed -n '/^  build-tags:/,/^[^ #]/s/^    - *\([a-z0-9_]*\).*/\1/p' "$1/.golangci.yml" | paste -sd, -
}

# select_packages <module>: the folders, relative to the module, of the
# packages the change reaches, one a line; or the line `every <why>`.
select_packages() {
	dir=$root/$1
	tags=$(tags_of "$1")
	(cd "$dir" && go list -e -tags "$tags" -f '{{.ImportPath}}|{{.Dir}}' ./...) >"$work/own" || fail "go list failed in $1"
	(cd "$dir" && go list -e -tags "$tags" -deps -test -f '{{.ImportPath}}|{{.ForTest}}|{{.Dir}}|{{join .Deps ","}}' ./...) >"$work/all" || fail "go list -deps failed in $1"
	awk -F'|' -v root="$root" -v module="$dir" '
		function strip(p) { sub(/ \[.*/, "", p); return p }
		function parent(d) { sub(/\/[^\/]*$/, "", d); return d }
		# The module a folder falls in, by the nearest go.mod.
		function owner(d) {
			while (d != root && system("test -e \047" d "/go.mod\047") != 0) d = parent(d)
			return d
		}
		FILENAME == ARGV[1] { own[$1] = $2; next }
		FILENAME == ARGV[2] {
			path = strip($1)
			if ($3 != "" && $2 == "" && path !~ /(\.test|_test)$/) at[$3] = path
			# The package a test binary or a test variant belongs to.
			key = $2
			if (key == "") { key = path; sub(/(\.test|_test)$/, "", key) }
			n = split($4, deps, ",")
			for (i = 1; i <= n; i++) uses[key, strip(deps[i])] = 1
			uses[key, path] = 1
			next
		}
		{
			file = root "/" $0
			d = parent(file)
			go = (file ~ /\.go$/)
			# A Go file belongs to the package of its own folder; any
			# other file, to the nearest package above it, which may
			# embed it or read it from testdata.
			if (go && !(d in at)) {
				# One of this module that no package takes, or one
				# whose package is gone and may still be imported.
				if (owner(d) == module || system("ls \047" d "\047/*.go >/dev/null 2>&1") != 0) stray = $0
				next
			}
			while (d != root && !(d in at)) d = parent(d)
			if (d in at) changed[at[d]] = 1
		}
		END {
			if (stray != "") { print "every no listed package takes " stray; exit }
			for (p in own)
				for (c in changed)
					if (p == c || (p, c) in uses) {
						r = own[p]
						print (r == module ? "." : "./" substr(r, length(module) + 2))
						break
					}
		}
	' "$work/own" "$work/all" "$work/files" | sort
}

# lint_module <module> <folder...>: the module's own lint over those
# folders, or over all of it with none.
lint_module() {
	m=$1
	shift
	case $m in
	bot | bot/api)
		name=.
		test "$m" = bot || name=api
		"$make" --no-print-directory -C bot lint-packages MODULE="$name" PACKAGES="$*"
		;;
	bot/operator) "$make" --no-print-directory -C bot/operator lint-packages PACKAGES="$*" ;;
	*) "$make" --no-print-directory -C "$m" lint GO_SELECT="echo $*" ;;
	esac
}

# The whole lint of a module; bot's covers bot/api.
lint_every() {
	case $1 in
	bot | bot/api)
		test -n "${bot_done:-}" || "$make" --no-print-directory -C bot lint
		bot_done=1
		;;
	*) "$make" --no-print-directory -C "$1" lint ;;
	esac
}

failed=''
for m in $modules; do
	test -f "$m/go.mod" || fail "$m is no Go module"
	if test -n "$every"; then
		echo "lint-changed: $m: every package — $every changed"
		(lint_every "$m") || failed="$failed $m"
		case $m in bot | bot/api) bot_done=1 ;; esac
		continue
	fi
	select_packages "$m" >"$work/packages"
	if grep -q '^every ' "$work/packages"; then
		echo "lint-changed: $m: every package — $(sed -n 's/^every //p' "$work/packages")"
		(lint_every "$m") || failed="$failed $m"
		case $m in bot | bot/api) bot_done=1 ;; esac
		continue
	fi
	packages=$(paste -sd' ' "$work/packages")
	if test -z "$packages"; then
		echo "lint-changed: $m: no package reached"
		continue
	fi
	echo "lint-changed: $m: $(grep -c '' "$work/packages") packages reached — $packages"
	# shellcheck disable=SC2086 # one argument per folder
	lint_module "$m" $packages || failed="$failed $m"
done
test -z "$failed" || fail "failed in$failed"
