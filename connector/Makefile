# garam's connectors (ADR-0196, ADR-0210).
include ../tooling/make/go.mk

# `make -C connector package` builds the host connector's .deb and .rpm
# into packaging/out/ and `test-packages` installs each in a container
# (connector/README.md). Neither is part of `ci`, no workflow runs them
# and nothing uploads what they build: distribution waits for the
# owner's decision.

.PHONY: ci format lint test build package test-packages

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

# The version counts the commits behind HEAD, so a later build upgrades
# an earlier one.
VERSION ?= 0.0.0+$(shell git rev-list --count HEAD).$(shell git rev-parse --short=12 HEAD)
OUT := packaging/out

# No bot proposes a bump of nfpm or the two test images and no scheduled
# review is named, so they are the PM's to move.
NFPM := go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0
DEBIAN_TEST_IMAGE := debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
FEDORA_TEST_IMAGE := fedora:44@sha256:15da97ed9aa94dd3d92c3925eb89520f6c80e07ea7ee24cba848d1f8b6912b3e
DEBIAN_TEST_SETUP := apt-get update -q && apt-get install -y -q --no-install-recommends systemd && exec /lib/systemd/systemd
FEDORA_TEST_SETUP := dnf install -y -q systemd util-linux && exec /usr/lib/systemd/systemd

package:
	rm -rf $(OUT)
	mkdir -p $(OUT)
	CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags='-w -s -X main.version=$(VERSION)' -o $(OUT)/garam-connector ./cmd/host
	@arch=$$(go env GOARCH) && for format in deb rpm; do \
		VERSION='$(VERSION)' ARCH=$$arch $(NFPM) package --config packaging/nfpm.yaml --packager $$format --target $(OUT)/ || exit $$?; \
	done
	@echo 'package: $(VERSION)' && ls -l $(OUT)/*.deb $(OUT)/*.rpm

# install_test <image> <setup> <package suffix>. The container boots
# systemd, which needs it privileged, and is removed afterwards.
install_test = set -e; \
	package=$$(cd $(OUT) && ls *.$(3)); \
	container=$$(docker run -d --privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock -e container=docker \
		-v '$(CURDIR)/$(OUT):/packages:ro' -v '$(CURDIR)/packaging/test:/test:ro' $(1) sh -c '$(2)'); \
	trap 'docker rm -f -v $$container >/dev/null' EXIT; \
	for _ in $$(seq 180); do \
		state=$$(docker exec $$container systemctl is-system-running 2>/dev/null || true); \
		case $$state in running|degraded) break ;; esac; \
		test "$$(docker inspect --format '{{.State.Running}}' $$container)" = true || { docker logs $$container; exit 1; }; \
		sleep 2; \
	done; \
	docker exec $$container /test/install.sh "/packages/$$package"

test-packages: package
	@$(call install_test,$(DEBIAN_TEST_IMAGE),$(DEBIAN_TEST_SETUP),deb)
	@$(call install_test,$(FEDORA_TEST_IMAGE),$(FEDORA_TEST_SETUP),rpm)
