#!/bin/sh
# Checks what tooling/ci/affected.sh tells CI to run. Each case commits a
# change to a scratch repository laid out as this one is — Go modules in
# go.work, a pnpm package, folders no module owns — and runs this tree's
# copy of the script against the commit before it, so the tree is clean
# whatever state this one is in.
set -eu

root=$(pwd)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT INT TERM

repo=$scratch/repo
export AFFECTED_JOBS=app,web
mkdir -p "$repo/tooling/ci" "$repo/lib" "$repo/app" "$repo/web" "$repo/docs" "$repo/bot/api"
cp tooling/ci/affected.sh "$repo/tooling/ci/"
cat >"$repo/tooling/ci/modules" <<'TABLE'
# A comment, and a blank line after it.

lib
app
web
tooling
TABLE
printf 'go 1.27\n\nuse (\n\t./app\n\t./lib\n\t./bot\n)\n' >"$repo/go.work"
printf 'packages:\n  - web\n' >"$repo/pnpm-workspace.yaml"
printf 'module example.com/lib\n\ngo 1.27\n' >"$repo/lib/go.mod"
printf 'module example.com/app\n\ngo 1.27\n\nrequire example.com/lib v0.0.0\nrequire github.com/garamsh/garam/bot/api v0.0.0\n' >"$repo/app/go.mod"
printf 'module example.com/bot\n\ngo 1.27\n' >"$repo/bot/go.mod"
printf '{\n  "name": "web",\n  "private": true\n}\n' >"$repo/web/package.json"
printf 'ci:\n' >"$repo/lib/Makefile"
printf 'ci:\n' >"$repo/app/Makefile"
printf 'ci:\n' >"$repo/web/Makefile"
printf 'ci:\n' >"$repo/tooling/Makefile"
printf 'package lib\n' >"$repo/lib/lib.go"
printf 'package main\n' >"$repo/app/main.go"
printf 'export {};\n' >"$repo/web/index.ts"
printf 'package bot\n' >"$repo/bot/bot.go"
printf 'package api\n' >"$repo/bot/api/api.go"
printf '# Docs\n' >"$repo/docs/README.md"
printf 'all:\n' >"$repo/Makefile"

git() { command git -C "$repo" -c user.name=test -c user.email=test@invalid "$@"; }
git init -q
git add -A
git commit -qm base

cases=0
failed=0
fail() {
	echo "affected-test: $1" >&2
	failed=$((failed + 1))
}

# change <path...>: commits a line appended to each path, and runs the
# script against the commit before it, into $out.
out=$scratch/out
change() {
	for p in "$@"; do echo "// changed" >>"$repo/$p"; done
	git add -A
	git commit -qm change
	(cd "$repo" && AFFECTED_OUTPUT="$scratch/github-output" tooling/ci/affected.sh HEAD~1) >"$out" 2>&1 \
		|| { fail "the script failed on a change to $*: $(cat "$out")"; return 0; }
}

# has <line>: the output holds this line, exactly.
has() {
	grep -qxF -- "$1" "$out" || fail "expected the line '$1', got: $(cat "$out")"
}

# says <name=value>...: the output file holds each.
says() {
	for line in "$@"; do
		grep -qxF -- "$line" "$scratch/github-output" \
			|| fail "wanted $line, got: $(cat "$scratch/github-output") from: $(cat "$out")"
	done
}
# answer <ci> <package> <mobile> <desktop> <bot> <operator> <connector>
# <full> <whole>: the output file holds these and nothing else.
answer() {
	printf 'ci=%s\npackage=%s\nmobile=%s\ndesktop=%s\nbot=%s\noperator=%s\nconnector=%s\nfull=%s\nwhole=%s\n' "$@" \
		| cmp -s - "$scratch/github-output" \
		|| fail "wanted $*, got: $(cat "$scratch/github-output")"
}
# asked <NAME=value>...: the last change again, with these set.
asked() {
	rm -f "$scratch/github-output"
	(cd "$repo" && env "$@" AFFECTED_OUTPUT="$scratch/github-output" tooling/ci/affected.sh HEAD~1) >"$out" 2>&1 \
		|| fail "the script failed with $*: $(cat "$out")"
}
# queued <path...>: a change to these, as the merge queue reads it.
queued() {
	for p in "$@"; do mkdir -p "$repo/$(dirname "$p")"; done
	change "$@"
	asked AFFECTED_QUEUE='the merge queue'
}

every='["app","web","lib tooling"]'

# A change to one module runs every module's gate.
cases=$((cases + 1))
rm -f "$scratch/github-output"
change app/main.go
has "affected: every module's fast gate — changed (app/main.go)"
has '  job: lib tooling'
has 'affected: no slow checks'
has 'affected: package — changed (app/main.go)'
answer "$every" true false false false false false false false

# Documents, and bot/, which has its own workflows (ADR-0218), reach no
# module.
for path in docs/README.md bot/bot.go; do
	cases=$((cases + 1))
	rm -f "$scratch/github-output"
	change "$path"
	has 'affected: no module — only documents or bot/ changed'
	test "$path" = bot/bot.go || answer '[]' false false false false false false false false
