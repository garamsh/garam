#!/bin/sh
# affected prints the modules a change can affect, each with the reason
# it was chosen (ci.md §One entry point per task, #1661): the modules
# whose files the change touches, every module depending on one of
# those, and every module when the change touches a file the root
# owns. The modules and the edges no workspace file declares are
# tooling/ci/modules; the rest are read from go.work's go.mod files and
# from pnpm `workspace:` dependencies.
#
# Usage: tooling/ci/affected.sh <base>, from the repository root. The
# change is everything between the merge base of <base> and HEAD and the
# working tree, so a local run counts what is not committed yet.
#
# AFFECTED_EVERY, when set, selects every module with it as the reason:
# a push to dev, a run by hand and a promotion into the branch releases
# are cut from check everything.
#
# AFFECTED_FULL, when set, keeps the selection to what the change reaches
# and has its slow checks run with it: the `full-ci` label. A changed
# file that `sensitive` names does the same: it reaches a login, a
# permission, a secret, the removal or move of data, something hard to
# take back once shipped, an isolation boundary or the pipeline itself,
# and such a change passes every check it reaches, the slow ones
# included, before it merges (ci.md §What runs before and after a merge).
# AFFECTED_OUTPUT, when set, names a file the selection is appended to
# as a `ci=` line, a JSON list of the jobs that run the selected modules'
# gates, each the modules of one job apart by a space, and a `package=`
# line, true or false, in the form GitHub Actions reads from
# $GITHUB_OUTPUT.
#
# A module AFFECTED_OWN_JOB names has a job of its own, and the others
# share one: setting a runner up takes longer than most of their gates,
# and each job waits for a runner of its own.
#
# `full` is true for any of the three, and ci.yml and bot-ci.yml then run
# the slow jobs of what the change reaches.
#
# `package` says whether the package jobs have to run (ADR-0392). They
# run unless every changed file is one known to reach no package:
# documents, tests, test data and the phone app, which no package holds.
# A file not known to be one of those counts as an input. AFFECTED_EVERY packages whatever changed.

set -eu

# What the repository root owns: a change to any of them can reach every
# module. A path ending in / is a folder.
ROOT_FILES='go.work go.work.sum package.json pnpm-lock.yaml pnpm-workspace.yaml Makefile .gitignore .github/ tooling/ packaging/'

base=${1:-}
test -n "$base" || { echo 'affected: no base — usage: tooling/ci/affected.sh <base>' >&2; exit 2; }
table=tooling/ci/modules
test -f "$table" || { echo "affected: $table not found — run from the repository root" >&2; exit 2; }

# Workspace modules this selection does not cover, each with why. bot/
# is a tree of its own with its own workflows (.github/workflows/bot-*),
# so a change under it selects no module here: the two are kept apart on
# purpose (ADR-0218). The one edge across is bot/api, the module garam
# reaches a bot through: a change under bot/api selects every module
# here whose go.mod requires it, so a breaking change to it is tested
# where it breaks (BOT_API below).
WORKSPACE_EXCLUDE='bot bot/api bot/operator'
BOT_API=github.com/garamsh/garam/bot/api

own_job=${AFFECTED_OWN_JOB:-garam-desktop garam-mobile garam-mobile/remote}

fail() { echo "affected: $*" >&2; exit 1; }

# The table, comments dropped: one "module dep dep" line each.
rows="$(sed -e 's/#.*//' -e 's/[[:space:]]*$//' "$table" | grep -v '^$' || true)"
test -n "$rows" || fail "$table lists no module"
modules="$(printf '%s\n' "$rows" | awk '{print $1}')"
count="$(printf '%s\n' "$modules" | wc -l | tr -d ' ')"

listed() { printf '%s\n' "$modules" | grep -qxF "$1"; }

for m in $modules; do
	test -f "$m/Makefile" || fail "$table lists $m, and $m/Makefile does not exist"
done
for m in $own_job; do
	listed "$m" || fail "AFFECTED_OWN_JOB names $m, and $table lists no such module"
done
for dep in $(printf '%s\n' "$rows" | awk '{for (i = 2; i <= NF; i++) print $i}'); do
	listed "$dep" || fail "$table names $dep as a dependency, and lists no such module"
done

# Every module a workspace file names is in the table.
workspace="$(sed -n 's|^[[:space:]]*\./\([^[:space:])]*\).*|\1|p' go.work 2>/dev/null || true)
$(sed -n 's|^[[:space:]]*-[[:space:]]*\([^[:space:]#]*\).*|\1|p' pnpm-workspace.yaml 2>/dev/null || true)"
for w in $workspace; do
	case " $WORKSPACE_EXCLUDE " in *" $w "*) continue ;; esac
	listed "$w" || fail "$w is a workspace module and $table does not list it"
done

