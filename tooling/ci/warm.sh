#!/bin/sh
# Fills the Go and pnpm caches with what a pull request's jobs compile
# and download (ADR-0392). The checks themselves are ci.yml's and
# bot-ci.yml's: here each runs only for what it leaves in the caches, so
# a failure is reported and the rest still runs.
#
# Usage: tooling/ci/warm.sh root|bot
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
# and runs no test.
compile() {
	run env -C "$1" go vet ./...
	run env -C "$1" go test -count=1 -run '^$' ./...
}

case ${1:-} in
root)
	run make ci
	run make -C garam-desktop package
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
*)
	echo "warm: usage: tooling/ci/warm.sh root|bot" >&2
	exit 2
	;;
esac
exit "$failed"
