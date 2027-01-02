package holder

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// What this end and the Linux say to each other is written once at each, and
// in the README, which says that it stays: the port, the greeting, the answers,
// the mark of a new disk and the names of the disks.
func TestTheLinux_SaysWhatThisEndDoes(t *testing.T) {
	line := func(said string) string { return fmt.Sprintf("%q", said) }
	for file, words := range map[string][]string{
		"files/macos/usr/lib/garam/logins.py": {
			fmt.Sprintf("\nPORT = %d\n", keyPort),
			fmt.Sprintf("\nHELLO = b%s\nKEY = %d\nNAME = %q\n", line(keyHello), keySize, loginsDisk),
			fmt.Sprintf("\nMARK, BLOCK = b%q, %d\n", isNew, block),
			"return b" + line(opened), "return b" + line(unreadable), "return b" + line(failed),
		},
		"files/both/usr/lib/garam/data.sh": {
			"\nmark='" + isNew + "'\n",
			fmt.Sprintf("--getsize64 \"$1\") - %d))", block),
			"\nopen " + workDisk + " ", "\nopen " + loginsDisk + " ",
		},
		"initrd/init": {"garam.programs=", "garam.programsoffset=", "= " + programsDisk + " ]"},
		"README.md": {
			"`" + programsDisk + "`",
			fmt.Sprintf("virtio-vsock port %d,", keyPort), fmt.Sprintf("virtio-vsock port %d,", bridge.Port),
			"`" + keyHello[:len(keyHello)-1] + "` in a line",
			"`" + opened[:len(opened)-1] + "`;", "`" + unreadable[:len(unreadable)-1] + "` where", "`" + failed[:len(failed)-1] + "` for",
			fmt.Sprintf("`%s` in its last %d bytes", isNew, block),
			"`" + workDisk + "`, `" + loginsDisk + "`",
		},
	} {
		said, err := os.ReadFile(filepath.Join("../../../packaging/linux-system", file)) //nolint:gosec // the repository's own
		require.NoError(t, err)
		for _, word := range words {
			assert.Contains(t, string(said), word, file)
		}
	}
}
