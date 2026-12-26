# lib/cowork — the rules of a Cowork page the platform and the desktop
# app share (ADR-0363). Its verbs are every module's (#1661);
# `make -C lib/cowork ci` is its gate.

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
