# lib/remote-ts — what an owner's devices sign and seal, in TypeScript
# for an approved browser (ADR-0457, ADR-0467). It ships TypeScript
# source, which each app compiles. Its verbs are every module's
# (#1661); `make -C lib/remote-ts ci` is its gate.

SEALED := $(CURDIR)/build/sealed.json

.PHONY: ci install format lint test check-browsers check-safari serve-browser-check

# The engines of BROWSERS, which check-browsers downloads and runs in.
# CI adds --with-deps to install what they need of the system.
BROWSERS ?= chromium firefox webkit
BROWSER_INSTALL_FLAGS ?=
comma := ,
empty :=
space := $(empty) $(empty)

ci: install format lint test

install:
	pnpm install --frozen-lockfile

FILES = $(shell git ls-files --cached --others --exclude-standard)

lint:
	@echo 'lint: $(words $(filter %.ts %.mjs %.mts,$(FILES))) files under lib/remote-ts (eslint, tsc)'
	@test -n '$(filter %.ts,$(FILES))' || { echo 'lint: nothing to lint — git lists no TypeScript under lib/remote-ts'; exit 1; }
	pnpm lint
	pnpm typecheck

format:
	@echo 'format: $(words $(FILES)) files under lib/remote-ts (prettier, less its ignore files)'
	@test -n '$(FILES)' || { echo 'format: nothing to check — git lists no file under lib/remote-ts'; exit 1; }
	pnpm format

# The tests run both ways against lib/remote: they open what it sealed,
# from the vectors, and write $(SEALED) for it to open.
test:
	rm -f $(SEALED)
	pnpm test
	cd ../remote && go test -count=1 -v . \
		-run '^TestOpen_WhatAnotherImplementationSealed$$' -sealed=$(SEALED) \
		| tee /dev/stderr | grep '^--- PASS: ' >/dev/null

# A slow check, no part of `ci`: it downloads browsers and asks whether
# each keeps the keys of a device (browser/keys.mjs).
check-browsers: install
	pnpm exec playwright-core install $(BROWSER_INSTALL_FLAGS) $(BROWSERS)
	BROWSERS='$(subst $(space),$(comma),$(strip $(BROWSERS)))' pnpm check:browsers

# The same page in Safari itself, on a Mac where `safaridriver
# --enable` was run once.
check-safari: install
	node --test browser/safari.mjs

# The same page for a browser that a person drives, such as Safari,
# which no runner starts: it serves until stopped.
serve-browser-check: install
	node browser/serve.mjs