# The edges: the table's, then go.mod requires between Go modules, then
# pnpm workspace: dependencies between packages. One "module dep" line
# each.
edges="$(printf '%s\n' "$rows" | awk '{for (i = 2; i <= NF; i++) print $1, $i}')"
for m in $modules; do
	if test -f "$m/go.mod"; then
		path="$(sed -n 's/^module[[:space:]]*//p' "$m/go.mod")"
		for n in $modules; do
			test "$n" != "$m" && test -f "$n/go.mod" || continue
			if grep -Eq "^([[:space:]]|require[[:space:]]+)$path[[:space:]]+v" "$n/go.mod"; then
				edges="$edges
$n $m"
			fi
		done
	fi
	if test -f "$m/package.json"; then
		name="$(sed -n 's/^  "name": "\(.*\)",$/\1/p' "$m/package.json")"
		for n in $modules; do
			test "$n" != "$m" && test -f "$n/package.json" || continue
			if grep -Fq "\"$name\": \"workspace:" "$n/package.json"; then
				edges="$edges
$n $m"
			fi
		done
	fi
done

# The module a path falls in: the longest module folder holding it.
module_of() {
	best=''
	for m in $modules; do
		case $1 in "$m"/*) test "${#m}" -gt "${#best}" && best=$m ;; esac
	done
	printf '%s' "$best"
}

root_file() {
	for r in $ROOT_FILES; do
		case $r in
		*/) case $1 in "$r"*) return 0 ;; esac ;;
		*) test "$1" = "$r" && return 0 ;;
		esac
	done
	return 1
}

