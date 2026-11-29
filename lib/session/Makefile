# lib/session — the person's session with the platform, signed in by
# the device grant and kept in a credentials file (ADR-0120,
# ADR-0202). Its verbs are every module's (#1661);
# `make -C lib/session ci` is its gate.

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
