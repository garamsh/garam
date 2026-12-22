# The repository's entry points over every module (#1661). Each module
# keeps its own Makefile answering the same verbs, and this file runs a
# verb in every module defining it, picks the modules a change can
# affect, and holds the few tasks that span modules: the one package
# and the repository's own utilities. The server's modules, its images
# and its stack are garam-server's (ADR-0334).

include tooling/make/test-images.mk

# The modules, in the order tooling/ci/modules lists them, and the
# ones whose Makefile defines a verb. A module leaves out a verb it has
# no use for rather than defining an empty one.
MODULES := $(shell sed 's/\#.*//' tooling/ci/modules | awk 'NF {print $$1}')
modules-with = $(strip $(foreach m,$(MODULES),$(if $(shell grep -q '^$(1):' $(m)/Makefile && echo y),$(m))))

# Every verb a module answers, run in each module defining it, in table
# order. `ci` is the whole set: every module's fast gate, Docker-free.
# `install` installs every web package from its lockfile.
VERBS := ci install format lint test build gen check-gen

.PHONY: $(VERBS) affected template-diff search
.PHONY: bundle-deps package-files package-arch package test-package-arch separate-packages test-packages test-repositories

$(VERBS):
	@test -n '$(call modules-with,$@)' || { echo '$@: no module defines it — tooling/ci/modules or a module Makefile is misread'; exit 1; }
	@echo '$@: $(words $(call modules-with,$@)) modules — $(call modules-with,$@)'
	@set -e; for m in $(call modules-with,$@); do $(MAKE) --no-print-directory -C $$m $@; done

# affected prints the modules a change since BASE can affect, each with
# its reason; tooling/ci/affected.sh states how it chooses. CI runs the
# same script to pick its jobs.
affected:
	@test -n '$(BASE)' || { echo 'affected: name the base, as make affected BASE=origin/dev' >&2; exit 1; }
	@tooling/ci/affected.sh '$(BASE)'

# The template commit this repository has taken every improvement from,
# up to. Nothing can derive it, since an adapted file differs from the
# template by design, so the pull request that takes template content
# moves it in a diff a reviewer reads (#775, #777).
TEMPLATE_SYNCED := 3d0c87aaf8d363fc304df45a588928febc97097a

# The template paths this repository leaves out on purpose, each for a
# reason a reader can check: template-diff reports them as omitted
# rather than absent, so an absent path still stands out as one nobody
# chose to drop. docs/convention/stack-rust.md goes because garam holds
# no Rust since the policy service moved to garam-server (#3075).
TEMPLATE_OMITTED := docs/convention/stack-rust.md

template-diff:
	@TEMPLATE_SYNCED='$(TEMPLATE_SYNCED)' TEMPLATE_OMITTED='$(TEMPLATE_OMITTED)' tooling/template-diff.sh

# Q reaches awk through the environment and never through the command
# text, so a phrase holding a quote is searched for rather than run.
export SEARCH_Q = $(Q)

search:
	@tooling/search.sh

# The one install (ADR-0217): `make package` builds the `garam` package
# carrying the desktop app and garam-bot's daemon together, into
# packaging/out/dist/. It replaces the separate packages, the host
# connector's included, which no release carries (ADR-0331). It
# is no part of `ci`: the bundle-package job of .github/workflows/ci.yml
# runs it and test-package-arch in one invocation so the build runs
# once. Nothing uploads what it builds.
#
# sluice, the egress gateway the app runs (garam-bot ADR 0096 decision
# 5), builds from the release garam-desktop/go.mod names as a tool, the
# one whose egressapi and sealed modules the app links.
#
# The daemon's files build from the in-tree module under bot/: cmd/garam-bot
# and cmd/claude-adapter, the host sandbox's entrypoint, are built
# there and its packaging/ is staged beside the binaries.
#
# No bot proposes a bump of nfpm and no scheduled review is named, so it
# is the PM's to move (garam-desktop/Makefile). The Arch, Debian and
# Fedora test images are in tooling/make/test-images.mk, which records
# the same for them.
VERSION ?= 0.0.0-dev
BUNDLE_OUT := packaging/out
BUNDLE_DIST := $(BUNDLE_OUT)/dist
BUNDLE_FILES := $(BUNDLE_OUT)/files
BUNDLE_DAEMON := $(BUNDLE_OUT)/garam-bot
NFPM := go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0

# What the bundle needs beyond the two modules' own builds: the
# desktop's system libraries, and rpm and bsdtar to read the built
# packages back.
BUNDLE_PACKAGES := rpm file libarchive-tools

bundle-deps:
	@$(MAKE) --no-print-directory -C garam-desktop system-deps
	@if test -n "$$CI"; then \
		tooling/ci/apt-install.sh $(BUNDLE_PACKAGES) && echo 'bundle-deps: installed $(BUNDLE_PACKAGES)'; \
	else \
		echo 'bundle-deps: needs $(BUNDLE_PACKAGES), not checked outside CI'; \
	fi

