# lib/skilltext — the rules of a skill's text (ADR-0431). Its verbs
# are every module's (#1661); `make -C lib/skilltext ci` is its gate.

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
