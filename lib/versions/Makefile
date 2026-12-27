# lib/versions — what a version of garam on a PC says of itself, and
# whether it is the one that was signed (ADR-0395). Its verbs are every
# module's (#1661); `make -C lib/versions ci` is its gate.

include ../../tooling/make/go.mk

# The tests read packaging/packages-key.asc, outside the module (go.mk).
GO_TEST_COUNT := -count=1

.PHONY: ci format lint vet-cross test build

ci: format lint test build

format:
	$(go-format)

lint: vet-cross
	$(go-vet)
	$(go-tidy-check)

# The desktop app links it on the other systems it is built for.
vet-cross:
	$(call go-vet-cross,windows)
	$(call go-vet-cross,darwin)

test:
	$(go-test)

build:
	$(go-build)