package-files: bundle-deps
	chmod -R u+w $(BUNDLE_OUT) 2>/dev/null || true
	rm -rf $(BUNDLE_OUT)
	mkdir -p $(BUNDLE_DIST) $(BUNDLE_FILES)/usr/bin $(BUNDLE_FILES)/usr/lib/garam-bot $(BUNDLE_FILES)/usr/lib/garam \
		$(BUNDLE_FILES)/usr/share/applications \
		$(BUNDLE_FILES)/usr/share/icons/hicolor/scalable/apps
	@$(MAKE) --no-print-directory -C garam-desktop/frontend install build
	cd garam-desktop && go build -tags production -trimpath -buildvcs=false -ldflags='-w -s -X github.com/garamsh/garam/garam-desktop/internal/app.Version=$(VERSION)' -o $(CURDIR)/$(BUNDLE_FILES)/usr/bin/garam-desktop ./cmd/garam-desktop
	cd garam-desktop && CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags='-s -w' -o $(CURDIR)/$(BUNDLE_FILES)/usr/lib/garam/sluice github.com/garamsh/sluice/cmd/sluice
	cp garam-desktop/packaging/garam-desktop.desktop $(BUNDLE_FILES)/usr/share/applications/garam-desktop.desktop
	cp garam-desktop/packaging/garam-desktop.svg $(BUNDLE_FILES)/usr/share/icons/hicolor/scalable/apps/garam-desktop.svg
	cd bot && CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -trimpath -ldflags='-s -w' -o $(CURDIR)/$(BUNDLE_FILES)/usr/bin/garam-bot ./cmd/garam-bot
	cd bot && CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -trimpath -ldflags='-s -w' -o $(CURDIR)/$(BUNDLE_FILES)/usr/lib/garam-bot/claude-adapter ./cmd/claude-adapter
	cd bot && CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -trimpath -ldflags='-s -w' -o $(CURDIR)/$(BUNDLE_FILES)/usr/lib/garam-bot/acp-adapter ./cmd/acp-adapter
	mkdir -p $(BUNDLE_DAEMON)
	cp -r bot/packaging/. $(BUNDLE_DAEMON)/ && chmod -R u+w $(BUNDLE_DAEMON)

# The Arch package alone, for a PC that has bsdtar and neither dpkg-deb
# nor rpm. `package` builds on it, so CI builds and reads back all three.
# Each artifact is read back: its metadata, and the files it holds. The
# .deb without one of its AppArmor profiles fails here, so a release
# publishes none (ADR-0361, ADR-0384).
package-arch: package-files
	VERSION='$(VERSION)' $(NFPM) package --config packaging/nfpm.yaml --packager archlinux --target '$(BUNDLE_DIST)/garam-$(VERSION)-x86_64.pkg.tar.zst'
	bsdtar -xOf '$(BUNDLE_DIST)/garam-$(VERSION)-x86_64.pkg.tar.zst' .PKGINFO
	bsdtar -tf '$(BUNDLE_DIST)/garam-$(VERSION)-x86_64.pkg.tar.zst'
	@echo 'package-arch: $(VERSION)' && ls -l $(BUNDLE_DIST)

package: package-arch
	VERSION='$(VERSION)' $(NFPM) package --config packaging/nfpm.yaml --packager deb --target '$(BUNDLE_DIST)/garam_$(VERSION)_amd64.deb'
	VERSION='$(VERSION)' $(NFPM) package --config packaging/nfpm.yaml --packager rpm --target '$(BUNDLE_DIST)/garam-$(VERSION).x86_64.rpm'
	dpkg-deb --info '$(BUNDLE_DIST)/garam_$(VERSION)_amd64.deb'
	dpkg-deb --contents '$(BUNDLE_DIST)/garam_$(VERSION)_amd64.deb'
	@for profile in garam-bwrap:/usr/lib/garam/bwrap garam-desktop:/usr/bin/garam-desktop; do \
		dpkg-deb --fsys-tarfile '$(BUNDLE_DIST)/garam_$(VERSION)_amd64.deb' \
			| tar -xO "./etc/apparmor.d/$${profile%%:*}" \
			| grep -q "^profile $${profile%%:*} $${profile#*:} " \
			|| { echo "package: the .deb holds no AppArmor profile of $${profile#*:}" >&2; exit 1; }; \
	done; echo 'package: the .deb holds its 2 AppArmor profiles'
	rpm -qp --info --requires --list '$(BUNDLE_DIST)/garam-$(VERSION).x86_64.rpm'
	@echo 'package: $(VERSION)' && ls -l $(BUNDLE_DIST)

