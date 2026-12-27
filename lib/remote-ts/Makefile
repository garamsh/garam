# lib/remote-ts — what an owner's devices sign and seal, in TypeScript
# for an approved browser (ADR-0457, ADR-0467). It ships TypeScript
# source, which each app compiles. Its verbs are every module's
# (#1661); `make -C lib/remote-ts ci` is its gate.

.PHONY: ci install format lint test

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

test:
	pnpm test
