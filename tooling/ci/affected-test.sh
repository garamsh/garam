#!/bin/sh
# Checks the modules tooling/ci/affected.sh selects, and the reason it
# prints for each (#1661). Each case commits a change to a scratch
# repository laid out as this one is — two Go modules in go.work, one
# requiring the other; a pnpm package depending on the first through
# the table; a folder no module owns — and runs this tree's copy of the
# script against the commit before it, so the tree is clean whatever
# state this one is in.
#
# Every case reads both what is selected and what is not, so a script
# selecting everything fails here as surely as one selecting nothing.
set -eu

root=$(pwd)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT INT TERM

repo=$scratch/repo
export AFFECTED_OWN_JOB=web
mkdir -p "$repo/tooling/ci" "$repo/lib" "$repo/app" "$repo/web" "$repo/docs" "$repo/bot/api"
cp tooling/ci/affected.sh "$repo/tooling/ci/"
cat >"$repo/tooling/ci/modules" <<'TABLE'
# A comment, and a blank line after it.

lib
app
web lib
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

cases=$((cases + 1))
rm -f "$scratch/github-output"
change app/main.go
has '  app: changed (app/main.go)'
has 'affected: 1 of 4 modules'
has 'affected: ci=["app"] written to '"$scratch/github-output"
has 'affected: package — changed (app/main.go)'
printf 'ci=["app"]\npackage=true\nfull=false\n' | cmp -s - "$scratch/github-output" \
	|| fail "the output file holds other lines than ci=[\"app\"], package=true and full=false: $(cat "$scratch/github-output")"

cases=$((cases + 1))
change lib/lib.go
has '  lib: changed (lib/lib.go)'
has '  app: depends on lib'
has '  web: depends on lib'
has 'affected: 3 of 4 modules'
has 'affected: ci=["web","lib app"] written to '"$scratch/github-output"
grep -q '^  tooling:' "$out" && fail "tooling was selected by a change to lib: $(cat "$out")"

cases=$((cases + 1))
change go.work
has '  lib: root file go.work'
has '  app: root file go.work'
has '  web: root file go.work'
has '  tooling: root file go.work'
has 'affected: 4 of 4 modules'

cases=$((cases + 1))
change docs/README.md
has 'affected: in no module, so selecting none: docs/README.md'
has 'affected: 0 of 4 modules'

# A workspace module WORKSPACE_EXCLUDE names is not served by this
# selection: it is absent from the table and its change selects none,
# which is how bot/ is kept to its own workflows (ADR-0218).
cases=$((cases + 1))
change bot/bot.go
has 'affected: in no module, so selecting none: bot/bot.go'
has 'affected: 0 of 4 modules'
grep -q '^  ' "$out" && fail "an excluded workspace module selected something: $(cat "$out")"

# bot/api is the one edge across: a change under it selects the garam
# modules requiring it. It is also a shipped shape, so the slow checks
# run.
cases=$((cases + 1))
change bot/api/api.go
has '  app: requires bot/api, changed (bot/api/api.go)'
has 'affected: the slow checks run — sensitive path (bot/api/api.go)'
has 'affected: 1 of 4 modules'

# The promotion into the branch releases are cut from: every module,
# whatever changed.
cases=$((cases + 1))
change docs/README.md
(cd "$repo" && AFFECTED_EVERY='a promotion into main' tooling/ci/affected.sh HEAD~1) >"$out" 2>&1 \
	|| fail "the script failed on AFFECTED_EVERY: $(cat "$out")"
has '  app: a promotion into main'
has 'affected: every module — a promotion into main'
has 'affected: 4 of 4 modules'
has 'affected: package — a promotion into main'
grep -qxF 'full=true' "$scratch/github-output" \
	|| fail "the output file does not say full=true: $(cat "$scratch/github-output")"

# Only documents, tests and test data skip the package jobs
# (ADR-0392). The output file says so, which is what the workflow reads.
cases=$((cases + 1))
mkdir -p "$repo/app/testdata" "$repo/web/src"
rm -f "$scratch/github-output"
change docs/README.md app/main_test.go app/testdata/case.json web/src/App.test.tsx web/index.test.ts web/README.md
has 'affected: no package — only documents, tests or test data changed'
grep -qxF 'package=false' "$scratch/github-output" \
	|| fail "the output file does not say package=false: $(cat "$scratch/github-output")"

