package wsl

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Finding is what stands between this PC and garam's Linux (ADR-0477
// decisions 34, 44 and 45).
type Finding string

// The findings. The app has words of its own for each.
const (
	Ready Finding = "ready"
	// LittleMemory is a PC of less than 8 GB, which has no bots.
	LittleMemory Finding = "little-memory"
	// Forbidden is a policy of the PC's organization that does not allow WSL.
	Forbidden Finding = "forbidden"
	// Missing is a PC that WSL 2 is not turned on in.
	Missing Finding = "missing"
	// Old is a WSL that has to be updated.
	Old Finding = "old"
	// VirtualizationOff is a PC that cannot start a virtual machine:
	// virtualization turned off in the firmware, or Windows' Virtual
	// Machine Platform not running. WSL names one code for both.
	VirtualizationOff Finding = "virtualization-off"
	// FullDisk is too little room for the Linux.
	FullDisk Finding = "full-disk"
	// Refused is an administrator who said no, or was not there.
	Refused Finding = "refused"
	// Restart is a PC that has to be started again first.
	Restart Finding = "restart"
	// Other is anything else, which WSL's own message says.
	Other Finding = "other"
)

// State is a finding with what WSL said of it.
type State struct {
	Finding Finding
	// Said is WSL's own message, where there is one.
	Said string
}

const (
	// leastMemory is the memory installed below which no bot runs.
	leastMemory = 8 << 30
	// leastRoom is the room a setup asks for: the 10 GiB below which no
	// command starts (ADR-0477 decision 35), and the system and an engine
	// beside them.
	leastRoom = 12 << 30
	// askLimit bounds a question to wsl.exe.
	askLimit = 30 * time.Second
	// rebootNeeded are the exit codes of a Windows installer that asks for
	// a restart.
	rebootNeeded, rebootStarted = 3010, 1641
)

// least is the oldest WSL garam's Linux is set up in.
var least = [3]int{2, 0, 0}

// ErrRefused is an elevation that the person did not allow.
var ErrRefused = errors.New("an administrator did not allow it")

// PC is what is asked of the system to say whether it can hold garam's
// Linux.
type PC struct {
	WSL Runner
	// Forbidden says whether a policy turns WSL off.
	Forbidden func() (bool, error)
	// Machines says whether Windows has its service that runs virtual
	// machines, which WSL 2 needs and which is there only once the Virtual
	// Machine Platform is on and the PC has started since.
	Machines func() (bool, error)
	// Memory is the memory installed, in bytes.
	Memory func() (uint64, error)
	// Free is what the account may still write beside folder.
	Free func(folder string) (uint64, error)
	// Elevate runs wsl.exe with args as an administrator and answers its
	// exit code, or [ErrRefused].
	Elevate func(ctx context.Context, args ...string) (int, error)
	// Folder is that of the disks.
	Folder string
}

// Check says whether garam's Linux can be set up here. It changes nothing.
// A PC that cannot be asked is not said to be ready.
func (p PC) Check(ctx context.Context) State {
	memory, err := p.Memory()
	if err != nil {
		return other(err)
	}
	if memory < leastMemory {
		return State{Finding: LittleMemory}
	}
	forbidden, err := p.Forbidden()
	if err != nil {
		return other(err)
	}
	if forbidden {
		return State{Finding: Forbidden}
	}
	if s := p.wsl(ctx); s.Finding != Ready {
		return s
	}
	free, err := p.Free(existing(p.Folder))
	if err != nil {
		return other(err)
	}
	if free < leastRoom {
		return State{Finding: FullDisk}
	}
	return State{Finding: Ready}
}

