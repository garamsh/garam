#!/bin/sh
# affected prints what CI runs for a change (ci.md §One entry point per
# task): the fast gate of every module, in the jobs below, and the slow
# jobs the changed paths reach. The modules are tooling/ci/modules'.
#
# Usage: tooling/ci/affected.sh <base>, from the repository root. The
# change is everything between the merge base of <base> and HEAD and the
# working tree, so a local run counts what is not committed yet.
#
# Every module's fast gate runs whatever changed, so no list of which
# module depends on which is kept. A change to documents or to bot/
# alone reaches no module and runs none.
#
# AFFECTED_EVERY, when set, runs every job with it as the reason: a push
# to dev, a run by hand and a promotion into the branch releases are cut
# from check everything.
#
# `full` is true where the slow checks run: for AFFECTED_EVERY, for
# AFFECTED_FULL (the `full-ci` label), and for a changed file that
# `sensitive` names. Such a file reaches a login, a permission, a secret,
# the removal or move of data, something hard to take back once shipped,
# an isolation boundary or the pipeline itself, and the change passes
# the slow checks it reaches before it merges (ci.md §What runs before
# and after a merge). `package` and `mobile` say which of them it
# reaches. `desktop` says whether it reaches the desktop app, which is
# then built and started on Windows, and on macOS where `full` is true.
#
# AFFECTED_JOBS names the modules with a job of their own, a job's apart
# by a comma and its modules by a space; the others share one, setting a
# runner up taking longer than most of their gates.
#
# AFFECTED_OUTPUT, when set, names a file the answer is appended to in
# the form GitHub Actions reads from $GITHUB_OUTPUT: `ci=`, a JSON list
# of jobs, each the modules of one job apart by a space, and `package=`,
# `mobile=`, `desktop=` and `full=`, each true or false.

set -eu

# What the repository root owns: a change to any of them can reach every
# slow job. A path ending in / is a folder.
ROOT_FILES='go.work go.work.sum package.json pnpm-lock.yaml pnpm-workspace.yaml Makefile .gitignore .github/ tooling/ packaging/'

base=${1:-}
test -n "$base" || { echo 'affected: no base — usage: tooling/ci/affected.sh <base>' >&2; exit 2; }
table=tooling/ci/modules
test -f "$table" || { echo "affected: $table not found — run from the repository root" >&2; exit 2; }

# Workspace modules the table does not list. bot/ is a tree of its own
# with its own workflows (.github/workflows/bot-*, ADR-0218).
WORKSPACE_EXCLUDE='bot bot/api bot/operator'

own_jobs=${AFFECTED_JOBS-garam-desktop,lib/design garam-desktop/frontend}

fail() { echo "affected: $*" >&2; exit 1; }

# The table, comments dropped: one module per line.
modules="$(sed -e 's/#.*//' -e 's/[[:space:]]*$//' "$table" | grep -v '^$' || true)"
test -n "$modules" || fail "$table lists no module"

listed() { printf '%s\n' "$modules" | grep -qxF "$1"; }

for m in $modules; do
	test -f "$m/Makefile" || fail "$table lists $m, and $m/Makefile does not exist"
done
# Every module a workspace file names is in the table.
workspace="$(sed -n 's|^[[:space:]]*\./\([^[:space:])]*\).*|\1|p' go.work 2>/dev/null || true)
$(sed -n 's|^[[:space:]]*-[[:space:]]*\([^[:space:]#]*\).*|\1|p' pnpm-workspace.yaml 2>/dev/null || true)"
for w in $workspace; do
	case " $WORKSPACE_EXCLUDE " in *" $w "*) continue ;; esac
	listed "$w" || fail "$w is a workspace module and $table does not list it"
done

for m in $(printf '%s' "$own_jobs" | tr ',' ' '); do
	listed "$m" || fail "AFFECTED_JOBS names $m, and $table lists no such module"
done

root_file() {
	for r in $ROOT_FILES; do
		case $r in
		*/) case $1 in "$r"*) return 0 ;; esac ;;
		*) test "$1" = "$r" && return 0 ;;
		esac
	done
	return 1
}