# Any other file packages, one no list names included; those under bot/
# select no module and package all the same.
mkdir -p "$repo/web/frontend" "$repo/bot/cmd/garam-bot" "$repo/bot/packaging"
for input in web/frontend/Makefile web/frontend/index.html bot/cmd/garam-bot/main.go \
	app/assets_production.go bot/packaging/unit.service lib/go.mod an-unknown-file; do
	cases=$((cases + 1))
	change "$input"
	has "affected: package — changed ($input)"
done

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

# A sensitive file and the label run the slow checks of what the change
# reaches, and select no other module.
cases=$((cases + 1))
rm -f "$scratch/github-output"
change app/token.go
has 'affected: 1 of 4 modules'
cases=$((cases + 1))
rm -f "$scratch/github-output"
change app/main.go
(cd "$repo" && AFFECTED_OUTPUT="$scratch/github-output" AFFECTED_FULL='the full-ci label' tooling/ci/affected.sh HEAD~1) >"$out" 2>&1 \
	|| fail "the script failed on AFFECTED_FULL: $(cat "$out")"
has 'affected: the slow checks run — the full-ci label'
has 'affected: 1 of 4 modules'
grep -qxF 'full=true' "$scratch/github-output" \
	|| fail "the label did not say full=true: $(cat "$scratch/github-output")"

# A document on such a path is a document, and an ordinary file runs
# only what it reaches.
cases=$((cases + 1))
mkdir -p "$repo/app/internal/token" "$repo/docs/login"
rm -f "$scratch/github-output"
mkdir -p "$repo/app/internal/token/testdata"
change app/internal/token/README.md app/internal/token/a_test.go \
	app/internal/token/testdata/a.json web/src/session.test.ts docs/login/flow.txt app/main.go
grep -q 'the slow checks run' "$out" && fail "an ordinary change ran the slow checks: $(cat "$out")"
grep -qxF 'full=false' "$scratch/github-output" \
	|| fail "the output file does not say full=false: $(cat "$scratch/github-output")"

# Outside every module, a file that is no document and not under bot/
# runs every module's check too.
cases=$((cases + 1))
change an-unknown-file
has '  lib: unknown file an-unknown-file'
has '  tooling: unknown file an-unknown-file'
has 'affected: 4 of 4 modules'

# A file moved out of a packaging folder is still a change to it.
cases=$((cases + 1))
git mv bot/packaging/unit.service docs/unit.service
git commit -qm move
(cd "$repo" && tooling/ci/affected.sh HEAD~1) >"$out" 2>&1 || fail "the script failed on a move: $(cat "$out")"
has 'affected: package — changed (bot/packaging/unit.service)'

# The public skills are no module: tooling checks them, and no package
# holds them.
cases=$((cases + 1))
mkdir -p "$repo/skills/catalog/one"
change skills/catalog/one/entry.yaml
has '  tooling: the public skills, changed (skills/catalog/one/entry.yaml)'
has 'affected: 1 of 4 modules'
has 'affected: no package — only documents, tests or test data changed'

# The phone app reads files of other modules that no edge names: such a
# file selects it, another file of the same module does not, and no
# package is built for the app itself.
cases=$((cases + 1))
mkdir -p "$repo/garam-mobile" "$repo/lib/design/src/styles"
printf 'ci:\n' >"$repo/garam-mobile/Makefile"
echo garam-mobile >>"$repo/tooling/ci/modules"
git add -A
git commit -qm mobile
change lib/design/src/styles/globals.css
has '  garam-mobile: reads lib/design/src/styles/globals.css'
change lib/lib.go
grep -q '^  garam-mobile:' "$out" && fail "a file the phone app does not read selected it: $(cat "$out")"
change garam-mobile/main.dart
has '  garam-mobile: changed (garam-mobile/main.dart)'
has 'affected: 1 of 5 modules'
has 'affected: no package — only documents, tests or test data changed'

# A module given a job of its own that the table does not list is
# refused, so one renamed there does not join the others unseen.
cases=$((cases + 1))
if (cd "$repo" && AFFECTED_OWN_JOB=gone tooling/ci/affected.sh HEAD) >"$out" 2>&1; then
	fail "an unlisted module was given a job of its own: $(cat "$out")"
else
	has 'affected: AFFECTED_OWN_JOB names gone, and tooling/ci/modules lists no such module'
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
