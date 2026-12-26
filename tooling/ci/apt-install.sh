#!/bin/sh
# Installs apt packages on a runner, giving each download a time limit.
# A mirror that trickles has held one install for over 15 minutes, which
# apt's own timeouts do not end while bytes still arrive. The first try
# is cut off soon, as a download that works takes a fraction of it, and
# each later one asks another mirror. A download cut off resumes from
# what it had; the install after it runs unbounded, as stopping dpkg part
# way would leave the system broken.
#
# A hosted runner lists its mirrors in /etc/apt/apt-mirrors.txt, one a
# line in the order apt takes them, and apt moves on from one that
# errors but not from one that trickles. A retry takes the first line
# away, and the file is put back on exit. A machine without the file
# retries the mirrors its sources name.
#
# Usage: tooling/ci/apt-install.sh <package>...
set -eu

test $# -gt 0 || { echo 'apt-install: name a package' >&2; exit 2; }
limit=${APT_FIRST_LIMIT:-90}
later=${APT_DOWNLOAD_LIMIT:-240}
mirrors=${APT_MIRRORS:-/etc/apt/apt-mirrors.txt}
saved=''

restore() {
	test -z "$saved" || { sudo cp "$saved" "$mirrors"; rm -f "$saved"; }
}
trap restore EXIT
trap 'exit 1' INT TERM

# next_mirror drops the mirror apt asks first, while another is left.
next_mirror() {
	test -f "$mirrors" && test "$(grep -c . "$mirrors")" -gt 1 || return 0
	test -n "$saved" || { saved=$(mktemp) && cp "$mirrors" "$saved"; }
	sudo sed -i 1d "$mirrors"
	echo "apt-install: asking $(sed -n '1s/[[:space:]].*//p' "$mirrors") next" >&2
}

bounded() {
	sudo timeout "$limit" apt-get -o Acquire::Retries=3 -o Acquire::http::Timeout=30 "$@"
}

for try in 1 2 3; do
	if bounded update -qq && bounded install -y -qq --download-only "$@"; then
		break
	fi
	test "$try" -lt 3 || { echo "apt-install: no download finished in 3 tries, the last of ${limit}s" >&2; exit 1; }
	echo "apt-install: try $try did not finish in ${limit}s, trying again" >&2
	next_mirror
	limit=$later
done
sudo apt-get install -y -qq "$@"