in_module() {
	for m in $modules; do
		case $1 in "$m"/*) return 0 ;; esac
	done
	return 1
}

# A document outside every module, or a file of bot/ that garam does not
# take: no module's gate reads it.
reaches_no_module() {
	root_file "$1" && return 1
	in_module "$1" && return 1
	case $1 in
	bot/api/*) return 1 ;;
	docs/* | bot/* | *.md) case $1 in skills/*) return 1 ;; esac ;;
	*) return 1 ;;
	esac
}

# What the phone app is built from. A file nothing here classifies counts,
# as does a root file.
reaches_mobile() {
	root_file "$1" && return 0
	case $1 in
	garam-mobile/* | lib/remote/* | lib/errorx/* | specs/remote-devices/*) return 0 ;;
	lib/design/src/styles/globals.css | lib/design/src/assets/bot-characters/* | garam-desktop/frontend/src/primary.css) return 0 ;;
	docs/* | bot/* | skills/* | *.md) return 1 ;;
	esac
	in_module "$1" && return 1
	return 0
}

# What the desktop app is built from on any system: its module, lib/'s
# and the daemon's shapes, and, as for the phone app, what nothing here
# classifies.
reaches_desktop() {
	root_file "$1" && return 0
	case $1 in
	docs/* | skills/* | *.md) return 1 ;;
	garam-desktop/* | lib/* | bot/api/*) return 0 ;;
	bot/*) return 1 ;;
	esac
	in_module "$1" && return 1
	return 0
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
	# Where the phone's device keys are kept, and the check of it.
	*/phonekeys.* | */phone_keys.dart | garam-mobile/device/*) return 0 ;;
	# What the owner's devices say to each other, and the keys they say it by.
	lib/remote/* | */internal/remote/* | */internal/app/remote*) return 0 ;;
	# Isolation.
	*sandbox* | *isolat* | *egress* | *sluice* | *apparmor* | *capab* | *dockerfile*) return 0 ;;
	*workspace* | *hostnet* | *harnessproxy* | *adapter* | bot/operator/*) return 0 ;;
	esac
	return 1
}

full=${AFFECTED_EVERY:-${AFFECTED_FULL:-}}
run='' package='' mobile='' desktop=''
if test -n "${AFFECTED_EVERY:-}"; then
	run=$AFFECTED_EVERY package=$AFFECTED_EVERY mobile=$AFFECTED_EVERY desktop=$AFFECTED_EVERY
else
	mergebase="$(git merge-base "$base" HEAD)" || fail "git found no merge base of $base and HEAD"
	files="$(git diff --name-only --no-renames "$mergebase" --)"
	nfiles="$(printf '%s' "$files" | grep -c '' || true)"
	echo "affected: $nfiles files changed since $base (merge base $(printf '%.12s' "$mergebase")), read by git diff against the working tree"
	for f in $files; do
		if test -z "$full" && sensitive "$f"; then full="sensitive path ($f)"; fi
		if test -z "$run" && ! reaches_no_module "$f"; then run="changed ($f)"; fi
		if test -z "$package" && ! reaches_no_package "$f"; then package="changed ($f)"; fi
		if test -z "$mobile" && reaches_mobile "$f"; then mobile="changed ($f)"; fi
		if test -z "$desktop" && reaches_desktop "$f"; then desktop="changed ($f)"; fi
	done
fi

ci='' shared=''
if test -n "$run"; then
	echo "affected: every module's fast gate — $run"
	gated=''
	for m in $modules; do
		grep -q '^ci:' "$m/Makefile" || continue
		gated="$gated $m"
	done
	alone=" $(printf '%s' "$own_jobs" | tr ',' ' ') "
	for m in $gated; do
		case $alone in *" $m "*) ;; *) shared="$shared $m" ;; esac
	done
	IFS=,
	for job in $own_jobs; do ci="$ci,\"$job\""; done
	unset IFS
	test -z "$shared" || ci="$ci,\"${shared# }\""
	for job in $(printf '%s' "${ci#,}" | tr ' ' '+' | tr ',' ' '); do
		echo "  job: $(printf '%s' "$job" | tr -d '"' | tr '+' ' ')"
	done
else
	echo 'affected: no module — only documents or bot/ changed'
fi

# flag <name> <reason>: prints the answer and why, and sets $said.
flag() {
	said=false
	if test -n "$2"; then
		said=true
		echo "affected: $1 — $2"
	else
		echo "affected: no $1"
	fi
}
whole=false
if test -n "$full"; then
	whole=true
	echo "affected: the slow checks run — $full"
else
	echo 'affected: no slow checks'
fi
flag package "$package"
packaged=$said
flag mobile "$mobile"
phone=$said
flag desktop "$desktop"
desk=$said

if test -n "${AFFECTED_OUTPUT:-}"; then
	printf 'ci=[%s]\npackage=%s\nmobile=%s\ndesktop=%s\nfull=%s\n' "${ci#,}" "$packaged" "$phone" "$desk" "$whole" >> "$AFFECTED_OUTPUT"
	echo "affected: ci=[${ci#,}] written to $AFFECTED_OUTPUT"
fi
