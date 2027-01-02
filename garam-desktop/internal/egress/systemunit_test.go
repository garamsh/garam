package egress

import (
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// sharedFiles are those of garam's Linux on both systems, and macFiles what
// it adds to them on macOS.
const (
	sharedFiles = "../../../packaging/linux-system/files/both/"
	macFiles    = "../../../packaging/linux-system/files/macos/"
)

func directives(t *testing.T, file string) []string {
	t.Helper()
	raw, err := os.ReadFile(file) //nolint:gosec // a file of this repository
	require.NoError(t, err)
	var lines []string
	for line := range strings.Lines(string(raw)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return lines
}

func directive(t *testing.T, file, name string) string {
	t.Helper()
	for _, line := range directives(t, file) {
		if value, ok := strings.CutPrefix(line, name+"="); ok {
			return value
		}
	}
	require.Failf(t, "no directive", "%s has no %s=", file, name)
	return ""
}

// The gateway of garam's Linux runs as the app runs one on a Linux PC: with
// the same arguments, and confined by the settings of that unit alone.
func TestTheGatewayOfGaramsLinuxRunsAsOnALinuxPC(t *testing.T) {
	const unit = sharedFiles + "usr/lib/systemd/user/garam-egress.service"
	// egresssocket names the files of LinuxDir with this system's separator.
	sock := path.Join(LinuxDir, "sock")

	want := append([]string{"/usr/lib/garam/programs/" + Binary},
		arguments(path.Join(sock, "control"), "%S/garam/egress", "%S/garam/egress/keys", path.Join(sock, "token-broker"))...)
	want = append(want, "--host-addresses-file", path.Join("/run/garam-pc", bridge.PCAddresses))
	assert.Equal(t, want, strings.Fields(directive(t, unit, "ExecStart")))

	// Systemd adds repeated lists up and takes the last of a switch, so a
	// line of its own could loosen one: the two units hold the same
	// settings, but for what is named here.
	settings := func(file string, but ...string) []string {
		var kept []string
		for _, line := range directives(t, file) {
			name, _, _ := strings.Cut(line, "=")
			switch name {
			case "[Unit]", "[Service]", "[Install]", "Description", "Documentation", "Type", "ExecStart", "Restart":
				continue
			}
			if !slices.Contains(but, line) {
				kept = append(kept, line)
			}
		}
		return kept
	}
	own := []string{
		"ConditionPathExists=/usr/lib/garam/programs/" + Binary,
		"StartLimitIntervalSec=0",
		"StateDirectory=garam/egress garam/egress/keys",
		"StateDirectoryMode=0700",
		"RestartSec=2",
		"WantedBy=default.target",
	}
	assert.ElementsMatch(t, settings("../../packaging/garam-egress@.service"), settings(unit, own...))
	assert.Subset(t, directives(t, unit), own)
	assert.NoDirExists(t, unit+".d")
}

// The bridge, the daemon and the app's table name one folder: a socket or a
// list anywhere else is one the bots' proxies do not find.
func TestGaramsLinuxNamesOneFolderForTheGateway(t *testing.T) {
	sock := path.Join(LinuxDir, "sock")
	bridged := strings.Fields(directive(t, macFiles+"etc/systemd/system/garam-linux-bridge.service", "ExecStart"))
	assert.Contains(t, bridged, "--egress="+path.Join(sock, "control"))
	assert.Contains(t, bridged, "--token-broker="+path.Join(sock, "token-broker"))
	assert.Contains(t, bridged, "--lists="+sock)

	flags, named := strings.CutPrefix(strings.Trim(
		directive(t, sharedFiles+"usr/lib/systemd/user/garam-bot-daemon.service.d/garam-egress.conf", "Environment"), `"`),
		"DAEMON_SANDBOX_FLAGS=")
	require.True(t, named)
	assert.Contains(t, strings.Fields(flags), "--egress-gateway-dir="+LinuxDir)
}
