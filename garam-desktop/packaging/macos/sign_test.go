package macos_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The SHA-256 of the certificate the fake codesign extracts, written as
// a person copies a fingerprint.
const certificate = "FC:3C:8E:63:B5:13:12:5A:BC:BC:52:7C:9B:18:C1:A1:DA:D7:6F:87:D0:3B:12:76:09:A8:96:03:D5:D0:C5:C1"

// Each fake records how it was called and does the least its caller reads.
var fakes = map[string]string{
	"security": `case $1 in
create-keychain) for a; do k=$a; done; : >"$k" ;;
delete-keychain) rm "$2" ;;
find-identity) echo '  1) ABCDEF "Developer ID Application: Example Holder (TEAM123456)"' ;;
esac`,
	"codesign": `case "$*" in
*--extract-certificates=*) for a; do case $a in --extract-certificates=*) printf CERT >"${a#*=}0" ;; esac; done ;;
*"--entitlements - --xml"*) cat "${SIGNED_ENTITLEMENTS}" ;;
*--verify*) exit "${VERIFY_STATUS:-0}" ;;
esac`,
	// Plists without a key are written alike, as plutil writes them.
	"plutil":  `if grep -q "<key>" "$5"; then cp "$5" "$4"; else echo empty >"$4"; fi`,
	"uuidgen": `echo 00000000`,
	"hdiutil": `case $1 in
create) for a; do d=$a; done; echo image >"$d" ;;
attach) cp -R "$MOUNTED" "$5/garam.app" ;;
detach) rm -rf "$2/garam.app" ;;
esac`,
	"xcrun": `case "$*" in
"stapler staple "*) n=$(cat "$TRIES" 2>/dev/null || echo 0); echo $((n+1)) >"$TRIES"; test "$n" -ge "${NO_TICKET:-0}" ;;
esac`,
	"spctl": `case $1 in
--status) echo "${ASSESSMENTS:-assessments enabled}" ;;
*) echo "source=${SOURCE:-Notarized Developer ID}" >&2
	echo "origin=Developer ID Application: Example Holder (TEAM123456)" >&2
	exit "${SPCTL_STATUS:-0}" ;;
esac`,
}

type run struct {
	t                *testing.T
	root, app, calls string
	env              map[string]string
}

func setUp(t *testing.T) *run {
	t.Helper()
	root := t.TempDir()
	r := &run{t: t, root: root, app: filepath.Join(root, "garam.app"), calls: filepath.Join(root, "calls")}
	for _, name := range []string{"Contents/Info.plist", "Contents/MacOS/garam-desktop", "Contents/Resources/garam.icns"} {
		r.write(filepath.Join(r.app, name), "x", 0o644)
	}
	require.NoError(t, os.CopyFS(filepath.Join(r.app, "Contents", "Resources", "licenses"), os.DirFS(filepath.Join("..", "licenses"))))
	for name, body := range fakes {
		r.write(filepath.Join(root, "bin", name), "#!/bin/sh\necho \""+name+" $*\" >>\"$CALLS\"\n"+body+"\n", 0o755)
	}
	require.NoError(t, os.Mkdir(filepath.Join(root, "temp"), 0o700))
	entitlements, err := filepath.Abs("entitlements.plist")
	require.NoError(t, err)
	r.env = map[string]string{
		"PATH": filepath.Join(root, "bin") + ":" + os.Getenv("PATH"), "CALLS": r.calls,
		"RUNNER_TEMP": filepath.Join(root, "temp"), "SIGNED_ENTITLEMENTS": entitlements,
		"TRIES": filepath.Join(root, "tries"), "MOUNTED": r.app, "GARAM_STAPLE_PAUSE": "0",
		"GARAM_MAC_SIGNING_P12_BASE64": "eA==", "GARAM_MAC_SIGNING_P12_PASSWORD": "pw",
		"GARAM_MAC_SIGNING_FINGERPRINT": certificate,
	}
	return r
}

