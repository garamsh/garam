# lib/card — the rules of the card a bot asks a person with, which the
# platform and the desktop app share (ADR-0432). Its verbs are every
# module's (#1661); `make -C lib/card ci` is its gate.

include ../../tooling/make/go.mk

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