done

# bot/api is the one edge across.
cases=$((cases + 1))
rm -f "$scratch/github-output"
change bot/api/api.go
answer "$every" true false true true true true false false

# The promotion into the branch releases are cut from: every job,
# whatever changed.
cases=$((cases + 1))
change docs/README.md
asked AFFECTED_EVERY='a promotion into main'
has "affected: every module's fast gate — a promotion into main"
answer "$every" true true true true true true true true

# A commit whose checks have run: nothing, whatever else is asked.
cases=$((cases + 1))
change app/main.go
asked AFFECTED_PASSED='these checks have run' AFFECTED_EVERY='a push to dev'
has 'affected: nothing — these checks have run'
answer '[]' false false false false false false false false

# The label runs the slow checks of what the change reaches.
cases=$((cases + 1))
asked AFFECTED_FULL='the full-ci label'
has 'affected: the slow checks run — the full-ci label'
answer "$every" true false false false false false true false

# Only documents, tests and test data skip the package jobs
# (ADR-0392).
cases=$((cases + 1))
mkdir -p "$repo/app/testdata" "$repo/web/src"
change docs/README.md app/main_test.go app/testdata/case.json web/src/App.test.tsx web/index.test.ts web/README.md
has 'affected: no package'

# Any other file packages, one no list names included.
mkdir -p "$repo/web/frontend" "$repo/bot/cmd/garam-bot" "$repo/bot/packaging"
for input in web/frontend/Makefile web/frontend/index.html bot/cmd/garam-bot/main.go \
	app/assets_production.go bot/packaging/unit.service lib/go.mod an-unknown-file; do
	cases=$((cases + 1))
	change "$input"
	has "affected: package — changed ($input)"
done

# What the phone app is built from reaches its builds, as does a root
# file or one nothing classifies; another module's file does not.
mkdir -p "$repo/lib/remote" "$repo/lib/design/src/styles" "$repo/garam-mobile"
for path in garam-mobile/main.dart lib/remote/a.go lib/design/src/styles/globals.css go.work an-unknown-file; do
	cases=$((cases + 1))
	change "$path"
	has "affected: mobile — changed ($path)"
done
cases=$((cases + 1))
mkdir -p "$repo/skills/catalog"
change lib/lib.go skills/catalog/entry.yaml
has 'affected: no mobile'

# What the desktop app is built from reaches its builds on the other
# systems, as does a root file or one nothing classifies; another
# module's file and a document do not.
mkdir -p "$repo/garam-desktop/internal"
for path in garam-desktop/internal/a.go lib/design/src/a.ts bot/api/api.go go.work an-unknown-file; do
	cases=$((cases + 1))
	change "$path"
	has "affected: desktop — changed ($path)"
done
cases=$((cases + 1))
change app/main.go bot/bot.go docs/README.md garam-desktop/README.md
has 'affected: no desktop'

# What garam-bot's operator and the connector's run are compiled from: all
# of bot/ but its documents and its other modules' tests.
mkdir -p "$repo/bot/operator/internal" "$repo/bot/api" "$repo/bot/internal/daemon" "$repo/bot/docs"
for path in bot/internal/daemon/a.go bot/cmd/garam-bot/main.go bot/operator/internal/a_test.go bot/api/a_test.go; do
	cases=$((cases + 1))
	rm -f "$scratch/github-output"
	change "$path"
	says bot=true operator=true connector=true full=false
done
for path in bot/internal/daemon/a_test.go bot/docs/a.md bot/operator/README.md; do
	cases=$((cases + 1))
	rm -f "$scratch/github-output"
	change "$path"
	says bot=true operator=false connector=false
done

# The queue runs the slow checks a change reaches, and no other job.
cases=$((cases + 1))
queued lib/remote/a.go
answer "$every" true true true false false false true false
cases=$((cases + 1))
queued docs/README.md
answer '[]' false false false false false false true false

# A file no list here can place, the pipeline, what the root's builds run
# by and a lock: every job in the queue, and on a pull request the fast
# checks.
for path in .github/workflows/x.yml .github/actions/a/action.yml tooling/ci/x.sh tooling/make/go.mk go.work go.work.sum \
	Makefile package.json pnpm-workspace.yaml pnpm-lock.yaml .gitignore lib/go.sum bot/go.sum bot/pnpm-lock.yaml \
	garam-mobile/pubspec.lock an-unknown-file an/unknown/folder/a.go; do
	cases=$((cases + 1))
	mkdir -p "$repo/$(dirname "$path")"
	rm -f "$scratch/github-output"
	before=$(cat "$repo/$path" 2>/dev/null || true)
	echo "# changed" >>"$repo/$path"
	git add -A && git commit -qm change
	asked NONE=
	says full=false whole=false
	asked AFFECTED_QUEUE='the merge queue'
	answer "$every" true true true true true true true true
	printf '%s\n' "$before" >"$repo/$path"
	git add -A && git commit -qm restored
