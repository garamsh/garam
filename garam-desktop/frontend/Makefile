# garam-desktop/frontend — the desktop app's page (ADR-0202), a Vite and
# React package that installs from the workspace's lockfile at the root.
# Its verbs are every module's (#1661); `make -C garam-desktop/frontend
# ci` is its gate, and `build` writes the dist/ the core embeds.

.PHONY: ci install format lint test build

ci: install format lint test build

# install pins the install to the lockfile, which pnpm would otherwise
# resolve itself.
install:
	pnpm install --frozen-lockfile

# prettier reports no count and exits 0 when its ignore files leave it
# nothing, so the files it checks are listed first and zero fails. The
# bindings are the generator's, which garam-desktop's check-gen holds to
# what it writes.
FORMAT_FILES = $(shell git ls-files --cached --others --exclude-standard -- '*.ts' '*.tsx' '*.json' '*.html' ':!:bindings')

format:
	@echo 'format: $(words $(FORMAT_FILES)) files (prettier)'
	@test -n '$(FORMAT_FILES)' || { echo 'format: nothing to check — git lists no file prettier reads'; exit 1; }
	@pnpm exec prettier --check $(FORMAT_FILES)

# tsc is the page's linter: strict, with unused locals and parameters
# errors. ESLint arrives with the first screen. dependency-cruiser keeps
# the folders of src/ (.dependency-cruiser.mjs).
lint:
	pnpm typecheck
	pnpm boundaries

test:
	pnpm test

# vite empties dist/, and with it the tracked .gitkeep that lets the
# core compile before the page is built, so the build puts it back.
build:
	pnpm build
	touch dist/.gitkeep