func (r *run) write(path, content string, mode os.FileMode) {
	r.t.Helper()
	require.NoError(r.t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(r.t, os.WriteFile(path, []byte(content), mode))
}

func (r *run) script(name string, args ...string) (string, error) {
	r.t.Helper()
	command := exec.Command("sh", append([]string{name}, args...)...)
	for k, v := range r.env {
		command.Env = append(command.Env, k+"="+v)
	}
	out, err := command.CombinedOutput()
	return string(out), err
}

func (r *run) sign() (string, error) {
	return r.script("sign.sh", r.app, filepath.Join(r.root, "garam.dmg"))
}

func (r *run) called() string {
	data, _ := os.ReadFile(r.calls)
	return string(data)
}

// left is what the script left in the runner's temporary folder.
func (r *run) left() []os.DirEntry {
	entries, err := os.ReadDir(filepath.Join(r.root, "temp"))
	require.NoError(r.t, err)
	return entries
}

func TestSign_SignsInsideOutAndLeavesNoKey(t *testing.T) {
	r := setUp(t)

	out, err := r.sign()

	require.NoError(t, err, out)
	var signed []string
	for line := range strings.Lines(r.called()) {
		if strings.HasPrefix(line, "codesign --force") {
			fields := strings.Fields(line)
			signed = append(signed, strings.TrimPrefix(fields[len(fields)-1], r.root+"/"))
			assert.Contains(t, line, "--timestamp")
			assert.NotContains(t, line, "--deep")
		}
	}
	assert.Equal(t, []string{"garam.app/Contents/MacOS/garam-desktop", "garam.app", "garam.dmg"}, signed)
	assert.Contains(t, out, "::add-mask::Developer ID Application: Example Holder (TEAM123456)")
	assert.Contains(t, out, "::add-mask::TEAM123456\n")
	assert.Contains(t, out, "::add-mask::ABCDEF\n")
	assert.Contains(t, r.called(), "security delete-keychain")
	assert.Empty(t, r.left())
}

func TestSign_ReadsNoEntitlementsAsAnEmptySet(t *testing.T) {
	r := setUp(t)
	none := filepath.Join(r.root, "none")
	r.write(none, "", 0o644)
	r.env["SIGNED_ENTITLEMENTS"] = none

	out, err := r.sign()

	require.NoError(t, err, out)
}

func TestSign_Refuses(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*run)
		says   string
	}{
		"a missing secret":       {func(r *run) { delete(r.env, "GARAM_MAC_SIGNING_P12_PASSWORD") }, "missing GARAM_MAC_SIGNING_P12_PASSWORD"},
		"another program inside": {func(r *run) { r.write(filepath.Join(r.app, "Contents/MacOS/claude"), "x", 0o755) }, "not garam's"},
		"a link inside": {func(r *run) {
			require.NoError(r.t, os.Symlink("/bin/sh", filepath.Join(r.app, "Contents/Resources/sh")))
		}, "holds a link"},
		"a signature that does not verify": {func(r *run) { r.env["VERIFY_STATUS"] = "1" }, "does not verify"},
		"another entitlement": {func(r *run) {
			other := filepath.Join(r.root, "other.plist")
			r.write(other, "<plist><key>com.apple.security.get-task-allow</key></plist>", 0o644)
			r.env["SIGNED_ENTITLEMENTS"] = other
		}, "entitlements are not"},
		"another certificate": {func(r *run) { r.env["GARAM_MAC_SIGNING_FINGERPRINT"] = "00" }, "another certificate"},
	} {
		t.Run(name, func(t *testing.T) {
			r := setUp(t)
			c.change(r)

			out, err := r.sign()

			require.Error(t, err, out)
			assert.Contains(t, out, c.says)
			assert.NoFileExists(t, filepath.Join(r.root, "garam.dmg"))
			assert.Empty(t, r.left())
		})
	}
}

func TestStaple_WaitsForTheTicketAndAsksGatekeeper(t *testing.T) {
	r := setUp(t)
	r.env["NO_TICKET"] = "2"

	out, err := r.script("staple.sh", filepath.Join(r.root, "garam.dmg"))

	require.NoError(t, err, out)
	assert.Equal(t, 3, strings.Count(r.called(), "xcrun stapler staple"))
	assert.Contains(t, r.called(), "xcrun stapler validate")
	assert.Equal(t, 2, strings.Count(r.called(), "spctl -a"))
	assert.NotContains(t, out, "Example Holder")
	assert.Empty(t, r.left())
}

func TestStaple_Refuses(t *testing.T) {
	for name, c := range map[string]struct {
		env  map[string]string
		says string
	}{
		"no ticket in time":        {map[string]string{"NO_TICKET": "9", "GARAM_STAPLE_TRIES": "2"}, "not notarized in time"},
		"what Gatekeeper does":     {map[string]string{"SPCTL_STATUS": "3"}, "Gatekeeper refuses"},
		"a Gatekeeper that is off": {map[string]string{"ASSESSMENTS": "assessments disabled"}, "Gatekeeper is off"},
		"what is not notarized":    {map[string]string{"SOURCE": "Developer ID"}, "as notarized"},
	} {
		t.Run(name, func(t *testing.T) {
			r := setUp(t)
			for k, v := range c.env {
				r.env[k] = v
			}

			out, err := r.script("staple.sh", filepath.Join(r.root, "garam.dmg"))

			require.Error(t, err, out)
			assert.Contains(t, out, c.says)
			assert.NotContains(t, out, "Example Holder")
			assert.Empty(t, r.left())
		})
	}
}

func TestBuild_RefusesAVersionThatCarriesMoreThanNumbers(t *testing.T) {
	for _, version := range []string{"1.0.0\n-X main.x=y", "1.0.0 -s", "v1.0.0"} {
		command := exec.Command("sh", "../../../tooling/ci/desktop-os.sh")
		command.Env = append(os.Environ(), "VERSION="+version)

		out, err := command.CombinedOutput()

		require.Error(t, err, version)
		assert.Contains(t, string(out), "VERSION holds more than digits and dots", version)
	}
}
