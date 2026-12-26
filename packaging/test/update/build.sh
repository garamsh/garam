#!/bin/sh
# Builds what run.sh installs, from this tree, into
# $UPDATE_TEST_DIR/dist (packaging/test/update/out/dist): six versions,
# signed by a key of this test alone, and the program that gives a bot
# an API key.
#
#   v1  the package a scene starts with
#   v2  the same garam, and the same egress gateway
#   v3  another egress gateway
#   v4  a newer system part, so the app installs its package
#   v5  a migration of the app's data that fails
#   v6  a newer protocol of a bot's runner
#
# Each is there as the app's own archive and as the package of each
# format. Each fails where ~/fault in the VM says so (faults/).
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
work=${UPDATE_TEST_DIR:-$here/out}
mkdir -p "$work"
work=$(cd "$work" && pwd)
dist=$work/dist
rm -rf "$dist" "$work/build"
mkdir -p "$dist" "$work/build"
nfpm=${NFPM:-go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0}
cd "$root"
out=packaging/out
programs=$out/files/usr/lib/garam

# The key is shaped like the release's: a primary that certifies and a
# subkey that signs. The keyring stays short of a socket path's limit.
GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'rm -rf "$GNUPGHOME"' EXIT INT TERM
key() {
	gpg --batch --quiet --gen-key <<EOF
%no-protection
Key-Type: eddsa
Key-Curve: ed25519
Key-Usage: cert
Subkey-Type: eddsa
Subkey-Curve: ed25519
Subkey-Usage: sign
Name-Real: update test
Name-Email: $1@test.invalid
Expire-Date: 0
%commit
EOF
	gpg --armor --export-secret-subkeys "$1@test.invalid" >"$work/build/$1.sec.asc"
	gpg --armor --export "$1@test.invalid" >"$work/build/$1.pub.asc"
}
key release
key stranger
PACKAGES_PUBLIC_KEY_FILE=$work/build/release.pub.asc
export PACKAGES_PUBLIC_KEY_FILE
sed "s|packaging/packages-key.asc|$PACKAGES_PUBLIC_KEY_FILE|" packaging/nfpm.yaml >"$work/build/nfpm.yaml"
grep -q "$PACKAGES_PUBLIC_KEY_FILE" "$work/build/nfpm.yaml"

# The files that the test adds to the two programs as they are built.
add() {
	mkdir -p "$work/build/$1"
	cp "$here/faults/fault.go.txt" "$work/build/$1/fault.go"
	printf 'package main\n\n%s\n\nfunc faultVersion() string { return %s }\n' "$3" "$4" >"$work/build/$1/version.go"
	cat >"$work/build/$1.json" <<EOF
{"Replace": {
	"$root/$2/cmd/$1/zz_fault.go": "$work/build/$1/fault.go",
	"$root/$2/cmd/$1/zz_version.go": "$work/build/$1/version.go"
}}
EOF
}
add garam-bot bot '' version
add garam-desktop garam-desktop 'import "github.com/garamsh/garam/garam-desktop/internal/app"' app.Version

daemon() {
	(cd bot && CGO_ENABLED=0 go build -overlay "$work/build/garam-bot.json" -buildvcs=false -trimpath \
		-ldflags="-s -w -X main.version=$1" -o "$root/$programs/garam-bot" ./cmd/garam-bot)
}
app() {
	(cd garam-desktop && go build -overlay "$work/build/garam-desktop.json" -tags production -buildvcs=false -trimpath \
		-ldflags="-s -w -X github.com/garamsh/garam/garam-desktop/internal/app.Version=$1" -o "$root/$programs/garam-desktop" ./cmd/garam-desktop)
}

