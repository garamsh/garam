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

# answer <ci> <package> <mobile> <desktop> <full>: the output file holds
# these.
answer() {
	printf 'ci=%s\npackage=%s\nmobile=%s\ndesktop=%s\nfull=%s\n' "$@" | cmp -s - "$scratch/github-output" \
		|| fail "wanted ci=$1 package=$2 mobile=$3 desktop=$4 full=$5, got: $(cat "$scratch/github-output")"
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
answer "$every" true false false false

# Documents, and bot/, which has its own workflows (ADR-0218), reach no
# module.
for path in docs/README.md bot/bot.go; do
	cases=$((cases + 1))
	rm -f "$scratch/github-output"
	change "$path"
	has 'affected: no module — only documents or bot/ changed'
	test "$path" = bot/bot.go || answer '[]' false false false false
done

# bot/api is the one edge across, and a shipped shape.
cases=$((cases + 1))
rm -f "$scratch/github-output"
change bot/api/api.go
has 'affected: the slow checks run — sensitive path (bot/api/api.go)'
answer "$every" true false true true

# The promotion into the branch releases are cut from: every job,
# whatever changed.
cases=$((cases + 1))
change docs/README.md
rm -f "$scratch/github-output"
(cd "$repo" && AFFECTED_OUTPUT="$scratch/github-output" AFFECTED_EVERY='a promotion into main' \
	tooling/ci/affected.sh HEAD~1) >"$out" 2>&1 || fail "the script failed on AFFECTED_EVERY: $(cat "$out")"
has "affected: every module's fast gate — a promotion into main"
answer "$every" true true true true

# The label runs the slow checks of what the change reaches.
cases=$((cases + 1))
change app/main.go
rm -f "$scratch/github-output"
(cd "$repo" && AFFECTED_OUTPUT="$scratch/github-output" AFFECTED_FULL='the full-ci label' \
	tooling/ci/affected.sh HEAD~1) >"$out" 2>&1 || fail "the script failed on AFFECTED_FULL: $(cat "$out")"
has 'affected: the slow checks run — the full-ci label'
answer "$every" true false false true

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

# The paths whose change runs the slow checks before the merge, one for each
# pattern line of `sensitive` at least.
for path in .github/workflows/x.yml app/build.mk api/openapi.yaml specs/x/schema.json \
	app/packaging/a lib/versions/a.go app/internal/update/a.go app/internal/store/a.go \
	app/internal/migrate/a.go app/internal/Login/a.go web/src/session.ts app/token.go \
	app/internal/seal/a.go app/internal/permission/a.go web/src/Approve.tsx \
	lib/remote/a.go garam-desktop/internal/remote/a.go garam-desktop/internal/app/remote_hub.go \
	app/internal/sandbox/a.go app/internal/egress/a.go app/internal/capability/a.go \
	app/internal/adapter/a.go bot/operator/internal/a.go; do
	cases=$((cases + 1))
	mkdir -p "$repo/$(dirname "$path")"
	rm -f "$scratch/github-output"
	change "$path"
	has "affected: the slow checks run — sensitive path ($path)"
	grep -qxF 'full=true' "$scratch/github-output" \
		|| fail "$path: the output file does not say full=true: $(cat "$scratch/github-output")"
done

# Screen code that guards nothing, and keys of a keyboard.
for path in garam-desktop/frontend/src/auth/SignIn.tsx garam-desktop/frontend/src/store/Store.css \
	garam-desktop/frontend/src/auth/messages.auth.ko.ts lib/design/src/settings/permissions.tsx \
	app/keyboard.go app/internal/stored.go; do
	cases=$((cases + 1))
	mkdir -p "$repo/$(dirname "$path")"
	rm -f "$scratch/github-output"
	change "$path"
	grep -qxF 'full=false' "$scratch/github-output" \
		|| fail "$path: the output file does not say full=false: $(cat "$scratch/github-output")"
done

# Screen code that draws what came from elsewhere, and keys that are
# secrets.
for path in garam-desktop/frontend/src/components/Markdown.tsx garam-desktop/frontend/src/cowork/Cowork.tsx \
	lib/design/src/cowork/files/renderers/html.tsx garam-desktop/frontend/src/runtimeKey.js \
	app/secret_key_ref.go app/keycalls_linux.go; do
	cases=$((cases + 1))
	mkdir -p "$repo/$(dirname "$path")"
	rm -f "$scratch/github-output"
	change "$path"
	grep -qxF 'full=true' "$scratch/github-output" \
		|| fail "$path: the output file does not say full=true: $(cat "$scratch/github-output")"
done

# A document or a test on such a path runs no slow check.
cases=$((cases + 1))
mkdir -p "$repo/app/internal/token/testdata" "$repo/docs/login"
rm -f "$scratch/github-output"
change app/internal/token/README.md app/internal/token/a_test.go \
	app/internal/token/testdata/a.json web/src/session.test.ts docs/login/flow.txt app/main.go
has 'affected: no slow checks'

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

[ "$failed" -eq 0 ] || {
	echo "affected-test: $failed failures over $cases cases" >&2
	exit 1
}
echo "affected-test: $cases cases passed, read against $root/tooling/ci/affected.sh"
