#!/bin/sh
# Fills the pipeline's caches with what a pull request's jobs compile
# and download (ADR-0392). The checks themselves are ci.yml's and
# bot-ci.yml's: here each runs only for what it leaves in the caches, so
# a failure is reported and the rest still runs.
#
# Usage: tooling/ci/warm.sh root|bot|mobile
set -u

failed=0
run() {
	echo "warm: $*"
	"$@" || {
		echo "warm: failed, going on: $*" >&2
		failed=1
	}
}

# compile <folder>: vets and builds every package and test of a module
# and runs no test. `-exec true` also skips TestMain, which -run does
# not, and some start a control plane this job does not install.
compile() {
	run env -C "$1" go vet ./...
	run env -C "$1" go test -exec true ./...
}

# The modules of tooling/ci/modules that fill one of the caches saved
# here: those holding a go.mod or a package.json. Another, built with a
# toolchain of its own, has its checks in ci.yml alone and would fail
# this job for a tool it has no use for.
cached_modules() {
	sed -e 's/#.*//' tooling/ci/modules | awk 'NF {print $1}' | while read -r m; do
		if test -f "$m/go.mod" || test -f "$m/package.json"; then printf '%s ' "$m"; fi
	done
}

case ${1:-} in
root)
	modules=$(cached_modules)
	test -n "$modules" || {
		echo 'warm: tooling/ci/modules lists no module holding a go.mod or a package.json' >&2
		exit 1
	}
	run make ci MODULES="${modules% }"
	run make package
	;;
bot)
	run make -C bot lint
	compile bot
	compile bot/api
	run make -C bot/operator lint
	compile bot/operator
	run env -C bot/operator go vet -tags=e2e ./test/e2e/
	;;
mobile)
	# Every Android build mobile-android makes, and none of what it runs
	# on an emulator: each asks Gradle for files of its own.
	run make -C garam-mobile check-android
	run make -C garam-mobile/remote build-check-android
	run make -C garam-mobile build-keys-android
	;;
*)
	echo "warm: usage: tooling/ci/warm.sh root|bot|mobile" >&2
	exit 2
	;;
esac
exit "$failed"
