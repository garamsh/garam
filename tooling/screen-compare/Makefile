# tooling/screen-compare — measures a built screen against its design
# HTML (README.md). Its verbs are every module's (#1661); `make -C
# tooling/screen-compare ci` is its gate. The tests run the pinned
# browser, which the first run downloads (browser.mjs).

.PHONY: ci install format lint test

ci: install format lint test

install:
	pnpm install --frozen-lockfile

FILES = $(shell git ls-files --cached --others --exclude-standard)
SCRIPTS = $(filter %.mjs,$(FILES))

format:
	@echo 'format: $(words $(FILES)) files under tooling/screen-compare (prettier)'
	@test -n '$(FILES)' || { echo 'format: nothing to check — git lists no file under tooling/screen-compare'; exit 1; }
	pnpm format

lint:
	@echo 'lint: $(words $(SCRIPTS)) scripts (node --check)'
	@test -n '$(SCRIPTS)' || { echo 'lint: nothing to lint — git lists no script'; exit 1; }
	@for f in $(SCRIPTS); do node --check $$f || exit 1; done

test:
	pnpm test
