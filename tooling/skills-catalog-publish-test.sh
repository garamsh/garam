#!/bin/sh
# Checks tooling/skills-catalog-publish.sh against a stand-in curl and a
# stand-in S3 client on the PATH: where it sends the list and with what
# lifetime, and that a public address answering another list fails it.
set -eu

script=$(pwd)/tooling/skills-catalog-publish.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
mkdir "$work/bin"

# The stand-in curl answers 200 with the file $work/served.
cat >"$work/bin/curl" <<'STUB'
#!/bin/sh
out=
while [ $# -gt 0 ]; do
	case $1 in
	--output) out=$2; shift ;;
	esac
	shift
done
cp "$STUB_DIR/served" "$out"
printf 200
STUB
cat >"$work/bin/aws" <<'STUB'
#!/bin/sh
echo "$*" >>"$STUB_DIR/aws.log"
echo "${AWS_MAX_ATTEMPTS:-}" >>"$STUB_DIR/attempts.log"
STUB
cat >"$work/bin/sleep" <<'STUB'
#!/bin/sh
echo "$1" >>"$STUB_DIR/sleep.log"
STUB
chmod +x "$work/bin/curl" "$work/bin/aws" "$work/bin/sleep"
printf '{"format":1,"items":[]}' >"$work/catalog.json"

run() {
	rm -f "$work/aws.log" "$work/sleep.log"
	status=0
	PATH=$work/bin:$PATH STUB_DIR=$work RELEASES_ENDPOINT=https://store.invalid \
		RELEASES_BUCKET=bucket RELEASES_PUBLIC=https://public.invalid \
		AWS_ACCESS_KEY_ID=id AWS_SECRET_ACCESS_KEY=key CLOUDFLARE_PURGE_TOKEN= \
		"$script" "$work/catalog.json" >"$work/out" 2>&1 || status=$?
}
cases=0
failed=0
fail() {
	echo "skills-catalog-publish-test: $1" >&2
	failed=$((failed + 1))
}

cases=$((cases + 1))
cp "$work/catalog.json" "$work/served"
run
test "$status" -eq 0 || fail "the published list read back, yet it failed: $(cat "$work/out")"
grep -qF "s3://bucket/garam/skills/v1/catalog.json --content-type application/json --cache-control public, max-age=300" "$work/aws.log" ||
	fail "the list was not sent where apps read it: $(cat "$work/aws.log")"
grep -qx 'configure set default.s3.max_concurrent_requests 4' "$work/aws.log" || fail "the concurrency was not set"
grep -qx 10 "$work/attempts.log" || fail "the upload was not tried ten times"

cases=$((cases + 1))
printf '{"format":1,"items":[1]}' >"$work/served"
run
test "$status" -ne 0 || fail 'another list is answered, yet it passed'
test "$(wc -l <"$work/sleep.log")" -eq 24 || fail 'it gave up before the lifetime of a cached list was over'

test "$failed" -eq 0 || exit 1
echo "skills-catalog-publish-test: $cases cases passed"
