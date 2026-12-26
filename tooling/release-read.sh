# shellcheck shell=sh
# Sourced by the release scripts, which ask the release storage's public
# address what it already holds.

# read_public <file> <url> [curl options]: asks for <url>, writes the body
# to <file> and leaves the HTTP status in $status. A server error, a 429
# and a transfer that did not complete are asked again after 1, 2, 4 and
# 8 seconds, each time into a new file. Any other status is the answer at
# once. After the last try $status is what it got, `nothing` where no
# answer was complete, for the caller to refuse.
read_public() {
	read_file=$1
	read_url=$2
	shift 2
	for read_wait in 1 2 4 8 ''; do
		test "$read_file" = /dev/null || rm -f "$read_file"
		if status=$(curl --silent --show-error --connect-timeout 5 --speed-limit 1 --speed-time 5 \
			--output "$read_file" --write-out '%{http_code}' "$@" "$read_url"); then
			case $status in
			429 | 5??) ;;
			*) return 0 ;;
			esac
		else
			status=nothing
		fi
		test -n "$read_wait" || return 0
		echo "$read_url answered $status, asking again in ${read_wait}s" >&2
		sleep "$read_wait"
	done
}
