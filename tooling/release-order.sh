# Which releases the package repositories list and which of them is the
# newest (ADR-0443). Sourced by tooling/repo-publish.sh, which sets
# LC_ALL=C, and by tooling/release-order-test.sh; it runs nothing of its
# own.
# shellcheck shell=sh

# offered_versions <versions-file>: the versions of the file, one a
# line, without a pre-release above the highest release among them. A
# system upgrade takes the highest version listed. A tilde sorts before
# what it follows, and sort -V compares the numbers as numbers.
offered_versions() {
	highest=$(grep -v -e - "$1" | sort -V | tail -n 1) || highest=
	if test -z "$highest"; then
		cat "$1"
		return
	fi
	while read -r v; do
		tilde=$(printf '%s' "$v" | sed 's/-/~/')
		if test "$tilde" = "$v" ||
			test "$(printf '%s\n' "$tilde" "$highest" | sort -V | tail -n 1)" = "$highest"; then
			echo "$v"
		fi
	done <"$1"
}

# newest_version <versions-file>...: the highest version the files name,
# -dev and -rc coming before their release.
newest_version() {
	cat "$@" | sed 's/-/~/' | sort -V | tail -n 1 | sed 's/~/-/'
}
