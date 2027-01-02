package linuxsetup

import (
	"cmp"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

// unready is a Windows PC that cannot set garam's Linux up as it is.
type unready struct {
	reason Reason
	said   string
}

func (u unready) Error() string {
	return fmt.Sprintf("this PC cannot set garam's Linux up (%s): %s", u.reason, u.said)
}

// Checked is what s stands in the way of a set-up with, and nil where
// WSL is ready. A finding that is not known here stands in the way too.
func Checked(s wsl.State) error {
	if s.Finding == wsl.Ready {
		return nil
	}
	reason := map[wsl.Finding]Reason{
		wsl.VirtualizationOff: VirtualizationOff,
		wsl.Forbidden:         Forbidden,
		wsl.Missing:           WSLMissing,
		wsl.Old:               WSLOld,
		wsl.Restart:           Restart,
		wsl.FullDisk:          Space,
	}[s.Finding]
	return unready{reason: cmp.Or(reason, WSLFailed), said: cmp.Or(s.Said, string(s.Finding))}
}
