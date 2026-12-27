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
MODULE_TABLE := $(shell sed 's/\#.*//' tooling/ci/modules | awk 'NF {print $$1}')
MODULES := $(MODULE_TABLE)
modules-with = $(strip $(foreach m,$(MODULES),$(if $(shell grep -q '^$(1):' $(m)/Makefile && echo y),$(m))))

# Every verb a module answers, run in each module defining it, in table
# order, each whatever the ones before it answered. `ci` is the whole
# set: every module's fast gate, Docker-free. MODULES='a b' narrows a
# verb to those, as ci.yml's jobs do.
# `install` installs every web package from its lockfile.
VERBS := ci install format lint test build gen check-gen

.PHONY: $(VERBS) affected template-diff
.PHONY: package-files update-files package-arch package test-package-arch separate-packages test-packages test-repositories
.PHONY: test-package-deb test-package-rpm packages-check desktop-packages desktop-appimage desktop-install-rpm desktop-install-arch repositories-check

$(VERBS):
	@test -z '$(filter-out $(MODULE_TABLE),$(MODULES))' || { echo '$@: tooling/ci/modules lists no $(filter-out $(MODULE_TABLE),$(MODULES))' >&2; exit 1; }
	@test -n '$(call modules-with,$@)' || { echo '$@: no module defines it — tooling/ci/modules or a module Makefile is misread'; exit 1; }
	@echo '$@: $(words $(call modules-with,$@)) modules — $(call modules-with,$@)'
	@failed=; for m in $(call modules-with,$@); do \
		echo "$@: $$m"; $(MAKE) --no-print-directory -C $$m $@ || failed="$$failed $$m"; \
	done; test -z "$$failed" || { echo "$@: failed in$$failed" >&2; exit 1; }

# lint-changed lints the Go packages changed since origin/dev, in every
# module of go.work, for a quick look; `lint` covers them all. A module
# with no Makefile is linted by the one above it.
.PHONY: lint-changed
lint-changed:
	@failed=; for dir in $$(go list -m -f '{{.Dir}}'); do \
		test -f "$$dir/Makefile" || continue; \
		$(MAKE) --no-print-directory -C "$$dir" lint-changed || failed="$$failed $${dir#$(CURDIR)/}"; \
	done; test -z "$$failed" || { echo "lint-changed: failed in$$failed" >&2; exit 1; }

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

# The one install (ADR-0217): `make package` builds the `garam` package
# carrying the desktop app and garam-bot's daemon together, into
# packaging/out/dist/. It replaces the separate packages, the host
# connector's included, which no release carries (ADR-0331). It
# is no part of `ci`: the packages job of .github/workflows/ci.yml runs
# it through `packages-check`. Nothing uploads what it builds.
#
# The app and sluice, the egress gateway it runs (garam-bot ADR 0096
# decision 5), are garam-desktop's own `package-build`.
#
# What the package installs as /usr/bin/garam-desktop and
# /usr/bin/garam-bot is garam-launch, and the programs it runs are in
# /usr/lib/garam, one version whole (ADR-0395).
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

DESKTOP_OUT := garam-desktop/packaging/out

# garam-desktop's `package-build` also installs, on a runner, what reads
# the packages back.
package-files:
	chmod -R u+w $(BUNDLE_OUT) 2>/dev/null || true
	rm -rf $(BUNDLE_OUT)
	mkdir -p $(BUNDLE_DIST) $(BUNDLE_FILES)/usr/bin $(BUNDLE_FILES)/usr/lib/garam \
		$(BUNDLE_FILES)/usr/share/applications \
		$(BUNDLE_FILES)/usr/share/icons/hicolor/scalable/apps
	@$(MAKE) --no-print-directory -C garam-desktop package-build
	@$(MAKE) --no-print-directory -C garam-launch package-build OUT=$(CURDIR)/$(BUNDLE_FILES)/usr/bin
	cp $(DESKTOP_OUT)/garam-desktop $(BUNDLE_FILES)/usr/lib/garam/garam-desktop
	cp $(DESKTOP_OUT)/sluice $(BUNDLE_FILES)/usr/lib/garam/sluice
	cp garam-desktop/packaging/garam-desktop.desktop $(BUNDLE_FILES)/usr/share/applications/garam-desktop.desktop
	cp garam-desktop/packaging/garam-desktop.svg $(BUNDLE_FILES)/usr/share/icons/hicolor/scalable/apps/garam-desktop.svg
	cd bot && CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -trimpath -ldflags='-s -w -X main.version=$(VERSION)' -o $(CURDIR)/$(BUNDLE_FILES)/usr/lib/garam/garam-bot ./cmd/garam-bot
	cd bot && CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -trimpath -ldflags='-s -w' -o $(CURDIR)/$(BUNDLE_FILES)/usr/lib/garam/claude-adapter ./cmd/claude-adapter
	cd bot && CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -trimpath -ldflags='-s -w' -o $(CURDIR)/$(BUNDLE_FILES)/usr/lib/garam/acp-adapter ./cmd/acp-adapter
	mkdir -p $(BUNDLE_DAEMON)
	cp -r bot/packaging/. $(BUNDLE_DAEMON)/ && chmod -R u+w $(BUNDLE_DAEMON)

