# lib/platform-sdk-go — the Go client of the platform's browser API,
# generated from api/openapi.yaml (ADR-0132, ADR-0334), and, in its
# `machine` package, of the machine API from api/machine.yaml.
# Its verbs are every module's (#1661); `make -C lib/platform-sdk-go ci`
# is its gate. garam-cli's tests call the browser client, and what its
# types carry is tested here; the machine client's own test sits in
# machine/.

include ../../tooling/make/go.mk

.PHONY: ci format lint test build gen check-gen

ci: format lint test build check-gen

format:
	$(go-format)

lint:
	$(go-vet)
	$(go-tidy-check)

test:
	$(go-test)

build:
	$(go-build)

gen:
	$(OAPI_CODEGEN) --config oapi-codegen.yaml ../../api/openapi.yaml
	$(OAPI_CODEGEN) --config machine-codegen.yaml ../../api/machine.yaml

# The output the generator owns, read from its config, since no
# generator answers "what do I own" and none deletes what it stops
# producing. The paths are literal rather than globs: a glob expands
# against the working tree, so a deleted generated directory would fall
# outside it and read as clean (#360).
GEN_PATHS := $(shell sed -n 's|^output: ||p' oapi-codegen.yaml machine-codegen.yaml)

check-gen:
	$(go-check-gen)