# Installs the Arch package in an unprivileged container that runs no
# systemd and runs packaging/test/install-arch.sh there. A privileged
# Arch container, or systemd inside one, crashed this host (sauce,
# 2026-12-08), and neither is needed to install with pacman and read
# the files, the accounts, the units and the removal. It is not part of
# `make ci` either.
test-package-arch: package
	@package=$$(cd $(BUNDLE_DIST) && ls *.pkg.tar.zst); \
	docker run --rm \
		-v '$(CURDIR)/$(BUNDLE_DIST):/packages:ro' -v '$(CURDIR)/packaging/test:/test:ro' \
		$(ARCH_TEST_IMAGE) /test/install-arch.sh "/packages/$$package"

# The three separate packages the bundle replaces, as stand-ins that
# each ship one file: `make test-packages` installs them and then the
# bundle, on Debian and Fedora, so the bundle's Replaces and Obsoletes
# are checked where the defect was (ADR-0217), and a host connector left
# installed is removed with it (ADR-0331).
SEPARATE := garam-desktop:/usr/bin/garam-desktop garam-connector:/usr/bin/garam-connector garam-bot-daemon:/usr/bin/garam-bot
SEPARATE_DIR := $(BUNDLE_OUT)/separate

separate-packages: package
	rm -rf $(SEPARATE_DIR)
	mkdir -p $(SEPARATE_DIR)
	: > $(SEPARATE_DIR)/dummy
	@for pair in $(SEPARATE); do \
		name=$${pair%%:*}; bin=$${pair#*:}; \
		for format in deb rpm; do \
			NAME=$$name BIN=$$bin VERSION='$(VERSION)' \
				$(NFPM) package --config packaging/test/separate/nfpm.yaml --packager $$format --target $(SEPARATE_DIR)/ || exit $$?; \
		done; \
	done
	@ls -l $(SEPARATE_DIR)

# Installs the bundle's .deb on Debian and .rpm on Fedora, in
# unprivileged containers that run no systemd, over the three stand-in
# packages and then fresh, and checks the replacement and the files. A
# privileged container, or systemd inside one, crashed this host (sauce,
# 2026-12-08); neither is needed to install with dpkg/apt and rpm/dnf
# and read what they wrote. It is not part of `make ci` either.
test-packages: separate-packages
	@deb=$$(cd $(BUNDLE_DIST) && ls *.deb); \
	docker run --rm \
		-v '$(CURDIR)/$(BUNDLE_DIST):/packages:ro' \
		-v '$(CURDIR)/$(SEPARATE_DIR):/separate:ro' \
		-v '$(CURDIR)/packaging/test:/test:ro' \
		$(DEBIAN_TEST_IMAGE) /test/install-deb.sh "/packages/$$deb"
	@rpm=$$(cd $(BUNDLE_DIST) && ls *.rpm); \
	docker run --rm -e DNF_NET='$(DNF_NET)' \
		-v '$(CURDIR)/$(BUNDLE_DIST):/packages:ro' \
		-v '$(CURDIR)/$(SEPARATE_DIR):/separate:ro' \
		-v '$(CURDIR)/packaging/test:/test:ro' \
		$(FEDORA_TEST_IMAGE) /test/install-rpm.sh "/packages/$$rpm"

# The apt, dnf and pacman repositories (ADR-0376), with a throwaway key
# and stand-ins of the package: an Ubuntu container, as the release's
# runner is, publishes them into a directory standing for the release
# storage, and Debian, Fedora and Arch containers install and upgrade
# from it. It is not part of `make ci` either.
REPOS_OUT := $(CURDIR)/$(BUNDLE_OUT)/repositories
REPOS_TEST := $(CURDIR)/packaging/test/repositories

test-repositories:
	rm -rf $(REPOS_OUT)
	mkdir -p $(REPOS_OUT)/made $(REPOS_OUT)/out
	$(REPOS_TEST)/build.sh $(REPOS_OUT)/made $(NFPM)
	docker run --rm -e HOST_OWNER="$$(id -u):$$(id -g)" \
		-v '$(CURDIR):/src:ro' -v '$(REPOS_OUT)/made:/made:ro' -v '$(REPOS_OUT)/out:/out' \
		$(UBUNTU_TEST_IMAGE) /src/packaging/test/repositories/publish.sh
	@set -e; for pair in 'deb $(DEBIAN_TEST_IMAGE)' 'rpm $(FEDORA_TEST_IMAGE)' 'arch $(ARCH_TEST_IMAGE)'; do \
		docker run --rm -v '$(REPOS_OUT)/out/first:/first:ro' -v '$(REPOS_OUT)/out/last:/last:ro' \
			-v '$(REPOS_TEST):/test:ro' \
			$${pair#* } /test/install-$${pair%% *}.sh "$$(cat $(REPOS_OUT)/made/key.fpr)"; \
	done
