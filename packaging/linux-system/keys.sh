#!/bin/sh
# Writes into <folder> the keys apt trusts for the base, and prints them
# as the value of apt's signed-by (ADR-0511 decision 3):
#
#   keys.sh <folder>
#
# Each is Debian's published key of keys/, taken only where its file
# holds the one key whose fingerprint is written here and keys/ holds no
# other file. The keyring of this machine is not used.
set -eu
LC_ALL=C
export LC_ALL

test $# = 1 || { echo "usage: keys.sh <folder>" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
# https://ftp-master.debian.org/keys.html
pinned='debian-13-archive.asc 04B54C3CDCA79751B16BC6B5225629DF75B188BD
debian-13-security.asc 5E04A1E3223A19A20706E20F9904613D4CCE68C6'

held=$(cd "$here/keys" && ls -A)
named=$(echo "$pinned" | cut -d ' ' -f 1)
test "$held" = "$named" || { echo "keys.sh: keys/ does not hold the pinned keys alone" >&2; exit 1; }

home=$(mktemp -d)
trap 'rm -rf "$home"' EXIT INT TERM
mkdir -p "$1"
to=$(cd "$1" && pwd)
echo "$pinned" | while read -r file fingerprint; do
	# The fingerprint of each primary key the file holds.
	found=$(gpg --homedir "$home" --batch --with-colons --show-keys "$here/keys/$file" |
		awk -F : '$1 == "pub" { primary = 1 } $1 == "fpr" && primary { print $10; primary = 0 }')
	test "$found" = "$fingerprint" || { echo "keys.sh: $file is not the key $fingerprint" >&2; exit 1; }
	install -m 644 "$here/keys/$file" "$to/$file"
done
list=
for file in $named; do
	list="${list:+$list,}$to/$file"
done
echo "$list"
