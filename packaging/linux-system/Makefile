# The entry points of garam's Linux (docs/convention/ci.md §One entry point per task). They run on
# Ubuntu; `build` needs root, mmdebstrap, squashfs-tools, cryptsetup-bin, cpio and zstd, and `test`
# needs Go, KVM and QEMU.
OUT ?= out
TEST_DISK ?= $(OUT)/test-disk.img

.PHONY: build reproducible test-disk test

build:
	sudo ./build.sh $(OUT)
	sudo chown -R "$$(id -u):$$(id -g)" $(OUT)

# The same inputs make the same files: a second build, compared with the one in OUT.
reproducible:
	sudo ./build.sh $(OUT)/again
	cd $(OUT) && sha256sum macos/* windows/* >sums && cd again && sha256sum -c ../sums
	sudo rm -rf $(OUT)/again

test-disk:
	./test/make-disk.sh $(TEST_DISK)

test: test-disk
	./test/run.sh $(OUT)/macos $(TEST_DISK)
