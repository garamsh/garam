# The entry points of garam's Linux (docs/convention/ci.md §One entry point per task). They run on
# Ubuntu; `build` needs root, mmdebstrap, squashfs-tools, cryptsetup-bin, cpio and zstd, and `test`
# needs Go, KVM and QEMU, and `test-boot`, which starts the system once by emulating its processor, Go and
# QEMU. SNAPSHOT builds from that date in place of the one written down. `check`
# holds the signing and publishing of the list, and the plan of a run, to what they refuse.
SNAPSHOT ?=
# The address the packages' sources are published at, which <out>/source/sources says.
SOURCES ?= https://dl.garam.sh/garam/linux-system/sources
OUT ?= out
TEST_DISK ?= $(OUT)/test-disk.img

.PHONY: build reproducible test-disk test test-engines test-boot check

build:
	sudo SOURCES=$(SOURCES) ./build.sh $(OUT) $(SNAPSHOT)
	sudo chown -R "$$(id -u):$$(id -g)" $(OUT)

# The same inputs make the same files: a second build, compared with the one in OUT.
reproducible:
	sudo SOURCES=$(SOURCES) ./build.sh $(OUT)/again $(SNAPSHOT)
	cd $(OUT) && sha256sum macos/* windows/* source/* >sums && cd again && sha256sum -c ../sums
	sudo rm -rf $(OUT)/again

check:
	./test/list.sh
	./test/sources.sh
	./test/plan.sh

test-disk:
	./test/make-disk.sh $(TEST_DISK)

test: test-disk
	./test/run.sh $(OUT)/macos $(TEST_DISK)

# Every shared library an engine the daemon fetches needs is in the system (ADR-0502). It fetches each
# engine from its maker, for this machine's architecture, and keeps none of it.
test-engines:
	cd ../../bot && GARAM_LINUX_SYSTEM=$(abspath $(OUT)/windows/system.tar.zst) \
		go test -count=1 -run TestTheSystemHoldsWhatTheEnginesNeed ./internal/engines

test-boot:
	GARAM_TEST_BOOT_ONLY=1 ./test/make-disk.sh $(OUT)/boot-disk.img
	GARAM_KEY=$$(od -A n -t x1 -v -N 64 /dev/urandom | tr -d ' \n') \
		GARAM_VM_ACCEL=tcg ./test/boot.sh pass $(OUT)/macos $(OUT)/boot-disk.img