# release <version>: the archive and the packages of what is built.
release() {
	rm -rf "$out/update/programs"
	mkdir -p "$out/update/programs" "$dist/$1"
	cp "$programs"/* "$out/update/programs/"
	tooling/update-bundle.sh make "$1" 2026-12-26T00:00:00Z "$out/update/facts.json" "$out/update/programs" "$dist/$1"
	cp "$dist/$1/update.json" "$out/dist/update.json"
	for package in "deb garam_$1_amd64.deb" "rpm garam-$1.x86_64.rpm" "archlinux garam-$1-x86_64.pkg.tar.zst"; do
		VERSION=$1 PACKAGES_SIGNING_KEY_FILE='' $nfpm package --config "$work/build/nfpm.yaml" \
			--packager "${package%% *}" --target "$dist/$1/${package#* }" >/dev/null
	done
	PACKAGES_SIGNING_KEY_FILE=$work/build/release.sec.asc tooling/update-bundle.sh sign "$dist/$1"
}

make update-files VERSION=9.0.1
for n in 1 2; do
	daemon "9.0.$n"
	app "9.0.$n"
	release "9.0.$n"
done

# Another build of the same gateway is another program.
daemon 9.0.3
app 9.0.3
(cd garam-desktop && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$root/$programs/sluice" github.com/garamsh/sluice/cmd/sluice)
release 9.0.3

daemon 9.0.4
app 9.0.4
part=$(sed -n 's/.*"systemPart": *\([0-9]*\).*/\1/p' packaging/release.json)
cp "$out/update/facts.json" "$work/build/facts.json"
sed "s/\"systemPart\": *$part/\"systemPart\": $((part + 1))/" "$work/build/facts.json" >"$out/update/facts.json"
if cmp -s "$out/update/facts.json" "$work/build/facts.json"; then
	echo 'update-test: the system part has no number to raise' >&2
	exit 1
fi
echo '# The unit of v4 is another.' >>"$out/garam-bot/garam-bots.slice"
release 9.0.4

# The number is above every migration's there is.
cat >"$work/build/broken.sql" <<'EOF'
INSERT INTO a_table_of_no_garam VALUES (1);
EOF
sed "s|{\"Replace\": {|&\n\t\"$root/garam-desktop/internal/store/migrations/9999_broken.sql\": \"$work/build/broken.sql\",|" \
	"$work/build/garam-desktop.json" >"$work/build/broken.json"
cp "$work/build/garam-desktop.json" "$work/build/app-of-all.json"
cp "$work/build/broken.json" "$work/build/garam-desktop.json"
daemon 9.0.5
app 9.0.5
(cd garam-desktop && go run -overlay "$work/build/garam-desktop.json" ./cmd/release-facts) >"$out/update/app.json"
node tooling/update-manifest.mjs facts "$out/update/bot.json" "$out/update/app.json" packaging/release.json >"$out/update/facts.json"
release 9.0.5

sed 's/^const RunnerProtocol = .*/const RunnerProtocol = OldestRunnerProtocol + 1/' bot/pkg/hostworkspace/runner.go >"$work/build/runner.go"
sed "s|{\"Replace\": {|&\n\t\"$root/bot/pkg/hostworkspace/runner.go\": \"$work/build/runner.go\",|" \
	"$work/build/garam-bot.json" >"$work/build/newer.json"
cp "$work/build/newer.json" "$work/build/garam-bot.json"
cp "$work/build/app-of-all.json" "$work/build/garam-desktop.json"
daemon 9.0.6
app 9.0.6
(cd bot && go run -overlay "$work/build/garam-bot.json" ./cmd/release-facts) >"$out/update/bot.json"
(cd garam-desktop && go run ./cmd/release-facts) >"$out/update/app.json"
node tooling/update-manifest.mjs facts "$out/update/bot.json" "$out/update/app.json" packaging/release.json >"$out/update/facts.json"
release 9.0.6

mkdir "$work/build/garam-seed"
cp "$here/faults/seed.go.txt" "$work/build/garam-seed/seed.go"
cat >"$work/build/garam-seed.json" <<EOF
{"Replace": {"$root/garam-desktop/cmd/garam-desktop/zz_seed.go": "$work/build/garam-seed/seed.go"}}
EOF
(cd garam-desktop && go build -overlay "$work/build/garam-seed.json" -tags production -buildvcs=false -trimpath -ldflags='-s -w' \
	-o "$dist/garam-seed" ./cmd/garam-desktop)

# What a bot whose class is container runs in: the adapter and the
# engine's stand-in, and the helper that hands files over.
images=$work/build/images
mkdir "$images"
cp "$programs/claude-adapter" "$here/guest/claude" "$images/"
(cd bot && CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$images/workspacefile" ./cmd/workspacefile)
base=$(sed -n 's/^FROM \(debian:13-slim@[^ ]*\).*/\1/p' bot/build/workspace.Dockerfile)
cat >"$images/Dockerfile" <<EOF
FROM scratch AS helper
COPY workspacefile /workspacefile
USER 65532:65532
ENTRYPOINT ["/workspacefile"]
FROM $base AS engine
RUN apt-get update && apt-get install --yes --no-install-recommends git
COPY claude-adapter claude /usr/local/bin/
RUN mkdir -p /run/garam-bot && chown 65532:65532 /run/garam-bot && chmod 0700 /run/garam-bot
USER 65532:65532
EXPOSE 7700
ENTRYPOINT ["/usr/local/bin/claude-adapter"]
EOF
for image in helper engine; do
	docker build --quiet --target "$image" -t "garam-update-test-$image:test" "$images" >/dev/null
done
docker save -o "$dist/images.tar" garam-update-test-helper:test garam-update-test-engine:test
docker image rm garam-update-test-helper:test garam-update-test-engine:test >/dev/null

# The release that people have, as it was published.
before=0.1.4
at=https://dl.garam.sh/garam
curl -fsS "$at/index.json" >"$work/build/index.json"
mkdir "$dist/$before"
for file in "garam_${before}_amd64.deb" "garam-$before.x86_64.rpm" "garam-$before-x86_64.pkg.tar.zst"; do
	curl -fsS -o "$dist/$before/$file" "$at/$before/$file"
	sum=$(sha256sum "$dist/$before/$file")
	grep -q "\"sha256\": \"${sum%% *}\"" "$work/build/index.json" || {
		echo "update-test: $file is not what garam.sh lists" >&2
		exit 1
	}
done

cp "$work/build/release.pub.asc" "$work/build/stranger.pub.asc" "$work/build/stranger.sec.asc" "$dist/"
for n in 1 2 3 4 5 6; do
	echo "v$n=9.0.$n"
done >"$dist/versions"
echo "before=$before" >>"$dist/versions"
echo "update-test: built into $dist"
