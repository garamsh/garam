#!/bin/sh
# Stops where one of the named variables is empty, naming every such one
# and no value.
set -eu
missing=
value=
for name in "$@"; do
	eval "value=\${$name:-}"
	test -n "$value" || missing="$missing $name"
done
if test -n "$missing"; then
	echo "missing:$missing" >&2
	exit 1
fi
