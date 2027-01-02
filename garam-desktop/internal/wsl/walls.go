package wsl

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrOpen is a Linux that is not closed off from the PC as garam's is, in
// which no bot starts.
var ErrOpen = errors.New("garam's Linux is not closed off from the PC")

const (
	// account is the user and the one group that bots run as.
	account = "1000"
	// kernel is in the release of the kernel that Microsoft makes for WSL 2.
	kernel = "-microsoft-standard-WSL2"
	// wallsEnd ends what the script says before the mounts.
	wallsEnd = "--"
)

// walls prints what is checked of a distribution. WSL gives a process the
// address of its way to Windows programs only where they are on. The script
// holds no quotation mark, which wsl.exe would read for itself.
const walls = `set -eu; id -u garam; id -G garam; uname -r; echo interop=${WSL_INTEROP:-}; echo ` + wallsEnd + `; cat /proc/1/mounts`

// drives are the file systems that a folder of the PC is mounted as.
var drives = map[string]bool{"9p": true, "drvfs": true, "virtiofs": true}

// Walls checks, as root, what each start of name has checked before a bot
// (ADR-0477 decision 13): the account, that no drive of the PC is mounted,
// that Windows programs are off and which kernel runs.
func (d Distributions) Walls(ctx context.Context, name string) error {
	if err := d.mine(ctx, name); err != nil {
		return err
	}
	out, err := d.WSL.Run(ctx, nil, "--distribution", name, "--user", "root", "--exec", "/bin/sh", "-c", walls)
	if err != nil {
		return fmt.Errorf("check %s: %w", name, err)
	}
	if lacking := open(string(out)); lacking != "" {
		return fmt.Errorf("%w: %s", ErrOpen, lacking)
	}
	return nil
}

// open says what of said, which walls printed, lets the PC in, and "" where
// nothing does.
func open(said string) string {
	lines := strings.Split(strings.TrimSpace(said), "\n")
	if len(lines) < 6 || lines[4] != wallsEnd {
		return "it could not be read"
	}
	switch {
	case lines[0] != account || lines[1] != account:
		return "the account of bots is not a plain one"
	case !strings.Contains(lines[2], kernel):
		return "the kernel " + lines[2] + " is not Microsoft's"
	case lines[3] != "interop=":
		return "Windows programs are on"
	}
	for _, line := range lines[5:] {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			return "its mounts could not be read"
		}
		if drives[fields[2]] {
			return "a folder of the PC is mounted at " + fields[1]
		}
	}
	return ""
}