done
cases=$((cases + 1))
queued app/main.go skills/catalog/entry.yaml .github/PULL_REQUEST_TEMPLATE.md
says whole=false

# A file moved out of a packaging folder is still a change to it.
cases=$((cases + 1))
git mv bot/packaging/unit.service docs/unit.service
git commit -qm move
(cd "$repo" && tooling/ci/affected.sh HEAD~1) >"$out" 2>&1 || fail "the script failed on a move: $(cat "$out")"
has 'affected: package — changed (bot/packaging/unit.service)'

# A module given a job of its own that the table does not list is
# refused, so one renamed there does not join the others unseen.
cases=$((cases + 1))
if (cd "$repo" && AFFECTED_JOBS=gone tooling/ci/affected.sh HEAD) >"$out" 2>&1; then
	fail "an unlisted module was given a job of its own: $(cat "$out")"
else
	has 'affected: AFFECTED_JOBS names gone, and tooling/ci/modules lists no such module'
fi

# A workspace module the table leaves out fails rather than going
# unselected; the control above is the same tree with it listed.
cases=$((cases + 1))
sed -i.bak '/^app$/d' "$repo/tooling/ci/modules" && rm "$repo/tooling/ci/modules.bak"
if (cd "$repo" && tooling/ci/affected.sh HEAD) >"$out" 2>&1; then
	fail "a go.work module missing from the table was not refused: $(cat "$out")"
else
	has 'affected: app is a workspace module and tooling/ci/modules does not list it'
fi

# What a change to a login, a permission, a secret, sealing, isolation,
# stored data, a shipped shape or an installer ran before it merged when
# a list of such paths chose it (ADR-0460): the queue leaves none of it
# out (ADR-0495). It is read over this repository's own table, in which
# every path here has a place, so none is run whole for having none.
cp tooling/ci/modules "$repo/tooling/ci/modules"
printf 'go 1.27\n' >"$repo/go.work"
printf 'packages: []\n' >"$repo/pnpm-workspace.yaml"
for m in $(sed 's/#.*//' tooling/ci/modules); do
	mkdir -p "$repo/$m"
	printf 'ci:\n' >"$repo/$m/Makefile"
done
git add -A
git commit -qm "this repository's modules"
unset AFFECTED_JOBS
while read -r path checks; do
	cases=$((cases + 1))
	queued "$path"
	case $path in
	.github/*) says full=true whole=true ;;
	*) says full=true whole=false ;;
	esac
	for check in $checks; do says "$check=true"; done
done <<'KEPT'
api/openapi.yaml package
specs/remote-devices/schema.json package mobile
packaging/nfpm.yaml package mobile desktop
garam-launch/main.go package
lib/versions/a.go package desktop
garam-desktop/internal/update/a.go package desktop
garam-desktop/internal/store/a.go package desktop
garam-desktop/internal/migrate/a.go package desktop
garam-desktop/internal/login/a.go package desktop
garam-desktop/internal/session/a.go package desktop
garam-desktop/internal/tokenbroker/a.go package desktop
garam-desktop/internal/secretservice/a.go package desktop
garam-desktop/internal/seal/a.go package desktop
garam-desktop/internal/permission/a.go package desktop
garam-desktop/internal/approval/a.go package desktop
garam-desktop/internal/egress/a.go package desktop
garam-desktop/internal/remote/a.go package desktop
garam-desktop/internal/app/remote_hub.go package desktop
garam-desktop/frontend/src/components/Markdown.tsx package desktop
garam-desktop/frontend/src/cowork/Cowork.tsx package desktop
lib/design/src/cowork/files/renderers/html.tsx package desktop
lib/session/a.go package desktop
lib/remote/seal.go package mobile desktop
garam-mobile/remote/lib/keys.dart mobile
garam-mobile/lib/phone_keys.dart mobile
garam-mobile/device/a.kt mobile
garam-cli/internal/credential/a.go package
bot/api/agent/a.proto package desktop bot operator connector
bot/operator/config/crd/a.yaml package bot operator connector
bot/operator/internal/a.go package bot operator connector
bot/pkg/hostworkspace/sandbox.go package bot connector
bot/pkg/trash/a.go package bot connector
bot/internal/hostnet/a.go package bot
bot/internal/harnessproxy/a.go package bot
bot/internal/claudeadapter/a.go package bot
bot/internal/loginrenewal/a.go package bot
bot/internal/isolation/a.go package bot
bot/build/runtime.Dockerfile package bot connector
bot/packaging/install.sh package bot
.github/workflows/bot-ci.yml package mobile desktop bot operator connector
.github/workflows/operator-checks.yml package mobile desktop bot operator
.github/workflows/operator-connector-e2e.yml package mobile desktop bot connector
tooling/release-version.sh package mobile desktop
KEPT

[ "$failed" -eq 0 ] || {
	echo "affected-test: $failed failures over $cases cases" >&2
	exit 1
}
echo "affected-test: $cases cases passed, read against $root/tooling/ci/affected.sh"
