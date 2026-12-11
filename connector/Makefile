# garam's connectors (ADR-0196, ADR-0210).
include ../tooling/make/go.mk
include ../tooling/make/test-images.mk

# `make -C connector package` builds the host connector's .deb, .rpm
# and Arch package into packaging/out/, `test-packages` installs the
# first two in a container and `test-package-arch` the third
# (connector/README.md). None is part of `ci`, no workflow runs them
# and nothing uploads what they build: distribution waits for the
# owner's decision.

.PHONY: ci format lint test build package test-packages test-package-arch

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

# No bot proposes a bump of nfpm and no scheduled review is named, so it
# is the PM's to move. The Debian, Fedora and Arch test images are in
# tooling/make/test-images.mk, which records the same for them.
NFPM := go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0
DEBIAN_TEST_SETUP := apt-get update -q && apt-get install -y -q --no-install-recommends systemd && exec /lib/systemd/systemd
FEDORA_TEST_SETUP := dnf install -y -q systemd util-linux && exec /usr/lib/systemd/systemd

package:
	rm -rf $(OUT)
	mkdir -p $(OUT)
	CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags='-w -s -X main.version=$(VERSION)' -o $(OUT)/garam-connector ./cmd/host
	@arch=$$(go env GOARCH) && for format in deb rpm archlinux; do \
		VERSION='$(VERSION)' ARCH=$$arch $(NFPM) package --config packaging/nfpm.yaml --packager $$format --target $(OUT)/ || exit $$?; \
	done
	@echo 'package: $(VERSION)' && ls -l $(OUT)/*.deb $(OUT)/*.rpm $(OUT)/*.pkg.tar.zst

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

# Installs the Arch package in an unprivileged container that runs no
# systemd and runs packaging/test/install-arch.sh there. A privileged
# Arch container, or systemd inside one, crashed this host (sauce,
# 2026-12-08), and neither is needed to install with pacman and read
# the files, the account systemd-sysusers makes and the unit. It is
# not part of `make ci` either.
test-package-arch: package
	@package=$$(cd $(OUT) && ls *.pkg.tar.zst); \
	docker run --rm \
		-v '$(CURDIR)/$(OUT):/packages:ro' -v '$(CURDIR)/packaging/test:/test:ro' \
		$(ARCH_TEST_IMAGE) /test/install-arch.sh "/packages/$$package"