# What an app updates itself from (ADR-0395): the archive of the
# version's programs and update.json, unsigned until the release signs
# it. Every package holds the same update.json. The facts in it are the
# code's own, printed by each module's cmd/release-facts, and those of
# packaging/release.json. The date is the commit's, so that the same
# commit makes the same bytes.
UPDATE_DATE ?= $(shell TZ=UTC git log -1 --date=format-local:%Y-%m-%dT%H:%M:%SZ --format=%cd)
UPDATE_OUT := $(BUNDLE_OUT)/update

update-files: package-files
	mkdir -p $(UPDATE_OUT)/programs
	cp $(BUNDLE_FILES)/usr/lib/garam/* $(UPDATE_OUT)/programs/
	cd bot && go run ./cmd/release-facts >$(CURDIR)/$(UPDATE_OUT)/bot.json
	cd garam-desktop && go run ./cmd/release-facts >$(CURDIR)/$(UPDATE_OUT)/app.json
	node tooling/update-manifest.mjs facts $(UPDATE_OUT)/bot.json $(UPDATE_OUT)/app.json packaging/release.json >$(UPDATE_OUT)/facts.json
	tooling/update-bundle.sh make '$(VERSION)' '$(UPDATE_DATE)' $(UPDATE_OUT)/facts.json $(UPDATE_OUT)/programs $(BUNDLE_DIST)

# The Arch package alone, for a PC that has bsdtar and neither dpkg-deb
# nor rpm. `package` builds on it, so CI builds and reads back all three.
# Each artifact is read back: its metadata, and the files it holds. The
# .deb without one of its AppArmor profiles fails here, so a release
# publishes none (ADR-0361, ADR-0384).
package-arch: update-files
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
test-packages: test-package-deb test-package-rpm

test-package-deb: separate-packages
	@deb=$$(cd $(BUNDLE_DIST) && ls *.deb); \
	docker run --rm \
		-v '$(CURDIR)/$(BUNDLE_DIST):/packages:ro' \
		-v '$(CURDIR)/$(SEPARATE_DIR):/separate:ro' \
		-v '$(CURDIR)/packaging/test:/test:ro' \
		$(DEBIAN_TEST_IMAGE) /test/install-deb.sh "/packages/$$deb"

test-package-rpm: separate-packages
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

# Every check of the packages, garam-desktop's own beside the bundle's,
# over one build: `make -j4 -O packages-check` builds, then installs and
# packs side by side. The packages job of .github/workflows/ci.yml runs
# it. The repositories wait for
# the build although they need none of it, since it empties their folder.
packages-check: test-package-arch test-packages repositories-check desktop-appimage desktop-install-rpm desktop-install-arch
	@echo 'packages-check: $(VERSION)' && ls -l $(BUNDLE_DIST) $(DESKTOP_OUT)/dist

repositories-check: package
	@$(MAKE) --no-print-directory test-repositories

# The desktop app's own packages take package-build's binaries from
# package-files and nothing from the bundle's packages, so they do not
# wait for them.
desktop-packages: package-files
	@$(MAKE) --no-print-directory -C garam-desktop package-linux

desktop-appimage: desktop-packages
	@$(MAKE) --no-print-directory -C garam-desktop package-appimage

desktop-install-rpm: desktop-packages
	@$(MAKE) --no-print-directory -C garam-desktop install-rpm

desktop-install-arch: desktop-packages
	@$(MAKE) --no-print-directory -C garam-desktop install-arch
