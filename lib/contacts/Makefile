# lib/contacts — how a contact is found, which the platform and the
# desktop app share (ADR-0396). Its verbs are every module's (#1661);
# `make -C lib/contacts ci` is its gate.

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
