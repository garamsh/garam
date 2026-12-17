# api — garam's API specifications (ADR-0334): openapi.yaml, the
# browser API, and machine.yaml, the machine API, with the return-path
# test vectors. It is a Go module so garam-server takes it by version
# and reads the files through package api; the clients here generate
# from the files in place (tooling/ci/modules names them). Its verbs are
# every module's (#1661); `make -C api ci` is its gate.

include ../tooling/make/go.mk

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
