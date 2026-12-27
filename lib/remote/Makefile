# lib/remote — what an owner's devices sign, seal and approve, for the
# platform and the desktop app (ADR-0459). Its verbs are every
# module's (#1661); `make -C lib/remote ci` is its gate.

include ../../tooling/make/go.mk

# The tests read specs/remote-devices, outside the module (go.mk).
GO_TEST_COUNT := -count=1

.PHONY: ci format lint test build

ci: format lint test build

format:
	$(go-format)

lint:
	$(go-vet)
	$(go-tidy-check)

test:
	$(go-test)

build:
	$(go-build)
