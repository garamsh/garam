#!/bin/sh
# Installs apt packages on a runner, giving each download a time limit.
# A mirror that trickles has held one install for over 15 minutes, which
# apt's own timeouts do not end while bytes still arrive. A download cut
# off resumes from what it had; the install after it runs unbounded, as
# stopping dpkg part way would leave the system broken.
#
# Usage: tooling/ci/apt-install.sh <package>...
set -eu

test $# -gt 0 || { echo 'apt-install: name a package' >&2; exit 2; }
limit=${APT_DOWNLOAD_LIMIT:-240}

bounded() {
	sudo timeout "$limit" apt-get -o Acquire::Retries=3 -o Acquire::http::Timeout=30 "$@"
}

for try in 1 2 3; do
	if bounded update -qq && bounded install -y -qq --download-only "$@"; then
		break
	fi
	test "$try" -lt 3 || { echo "apt-install: no download finished in 3 tries of ${limit}s" >&2; exit 1; }
	echo "apt-install: try $try did not finish, trying again" >&2
done
sudo apt-get install -y -qq "$@"
