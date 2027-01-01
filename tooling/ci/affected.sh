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
# AFFECTED_EVERY, when set, runs every job with it as the reason: a run
# of dev as it stands, a run by hand and a promotion into the branch
# releases are cut from check everything.
#
# AFFECTED_QUEUE, when set, is the merge queue's run: every check the
# change reaches, the slow ones included, and every job where a file
# changed that `reaches_everything` names.
#
# AFFECTED_FULL, when set, runs the slow checks a pull request reaches:
# the `full-ci` label. Without it they wait for the queue (ci.md §What
# runs before and after a merge).
#
# AFFECTED_PASSED, when set, runs nothing with it as the reason: a commit
# whose checks have been run.
#
# `full` is true where the slow checks run, and `whole` where every job
# does. `package`, `mobile`, `desktop`, `bot`, `operator` and `connector`
# say what the change reaches: the packages, the phone app, the desktop
# app, which is built and started on Windows, and on macOS where `full`
# is true, garam-bot, its operator, and the connector's end-to-end run.
#
# AFFECTED_JOBS names the modules with a job of their own, a job's apart
# by a comma and its modules by a space; the others share one, setting a
# runner up taking longer than most of their gates.
#
# AFFECTED_OUTPUT, when set, names a file the answer is appended to in
# the form GitHub Actions reads from $GITHUB_OUTPUT: `ci=`, a JSON list
# of jobs, each the modules of one job apart by a space, and the others
# above, each true or false.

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

# What garam-bot's own checks read (.github/workflows/bot-ci.yml).
reaches_bot() {
	case $1 in
	bot/* | .github/workflows/bot-ci.yml | .github/workflows/operator-checks.yml | .github/workflows/operator-connector-e2e.yml) return 0 ;;
	.github/actions/restore-cache/* | tooling/ci/cache-key.sh) return 0 ;;
	esac
	return 1
}

# What the operator is compiled from and its kind suite runs: its tree,
# bot/api, and the packages of bot/ it imports, `internal` among them. A
# document reaches it nowhere, and a test only in the first two.
reaches_operator() {
	reaches_bot "$1" || return 1
	case $1 in
	.github/workflows/operator-connector-e2e.yml | *.md | bot/docs/*) return 1 ;;
	bot/operator/* | bot/api/*) return 0 ;;
	*_test.go) return 1 ;;
	esac
	return 0
}

# What the connector's run is made of: what the operator is, and the
# runtime's, the workspace's and the adapter's images, each of which
# copies all of bot/ and compiles its commands.
reaches_connector() {
	case $1 in
	.github/workflows/operator-connector-e2e.yml) return 0 ;;
	.github/workflows/operator-checks.yml) return 1 ;;
	esac
	reaches_operator "$1"
}

# What can break a check no list here gives it: the pipeline itself, what
# the root's builds run by, the locks of what is depended on, and a path
# nothing above knows. The queue runs every job for it.
reaches_everything() {
	case $1 in
	*.md) return 1 ;;
	tooling/ci/* | tooling/make/*) return 0 ;;
	go.sum | */go.sum | go.work.sum | pnpm-lock.yaml | */pnpm-lock.yaml | */pubspec.lock | */[Cc]argo.lock) return 0 ;;
	tooling/* | packaging/* | docs/* | bot/* | skills/*) return 1 ;;
	esac
	root_file "$1" && return 0
	in_module "$1" && return 1
	return 0
}

every=${AFFECTED_EVERY:-}
full=${AFFECTED_QUEUE:-${AFFECTED_FULL:-}}
run='' package='' mobile='' desktop='' bot='' operator='' connector=''
if test -n "${AFFECTED_PASSED:-}"; then
	echo "affected: nothing — $AFFECTED_PASSED"
	every='' full=''
elif test -z "$every"; then
	mergebase="$(git merge-base "$base" HEAD)" || fail "git found no merge base of $base and HEAD"
	files="$(git diff --name-only --no-renames "$mergebase" --)"
	nfiles="$(printf '%s' "$files" | grep -c '' || true)"
	echo "affected: $nfiles files changed since $base (merge base $(printf '%.12s' "$mergebase")), read by git diff against the working tree"
	for f in $files; do
		if test -n "${AFFECTED_QUEUE:-}" && reaches_everything "$f"; then every="$AFFECTED_QUEUE, which a change to $f runs whole"; fi
		if test -z "$run" && ! reaches_no_module "$f"; then run="changed ($f)"; fi
		if test -z "$package" && ! reaches_no_package "$f"; then package="changed ($f)"; fi
		if test -z "$mobile" && reaches_mobile "$f"; then mobile="changed ($f)"; fi
		if test -z "$desktop" && reaches_desktop "$f"; then desktop="changed ($f)"; fi
		if test -z "$bot" && reaches_bot "$f"; then bot="changed ($f)"; fi
		if test -z "$operator" && reaches_operator "$f"; then operator="changed ($f)"; fi
		if test -z "$connector" && reaches_connector "$f"; then connector="changed ($f)"; fi
	done
fi
if test -n "$every"; then
	full=$every run=$every package=$every mobile=$every desktop=$every bot=$every operator=$every connector=$every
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
	test -n "${AFFECTED_PASSED:-}" || echo 'affected: no module — only documents or bot/ changed'
fi

# flag <name> <reason>: prints the answer and why, and adds it to
# $answers.
flag() {
	said=false
	if test -n "$2"; then
		said=true
		echo "affected: $1 — $2"
	else
		echo "affected: no $1"
	fi
	answers="$answers$1=$said
"
}
if test -n "$full"; then
	echo "affected: the slow checks run — $full"
else
	echo 'affected: no slow checks'
fi
answers=''
flag package "$package"
flag mobile "$mobile"
flag desktop "$desktop"
flag bot "$bot"
flag operator "$operator"
flag connector "$connector"
slow=false whole=false
test -z "$full" || slow=true
test -z "$every" || whole=true

if test -n "${AFFECTED_OUTPUT:-}"; then
	printf 'ci=[%s]\n%sfull=%s\nwhole=%s\n' "${ci#,}" "$answers" "$slow" "$whole" >>"$AFFECTED_OUTPUT"
	echo "affected: ci=[${ci#,}] written to $AFFECTED_OUTPUT"
fi
