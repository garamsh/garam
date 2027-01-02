package macos_test

import (
	"encoding/base64"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The SHA-256 of the certificate the fake codesign extracts, written as
// a person copies a fingerprint.
const certificate = "FC:3C:8E:63:B5:13:12:5A:BC:BC:52:7C:9B:18:C1:A1:DA:D7:6F:87:D0:3B:12:76:09:A8:96:03:D5:D0:C5:C1"

// Each fake records how it was called and does the least its caller reads.
var fakes = map[string]string{
	"security": `case $1 in
cms) cp "$4" "$6" ;;
create-keychain) for a; do k=$a; done; : >"$k" ;;
delete-keychain) rm "$2" ;;
import) ls -l "$2" >"$IMPORTED" ;;
find-identity) echo "  1) ABCDEF \"Developer ID Application: Example Holder (${TEAM:-TEAM123456})\"" ;;
esac`,
	"codesign": `case "$*" in
"--force "*) for a; do last=$a; done
	if test -d "$last"; then mkdir -p "$last/Contents/_CodeSignature"; echo x >"$last/Contents/_CodeSignature/CodeResources"; fi ;;
"-d --verbose=2 "*) echo "CodeDirectory v=20500 size=1 flags=${FLAGS:-0x10000(runtime)} hashes=1" >&2
	echo "Authority=Developer ID Application: Example Holder (TEAM123456)" >&2 ;;
*--extract-certificates=*) for a; do case $a in --extract-certificates=*) printf '%s' "${EXTRACTED:-CERT}" >"${a#*=}0" ;; esac; done ;;
*"--entitlements - --xml"*) for a; do last=$a; done
	case $last in *garam-linux-holder.app) cat "${SIGNED_HOLDER}" ;; *) cat "${SIGNED_APP}" ;; esac ;;
*--verify*) exit "${VERIFY_STATUS:-0}" ;;
esac`,
	// A fake profile says a value to a line, after its key path.
	"plutil": `case $1 in
-extract) v=$(k="$2=" awk 'index($0, ENVIRON["k"]) == 1 { print substr($0, length(ENVIRON["k"]) + 1); found = 1 } END { exit !found }' "$6") || exit 1
	printf '%s\n' "$v" ;;
*) cp "$5" "$4" ;;
esac`,
	"uuidgen": `echo 00000000`,
	"hdiutil": `case $1 in
create) for a; do d=$a; done; echo image >"$d"
	while test "$1" != -srcfolder; do shift; done
	find "$2" ! -type l \( ! -perm -044 -o -type d ! -perm -011 \) >"$UNREADABLE" ;;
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

const holder = "Contents/Library/LoginItems/garam-linux-holder.app"

// profile is a fake one of the bundle ID id, which says what says has in
// place of its own.
func profile(id string, says map[string]string) string {
	of := map[string]string{
		`Entitlements.com\.apple\.application-identifier`: "TEAM123456." + id,
		"Entitlements.keychain-access-groups":             "1",
		"Entitlements.keychain-access-groups.0":           "TEAM123456.*",
		"DeveloperCertificates":                           "1",
		// What the fake codesign extracts of the certificate.
		"DeveloperCertificates.0": base64.StdEncoding.EncodeToString([]byte("CERT")),
		"ProvisionsAllDevices":    "true",
		"ExpirationDate":          "2099-01-01T00:00:00Z",
	}
	maps.Copy(of, says)
	var lines strings.Builder
	for k, v := range of {
		lines.WriteString(k + "=" + v + "\n")
	}
	return base64.StdEncoding.EncodeToString([]byte(lines.String()))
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
	for _, name := range []string{"Contents/Info.plist", "Contents/MacOS/garam-desktop", "Contents/Resources/garam.icns", holder + "/Contents/Info.plist", holder + "/Contents/MacOS/garam-linux-holder"} {
		r.write(filepath.Join(r.app, name), "x", 0o644)
	}
	r.write(filepath.Join(r.app, "Contents/Info.plist"), "CFBundleIdentifier=sh.garam.desktop\n", 0o644)
	r.write(filepath.Join(r.app, holder, "Contents/Info.plist"), "CFBundleIdentifier=sh.garam.desktop.linux\n", 0o644)
	require.NoError(t, os.CopyFS(filepath.Join(r.app, "Contents", "Resources", "licenses"), os.DirFS(filepath.Join("..", "licenses"))))
	for name, body := range fakes {
		r.write(filepath.Join(root, "bin", name), "#!/bin/sh\necho \""+name+" $*\" >>\"$CALLS\"\n"+body+"\n", 0o755)
	}
	require.NoError(t, os.Mkdir(filepath.Join(root, "temp"), 0o700))
	signed := map[string]string{}
	for name, template := range map[string]string{"SIGNED_APP": "entitlements.plist", "SIGNED_HOLDER": "linux-holder/entitlements.plist"} {
		content, err := os.ReadFile(template) //nolint:gosec // the repository's own
		require.NoError(t, err)
		signed[name] = filepath.Join(root, name)
		r.write(signed[name], strings.ReplaceAll(string(content), "@TEAM@", "TEAM123456"), 0o644)
	}
	r.env = map[string]string{
		"PATH": filepath.Join(root, "bin") + ":" + os.Getenv("PATH"), "CALLS": r.calls,
		"RUNNER_TEMP": filepath.Join(root, "temp"), "SIGNED_APP": signed["SIGNED_APP"], "SIGNED_HOLDER": signed["SIGNED_HOLDER"],
		"TRIES": filepath.Join(root, "tries"), "MOUNTED": r.app, "GARAM_STAPLE_PAUSE": "0",
		"UNREADABLE": filepath.Join(root, "unreadable"), "IMPORTED": filepath.Join(root, "imported"),
		"GARAM_MAC_SIGNING_P12_BASE64": "eA==", "GARAM_MAC_SIGNING_P12_PASSWORD": "pw",
		"GARAM_MAC_SIGNING_FINGERPRINT":  certificate,
		"GARAM_MAC_PROFILE_APP_BASE64":   profile("sh.garam.desktop", nil),
		"GARAM_MAC_PROFILE_LINUX_BASE64": profile("sh.garam.desktop.linux", nil),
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
			if !strings.HasSuffix(strings.TrimSpace(line), ".dmg") {
				assert.Contains(t, line, "--options runtime")
			}
			assert.NotContains(t, line, "--deep")
		}
	}
	assert.Equal(t, []string{"garam.app/" + holder + "/Contents/MacOS/garam-linux-holder", "garam.app/" + holder, "garam.app/Contents/MacOS/garam-desktop", "garam.app", "garam.dmg"}, signed)
	for _, in := range []string{"", holder + "/"} {
		assert.FileExists(t, filepath.Join(r.app, in+"Contents/embedded.provisionprofile"))
	}
	assert.Contains(t, out, "::add-mask::Developer ID Application: Example Holder (TEAM123456)")
	assert.Contains(t, out, "::add-mask::TEAM123456\n")
	assert.Contains(t, out, "::add-mask::ABCDEF\n")
	assert.Contains(t, r.called(), "security delete-keychain")
	assert.NotContains(t, out, "Authority=")
	unreadable, err := os.ReadFile(filepath.Join(r.root, "unreadable"))
	require.NoError(t, err)
	assert.Empty(t, string(unreadable), "only their owner reads them in the image")
	imported, err := os.ReadFile(filepath.Join(r.root, "imported"))
	require.NoError(t, err)
	assert.Regexp(t, "^-rw-------", string(imported))
	assert.Empty(t, r.left())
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
			r.env["SIGNED_APP"] = other
		}, "not those it was to have"},
		"the app's entitlements on the holder": {func(r *run) { r.env["SIGNED_HOLDER"] = r.env["SIGNED_APP"] }, "not those it was to have"},
		"no profile of the app":                {func(r *run) { delete(r.env, "GARAM_MAC_PROFILE_APP_BASE64") }, "missing GARAM_MAC_PROFILE_APP_BASE64"},
		"no profile of the holder":             {func(r *run) { delete(r.env, "GARAM_MAC_PROFILE_LINUX_BASE64") }, "missing GARAM_MAC_PROFILE_LINUX_BASE64"},
		"no holder in the app": {func(r *run) {
			require.NoError(r.t, os.RemoveAll(filepath.Join(r.app, "Contents/Library")))
		}, "holds no program"},
		"another certificate": {func(r *run) { r.env["EXTRACTED"] = "OTHER" }, "signed by another certificate"},
		// It is written into the entitlements.
		"a certificate that names no team": {func(r *run) { r.env["TEAM"] = "some team" }, "names no team"},
		"an app of another bundle ID": {func(r *run) {
			r.write(filepath.Join(r.app, "Contents/Info.plist"), "CFBundleIdentifier=sh.garam.other\n", 0o644)
		}, "not that of its profile, sh.garam.desktop"},
		"a holder of another bundle ID": {func(r *run) {
			r.write(filepath.Join(r.app, holder, "Contents/Info.plist"), "CFBundleIdentifier=sh.garam.desktop\n", 0o644)
		}, "not that of its profile, sh.garam.desktop.linux"},
		"no hardened runtime": {func(r *run) { r.env["FLAGS"] = "0x0(none)" }, "no hardened runtime"},
		"a profile of the app for another": {func(r *run) {
			r.env["GARAM_MAC_PROFILE_APP_BASE64"] = profile("sh.garam.other", nil)
		}, "another bundle ID or team"},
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

// A profile that does not fit has macOS end the program as it starts, so
// nothing is signed with one.
func TestSign_SignsNothingWithAProfileThatDoesNotFit(t *testing.T) {
	for name, c := range map[string]struct {
		says  map[string]string
		fails string
	}{
		"another bundle ID":   {map[string]string{`Entitlements.com\.apple\.application-identifier`: "TEAM123456.sh.garam.other"}, "another bundle ID or team"},
		"another team":        {map[string]string{`Entitlements.com\.apple\.application-identifier`: "OTHER12345.sh.garam.desktop.linux"}, "another bundle ID or team"},
		"no keychain group":   {map[string]string{"Entitlements.keychain-access-groups.0": "OTHER12345.*"}, "does not grant the keychain group"},
		"another certificate": {map[string]string{"DeveloperCertificates.0": base64.StdEncoding.EncodeToString([]byte("OTHER"))}, "not for the signing certificate"},
		"one for some Macs":   {map[string]string{"ProvisionsAllDevices": "false"}, "given out by Developer ID"},
		"one that ended":      {map[string]string{"ExpirationDate": "2020-01-01T00:00:00Z"}, "ends within five years"},
		"one that ends soon":  {map[string]string{"ExpirationDate": time.Now().AddDate(4, 11, 0).UTC().Format("2006-01-02T15:04:05Z")}, "ends within five years"},
	} {
		t.Run(name, func(t *testing.T) {
			r := setUp(t)
			r.env["GARAM_MAC_PROFILE_LINUX_BASE64"] = profile("sh.garam.desktop.linux", c.says)

			out, err := r.sign()

			require.Error(t, err, out)
			assert.Contains(t, out, c.fails)
			assert.NotContains(t, r.called(), "codesign --force")
			assert.NotContains(t, out, "OTHER12345")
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

// desktopOS runs tooling/ci/desktop-os.sh of the tree at root with
// VERSION.
func desktopOS(root, version string, env ...string) (string, error) {
	command := exec.Command("sh", "tooling/ci/desktop-os.sh")
	command.Dir = root
	command.Env = append(append(os.Environ(), "VERSION="+version), env...)
	out, err := command.CombinedOutput()
	return string(out), err
}

const notAVersion = "VERSION is not x.y.z, x.y.z-dev.N or x.y.z-rc.N"

func TestBuild_RefusesAVersionThatIsNoRelease(t *testing.T) {
	for _, version := range []string{
		"1.0.0\n-X main.x=y", "1.0.0-dev.1\n-X main.x=y", "1.0.0 -s", "1.0.0-dev.1 -s", " ",
		"v1.0.0", "1.0", "01.0.0", "1.0.0-dev.0", "1.0.0-beta.1", "1.0.0+x", "1.0.0-rc",
	} {
		out, err := desktopOS("../../..", version)

		require.Error(t, err, version)
		assert.Contains(t, out, notAVersion, "%q", version)
	}
}

// The programs say a release's version whole, and what macOS and Windows
// read of a bundle or a package is its numbers. The script runs here in a
// copy of what it reads, with fakes for what only those systems have.
func TestBuild_GivesTheProgramsTheVersionAndTheManifestsItsNumbers(t *testing.T) {
	for _, version := range []string{"1.2.3", "1.2.3-dev.16", "1.2.3-rc.2"} {
		for _, system := range []string{"darwin", "windows"} {
			t.Run(system+" "+version, func(t *testing.T) {
				r := &run{t: t, root: t.TempDir()}
				for _, name := range []string{
					"tooling/ci/desktop-os.sh", "tooling/release-version.sh",
					"garam-desktop/packaging/macos/Info.plist", "garam-desktop/packaging/macos/linux-holder/Info.plist",
					"garam-desktop/packaging/windows/AppxManifest.xml", "garam-desktop/packaging/windows/identity.env",
				} {
					content, err := os.ReadFile(filepath.Join("../../..", name)) //nolint:gosec // the repository's own
					require.NoError(t, err)
					r.write(filepath.Join(r.root, name), string(content), 0o644)
				}
				for _, name := range []string{"frontend/dist/index.html", "packaging/licenses/a.txt", "packaging/out/icons/a.png", "packaging/out/icons/garam.icns"} {
					r.write(filepath.Join(r.root, "garam-desktop", name), "x", 0o644)
				}
				// Every name the script would end or start a real program by.
				for _, name := range []string{"codesign", "open", "sleep", "pgrep", "pkill", "screencapture", "hdiutil", "powershell", "cygpath"} {
					r.write(filepath.Join(r.root, "bin", name), "#!/bin/sh\n", 0o755)
				}
				// A build writes a program that does nothing, and says its flags.
				r.write(filepath.Join(r.root, "bin", "go"), `#!/bin/sh
if test "$1" = env; then echo "$SYSTEM"; exit; fi
echo "go $*" >>"$CALLS"
while test $# -gt 0; do
	if test "$1" = -o; then mkdir -p "$(dirname "$2")"; printf '#!/bin/sh\n' >"$2"; chmod +x "$2"; fi
	shift
done
`, 0o755)
				calls := filepath.Join(r.root, "calls")

				out, err := desktopOS(r.root, version, "PATH="+filepath.Join(r.root, "bin")+":"+os.Getenv("PATH"), "CALLS="+calls, "SYSTEM="+system)

				called, readErr := os.ReadFile(calls) //nolint:gosec // the test's own
				require.NoError(t, readErr, out)
				assert.Contains(t, string(called), "garam-desktop/internal/app.Version="+version+" ")
				read := func(name string) string {
					content, err := os.ReadFile(filepath.Join(r.root, "garam-desktop/packaging/out", name)) //nolint:gosec // the test's own
					require.NoError(t, err, out)
					return string(content)
				}
				if system == "windows" {
					// There is no makeappx here, which the script runs last.
					assert.Contains(t, read("msix/AppxManifest.xml"), ` Version="1.2.3.0"`)
					return
				}
				require.NoError(t, err, out)
				assert.Contains(t, string(called), "-X main.version="+version+" ")
				for _, plist := range []string{"garam.app/Contents/Info.plist", "garam.app/" + holder + "/Contents/Info.plist"} {
					assert.Equal(t, 2, strings.Count(read(plist), "<string>1.2.3</string>"), plist)
				}
			})
		}
	}
}
