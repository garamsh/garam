# tooling — the repository's own scripts, and the checks over what no
# module owns: the workflows, the shell scripts and the compose files.
# Its verbs are every
# module's (#1661); `make -C tooling ci` is its gate. Every script here
# reads paths from the repository root, so each recipe runs there.

include make/go.mk

# The skills catalog's test reads skills/, outside the module (go.mk).
GO_TEST_COUNT := -count=1

.PHONY: ci format lint test build check-compose-ports check-bot-boundary check-case-names check-names

# Two more tool directives, pinned and moved on the terms go.mk states
# and named beside them in `.github/dependabot.yml`. Neither writes
# output this repository commits, so a bump of either lands on its own
# and `check-gen` says nothing about it. They read what nothing else
# here reads: release.yml, whose first execution is the first tag, and
# the shell scripts, one of which no Make target calls (#840).
ACTIONLINT := go tool actionlint
SHFMT := go tool shfmt

ci: format lint test build check-compose-ports check-bot-boundary

# The Go of skills-catalog/ (ADR-0431), held to what every Go module's
# is. Its tests build the list this repository publishes, skills/catalog.
format:
	$(go-format)

build:
	$(go-build)

# What actionlint and shfmt will read, counted on lint's line.
# actionlint given no path finds the workflows itself and shfmt given a
# directory walks it, and either sweep coming back empty exits zero
# reading exactly like the run that read every file — so the paths are
# listed here and an empty list fails below. The shell sweep takes three
# roots: `tooling/`, `packaging/` and the repository root.
WORKFLOW_FILES = $(shell cd $(REPO_ROOT) && find .github/workflows -type f \( -name '*.yml' -o -name '*.yaml' \))
SHELL_SCRIPTS = $(shell cd $(REPO_ROOT) && { find . -maxdepth 1 -type f -name '*.sh'; find tooling packaging -type f -name '*.sh'; })

# actionlint runs with shellcheck and pyflakes named off, so it is one
# check on every machine, and its ref-keyed checks reach no action
# pinned by full SHA (#848, #854, #858). shfmt runs as a POSIX parser
# with output discarded: it fails a syntax error or a bashism the POSIX
# grammar cannot hold, never a layout (#904).
lint: check-case-names check-names
	$(go-vet)
	$(go-tidy-check)
	@cd $(REPO_ROOT)/specs/sandbox-capabilities && go mod tidy -diff
	@echo 'lint: $(words $(WORKFLOW_FILES)) workflows (actionlint), $(words $(SHELL_SCRIPTS)) shell scripts (shfmt)'
	@test -n '$(WORKFLOW_FILES)' && test -n '$(SHELL_SCRIPTS)' \
		|| { echo 'lint: nothing to lint — .github/workflows or the shell sweep matched no input; the counts above name which'; exit 1; }
	@cd $(REPO_ROOT) && $(ACTIONLINT) -shellcheck= -pyflakes= $(WORKFLOW_FILES)
	@cd $(REPO_ROOT) && $(SHFMT) -ln posix $(SHELL_SCRIPTS) >/dev/null

# The script tests, none of which needs Docker:
# tooling/release-version-test.sh (ADR-0443),
# tooling/release-order-test.sh (ADR-0443),
# tooling/release-index.test.mjs, tooling/release-publish-test.sh (ADR-0231) and
# tooling/update-bundle-test.sh (ADR-0395),
# tooling/release-purge-test.sh, tooling/browser-pin-test.sh (ADR-0368),
# tooling/skills-catalog-publish-test.sh (ADR-0431),
# tooling/registry-config-test.sh (ADR-0232),
# tooling/ci/affected-test.sh (#1661),
# tooling/ci/lint-changed-test.sh,
# tooling/ci/apt-install-test.sh,
# tooling/ci/case-names-test.sh,
# tooling/ci/warm-test.sh and
# tooling/check-compose-ports-test.sh.
test:
	$(go-test)
	@cd $(REPO_ROOT) && tooling/release-version-test.sh
	@cd $(REPO_ROOT) && tooling/release-order-test.sh
	@cd $(REPO_ROOT) && node --test tooling/release-index.test.mjs
	@cd $(REPO_ROOT) && tooling/release-publish-test.sh
	@cd $(REPO_ROOT) && tooling/update-bundle-test.sh
	@cd $(REPO_ROOT) && tooling/release-purge-test.sh
	@cd $(REPO_ROOT) && tooling/skills-catalog-publish-test.sh
	@cd $(REPO_ROOT) && tooling/browser-pin-test.sh
	@cd $(REPO_ROOT) && tooling/registry-config-test.sh
	@cd $(REPO_ROOT) && tooling/ci/affected-test.sh
	@cd $(REPO_ROOT) && tooling/ci/lint-changed-test.sh
	@cd $(REPO_ROOT) && tooling/ci/apt-install-test.sh
	@cd $(REPO_ROOT) && tooling/ci/case-names-test.sh
	@cd $(REPO_ROOT) && tooling/ci/warm-test.sh
	@cd $(REPO_ROOT) && tooling/check-compose-ports-test.sh

# Every compose file git knows, a new one not yet committed included.
check-compose-ports:
	@cd $(REPO_ROOT) && tooling/check-compose-ports.sh \
		$$(git ls-files --cached --others --exclude-standard -- '*compose*.yml' '*compose*.yaml')

# The module boundary under bot/ (ADR-0218): code under bot/ imports
# nothing of garam outside bot/, and garam outside bot/ imports only
# bot/api from it. The two sides are separate Go modules, so an import
# across them is a go.mod line once `go mod tidy` is applied, and each
# module's gate fails one that is not tidy (go-tidy-check), under every
# build tag but `ignore`. These read the go.mod lines. git grep exits 1
# when it finds nothing, the one result that passes.
check-bot-boundary:
	@cd $(REPO_ROOT) && git grep -nP '^(?!module )(?:(?!//).)*github\.com/garamsh/garam(?!/bot(?![\w.~-]))' -- 'bot/*go.mod'; test $$? -eq 1 || { echo 'bot-boundary: a go.mod under bot/ names garam outside bot/' >&2; exit 1; }
	@cd $(REPO_ROOT) && git grep -nP '^(?!module )(?:(?!//).)*github\.com/garamsh/garam/bot(?![\w.~-])(?!/api(?![\w.~-]))' -- '*go.mod' ':!bot/'; test $$? -eq 1 || { echo 'bot-boundary: a go.mod outside bot/ names a bot/ module other than bot/api' >&2; exit 1; }

# No tracked folder or file is named util, utils, common, shared,
# helpers, helper or misc (.ls-lint.yml). The paths are the ones HEAD
# holds, folders among them, so nothing ignored or generated is read.
# ci.yml runs it on every pull request.
check-names:
	@cd $(REPO_ROOT) && git ls-tree -r -t -z --name-only HEAD | xargs -0 go tool ls_lint

# No two tracked paths differ in letter case alone, extensions aside:
# macOS and Windows read them as one. ci.yml runs it on every pull
# request, whichever modules the change selects.
check-case-names:
	@cd $(REPO_ROOT) && tooling/ci/case-names.sh