// wsl asks WSL of itself.
func (p PC) wsl(ctx context.Context) State {
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	version, err := p.WSL.Run(ctx, nil, "--version")
	if err != nil {
		if s := Why(err); s.Finding != Other {
			return s
		}
		// The WSL that came with Windows knows --status and no --version.
		status, statusErr := p.WSL.Run(ctx, nil, "--status")
		switch {
		case ctx.Err() != nil:
			return other(ctx.Err())
		case statusErr == nil:
			return State{Finding: Old, Said: string(status)}
		}
		s := Why(statusErr)
		if s.Finding == Other && p.noMachines(s.Said) {
			s.Finding = Missing
		}
		return s
	}
	if !atLeast(string(version), least) {
		return State{Finding: Old, Said: string(version)}
	}
	status, err := p.WSL.Run(ctx, nil, "--status")
	if err != nil {
		s := Why(err)
		if s.Finding == Other && p.noMachines(s.Said) {
			s.Finding = Missing
		}
		return s
	}
	if finding, ok := coded(string(status)); ok {
		return State{Finding: finding, Said: string(status)}
	}
	// WSL ends a --status that has no virtual machines to run with success
	// and words in the PC's language.
	if p.noMachines(string(status)) {
		return State{Finding: Missing, Said: string(status)}
	}
	return State{Finding: Ready}
}

// machinesAddress is the one part of WSL's words on a PC without virtual
// machines that is the same in every language.
const machinesAddress = "aka.ms/enablevirtualization"

// noMachines says whether this PC has nothing that runs a virtual machine.
// Windows is asked; where it cannot be, what WSL said is read.
func (p PC) noMachines(said string) bool {
	has, err := p.Machines()
	if err != nil {
		return strings.Contains(said, machinesAddress)
	}
	return !has
}

// Why says what a run of wsl.exe failed of.
func Why(err error) State {
	s := other(err)
	var failed *Error
	if errors.As(err, &failed) {
		s.Said = failed.Said
		if finding, ok := coded(failed.Said); ok {
			s.Finding = finding
		}
	}
	return s
}

func other(err error) State { return State{Finding: Other, Said: err.Error()} }

// codes are those of WSL's errors that name what is lacking. They are the
// same in every language.
var codes = []struct {
	code    string
	finding Finding
}{
	{"HCS_E_HYPERV_NOT_INSTALLED", VirtualizationOff},
	{"0x80370102", VirtualizationOff},
	{"WSL_E_VIRTUAL_MACHINE_PLATFORM_REQUIRED", Missing},
	{"WSL_E_WSL_OPTIONAL_COMPONENT_REQUIRED", Missing},
}

func coded(said string) (Finding, bool) {
	for _, c := range codes {
		if strings.Contains(said, c.code) {
			return c.finding, true
		}
	}
	return "", false
}

var versionForm = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

// atLeast says whether the first version in said, which is WSL's own, is
// min or later. The words before it are in the PC's language.
func atLeast(said string, min [3]int) bool {
	m := versionForm.FindStringSubmatch(said)
	if m == nil {
		return false
	}
	for i, least := range min {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return false
		}
		if n != least {
			return n > least
		}
	}
	return true
}

// existing is folder, or the nearest folder above it that is there.
func existing(folder string) string {
	for {
		_, err := os.Stat(folder)
		if !errors.Is(err, fs.ErrNotExist) || filepath.Dir(folder) == folder {
			return folder
		}
		folder = filepath.Dir(folder)
	}
}

// Install turns WSL 2 on by Microsoft's own installer, which asks for an
// administrator once and may need a restart (ADR-0477 decision 44).
func (p PC) Install(ctx context.Context) State {
	return p.elevated(ctx, "--install", "--no-distribution")
}

// Update has Microsoft's installer update WSL.
func (p PC) Update(ctx context.Context) State { return p.elevated(ctx, "--update") }

func (p PC) elevated(ctx context.Context, args ...string) State {
	code, err := p.Elevate(ctx, args...)
	switch {
	case errors.Is(err, ErrRefused):
		return State{Finding: Refused}
	case err != nil:
		return other(err)
	case code == rebootNeeded || code == rebootStarted:
		return State{Finding: Restart}
	case code != 0:
		// What an elevated program writes does not come back to this one.
		s := p.Check(ctx)
		if s.Finding == Ready {
			return other(fmt.Errorf("wsl %s ended with %d", strings.Join(args, " "), code))
		}
		return s
	}
	s := p.Check(ctx)
	// What the installer turned on counts from the next start of the PC.
	if s.Finding == Missing {
		s.Finding = Restart
	}
	return s
}