# What no package is built from or checked by. A `*` of `case` matches
# across folders.
reaches_no_package() {
	case $1 in
	docs/* | *.md | skills/*) return 0 ;;
	*_test.go | *.test.ts | *.test.tsx) return 0 ;;
	testdata/* | */testdata/*) return 0 ;;
	garam-mobile/*) return 0 ;;
	esac
	return 1
}

# The paths whose change runs the slow checks, matched on the lowercased
# path, `*` crossing folders. A doubtful path is in. Documents, tests
# and test data are out: they change nothing that ships, and the ones
# changed run as the fast checks of their part.
sensitive() {
	lower=$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')
	case $lower in
	*.md | docs/* | */docs/*) return 1 ;;
	*_test.go | *-test.sh | *.test.* | testdata/* | */testdata/*) return 1 ;;
	# Screen code guards nothing, save where it draws what came from
	# elsewhere. Keyboard keys are not secrets.
	garam-desktop/frontend/src/components/markdown.tsx) return 0 ;;
	garam-desktop/frontend/src/cowork/cowork.tsx | garam-desktop/frontend/src/cowork/usetaskscreenenv.ts) return 0 ;;
	lib/design/src/cowork/blocks/* | lib/design/src/cowork/editor/* | lib/design/src/cowork/files/renderers/*) return 0 ;;
	lib/design/src/cowork/comments/said.tsx) return 0 ;;
	garam-desktop/frontend/src/*.tsx | garam-desktop/frontend/src/*.css | garam-desktop/frontend/src/*messages.*) return 1 ;;
	lib/design/src/*.tsx | lib/design/src/*.css | lib/design/src/*messages.*) return 1 ;;
	# The pipeline, the releases and what runs them.
	.github/* | tooling/* | makefile | */makefile | *.mk | go.work) return 0 ;;
	# Shipped shapes: the APIs, the specifications and stored formats.
	api/* | bot/api/* | specs/* | *.proto | *.sql | *schema* | */crd/*) return 0 ;;
	# Installing and updating the apps.
	packaging/* | */packaging/* | garam-launch/* | lib/versions/* | *updat*) return 0 ;;
	# Data removed or moved.
	*migrat* | */store/* | store/* | *[_.-]store[_.-]* | *filestore* | *storage* | *trash* | *delete* | *remove* | *purge*) return 0 ;;
	# Logins, permissions, secrets and sealing.
	*auth* | *login* | *logout* | *signin* | *signature* | *session* | *account* | *identity*) return 0 ;;
	*token* | *secret* | *credential* | *[/_.-]key[/_.-]* | *[/_.-]keys[/_.-]* | key[/_.-]* | keys[/_.-]* | *keyring* | *keystore* | *keypin* | *keyless* | *keyfile* | *keycalls* | \
	*draftkey* | *appkey* | *orgkey* | *runtimekey* | *apikey* | *privatekey* | *signingkey* | *servicekey* | *operatorkey* | \
	 *crypt* | *seal* | *cert* | *redact*) return 0 ;;
	*permission* | *access* | *approv* | *grant* | *policy* | *rbac*) return 0 ;;
	# What the phone app signs and seals, and the hash of the library that
	# does it.
	garam-mobile/remote/lib/* | garam-mobile/remote/device/* | garam-mobile/remote/pubspec.yaml | garam-mobile/pubspec.lock) return 0 ;;
	# What the owner's devices say to each other, and the keys they say it by.
	lib/remote/* | lib/remote-ts/src/* | */internal/remote/* | */internal/app/remote*) return 0 ;;
	# Isolation.
	*sandbox* | *isolat* | *egress* | *sluice* | *apparmor* | *capab* | *dockerfile*) return 0 ;;
	*workspace* | *hostnet* | *harnessproxy* | *adapter* | bot/operator/*) return 0 ;;
	esac
	return 1
}

# selected holds "module<TAB>reason" lines, in the order chosen.
selected=''
package=''
tab="$(printf '\t')"
is_selected() { printf '%s\n' "$selected" | cut -f1 | grep -qxF "$1"; }
select_module() { is_selected "$1" || selected="$selected$1$tab$2
"; }

every=${AFFECTED_EVERY:-}
full=${every:-${AFFECTED_FULL:-}}
if test -z "$every"; then
	mergebase="$(git merge-base "$base" HEAD)" || fail "git found no merge base of $base and HEAD"
	files="$(git diff --name-only --no-renames "$mergebase" --)"
	nfiles="$(printf '%s' "$files" | grep -c '' || true)"
	echo "affected: $nfiles files changed since $base (merge base $(printf '%.12s' "$mergebase")), read by git diff against the working tree"
	outside=''
	for f in $files; do
		if test -z "$full" && sensitive "$f"; then full="sensitive path ($f)"; fi
		if test -z "$package" && ! reaches_no_package "$f"; then package="changed ($f)"; fi
		if root_file "$f"; then
			for m in $modules; do select_module "$m" "root file $f"; done
			continue
		fi
		case $f in
		bot/api/*)
			for n in $modules; do
				test -f "$n/go.mod" || continue
				grep -Eq "^([[:space:]]|require[[:space:]]+)$BOT_API[[:space:]]+v" "$n/go.mod" \
					&& select_module "$n" "requires bot/api, changed ($f)"
			done
			;;
		esac
		# The files of other modules the phone app is built from.
		case $f in
		lib/design/src/styles/globals.css | lib/design/src/assets/bot-characters/* | garam-desktop/frontend/src/primary.css)
			listed garam-mobile && select_module garam-mobile "reads $f"
			;;
		esac
		# The public skills are no module; tooling builds and checks
		# them.
		case $f in
		skills/*)
			select_module tooling "the public skills, changed ($f)"
			continue
			;;
		esac
		m="$(module_of "$f")"
		if test -n "$m"; then
			select_module "$m" "changed ($f)"
			continue
		fi
		# Outside every module, only documents and bot/, which has its
		# own workflows, are known to need none here. Any other file
		# selects them all.
		case $f in
		docs/* | *.md | bot/*) outside="$outside $f" ;;
		*) for n in $modules; do select_module "$n" "unknown file $f"; done ;;
		esac
	done
	test -z "$outside" || echo "affected: in no module, so selecting none:$outside"

	# Every module depending on a selected one, until none is added.
	while :; do
		added=''
		for m in $(printf '%s' "$selected" | cut -f1); do
			for n in $(printf '%s\n' "$edges" | awk -v m="$m" '$2 == m {print $1}'); do
				is_selected "$n" && continue
				select_module "$n" "depends on $m"
				added=1
			done
		done
		test -n "$added" || break
	done
fi

if test -n "$every"; then
	for m in $modules; do select_module "$m" "$every"; done
	echo "affected: every module — $every"
	package=$every
fi
test -z "$full" || echo "affected: the slow checks run — $full"

n="$(printf '%s' "$selected" | grep -c '' || true)"
echo "affected: $n of $count modules"
ci='' shared=''
for m in $modules; do
	is_selected "$m" || continue
	reason="$(printf '%s' "$selected" | awk -F "$tab" -v m="$m" '$1 == m {print $2}')"
	echo "  $m: $reason"
	grep -q '^ci:' "$m/Makefile" || continue
	case " $own_job " in
	*" $m "*) ci="$ci,\"$m\"" ;;
	*) shared="$shared $m" ;;
	esac
done
test -z "$shared" || ci="$ci,\"${shared# }\""

whole=false
test -z "$full" || whole=true
packaged=false
if test -n "$package"; then
	packaged=true
	echo "affected: package — $package"
else
	echo 'affected: no package — only documents, tests or test data changed'
fi

if test -n "${AFFECTED_OUTPUT:-}"; then
	printf 'ci=[%s]\npackage=%s\nfull=%s\n' "${ci#,}" "$packaged" "$whole" >> "$AFFECTED_OUTPUT"
	echo "affected: ci=[${ci#,}] written to $AFFECTED_OUTPUT"
fi
