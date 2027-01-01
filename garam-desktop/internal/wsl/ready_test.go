package wsl_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

// answers is a wsl.exe that answers each command as it is told.
type answers map[string]struct {
	out    string
	failed bool
}

func (a answers) Run(_ context.Context, _ io.Reader, args ...string) ([]byte, error) {
	got := a[args[0]]
	if got.failed {
		return nil, &wsl.Error{Args: args, Said: got.out, Err: errors.New("exit status 1")}
	}
	return []byte(got.out), nil
}

var fine = answers{"--version": {out: "WSL 버전: 2.3.26.0\nKernel: 5.15.167.4-1"}, "--status": {out: "Default Version: 2"}}

func pc(t *testing.T, a answers) wsl.PC {
	return wsl.PC{
		WSL: a, Folder: filepath.Join(t.TempDir(), "not", "there"),
		Forbidden: func() (bool, error) { return false, nil },
		Machines:  func() (bool, error) { return true, nil },
		Memory:    func() (uint64, error) { return 8 << 30, nil },
		Free:      func(string) (uint64, error) { return 12 << 30, nil },
	}
}

func TestCheck_SaysWhatStandsInTheWay(t *testing.T) {
	failed := func(version, status string) answers {
		return answers{"--version": {out: version, failed: true}, "--status": {out: status, failed: true}}
	}
	for _, tt := range []struct {
		name string
		wsl  answers
		want wsl.Finding
	}{
		{"nothing", fine, wsl.Ready},
		{"a failure WSL gives no code for", failed("disk I/O error", "disk I/O error"), wsl.Other},
		{"the WSL of Windows itself", answers{"--version": {out: "Invalid", failed: true}, "--status": {out: "Default Version: 2"}}, wsl.Old},
		{"an old WSL", answers{"--version": {out: "WSL version: 1.2.5.0\nKernel: 5.15.90"}}, wsl.Old},
		{"a version that cannot be read", answers{"--version": {out: "WSL"}}, wsl.Old},
		{"virtualization off", failed("Error code: Wsl/Service/CreateVm/HCS_E_HYPERV_NOT_INSTALLED", ""), wsl.VirtualizationOff},
		{"virtualization off, said by status", answers{"--version": fine["--version"], "--status": {out: "Error: 0x80370102"}}, wsl.VirtualizationOff},
		{"no virtual machine platform", answers{"--version": fine["--version"], "--status": {out: "WSL_E_VIRTUAL_MACHINE_PLATFORM_REQUIRED", failed: true}}, wsl.Missing},
		{"anything else", answers{"--version": fine["--version"], "--status": {out: "disk I/O error", failed: true}}, wsl.Other},
	} {
		got := pc(t, tt.wsl).Check(t.Context())
		assert.Equal(t, tt.want, got.Finding, tt.name)
		if got.Finding == wsl.Other {
			assert.Equal(t, "disk I/O error", got.Said)
		}
	}
}

// WSL ends --status with success on a PC that runs no virtual machine, and
// says so in words.
func TestCheck_AsksWindowsWhetherItRunsVirtualMachines(t *testing.T) {
	words := answers{"--version": fine["--version"], "--status": {out: "가상화를 사용하도록 설정하세요. https://aka.ms/enablevirtualization"}}
	failing := answers{"--version": {out: "not installed", failed: true}, "--status": {out: "not installed", failed: true}}
	unasked := errors.New("access denied")
	for _, tt := range []struct {
		name string
		wsl  answers
		has  bool
		err  error
		want wsl.Finding
	}{
		{"no service", fine, false, nil, wsl.Missing},
		{"no service and no WSL", failing, false, nil, wsl.Missing},
		{"no service and a failing status", answers{"--version": fine["--version"], "--status": {failed: true}}, false, nil, wsl.Missing},
		{"the service is there, whatever the words", words, true, nil, wsl.Ready},
		{"it cannot be asked and the words say so", words, false, unasked, wsl.Missing},
		{"it cannot be asked and the words say nothing", fine, false, unasked, wsl.Ready},
		{"it cannot be asked of a failure", failing, false, unasked, wsl.Other},
	} {
		p := pc(t, tt.wsl)
		p.Machines = func() (bool, error) { return tt.has, tt.err }
		assert.Equal(t, tt.want, p.Check(t.Context()).Finding, tt.name)
	}
}

// A WSL that did not answer in time is not taken for an old one.
func TestCheck_ReadsNothingFromAQuestionThatRanOutOfTime(t *testing.T) {
	over, cancel := context.WithCancel(t.Context())
	cancel()
	late := answers{"--version": {failed: true}, "--status": {out: "Default Version: 2"}}
	assert.Equal(t, wsl.Other, pc(t, late).Check(over).Finding)
}

func TestCheck_RefusesAPCThatCannotHoldTheLinux(t *testing.T) {
	little := pc(t, fine)
	little.Memory = func() (uint64, error) { return 8<<30 - 1, nil }
	assert.Equal(t, wsl.LittleMemory, little.Check(t.Context()).Finding)

	forbidden := pc(t, fine)
	forbidden.Forbidden = func() (bool, error) { return true, nil }
	assert.Equal(t, wsl.Forbidden, forbidden.Check(t.Context()).Finding)

	full := pc(t, fine)
	full.Free = func(string) (uint64, error) { return 12<<30 - 1, nil }
	assert.Equal(t, wsl.FullDisk, full.Check(t.Context()).Finding)

	broken := errors.New("access denied")
	for _, p := range []func(*wsl.PC){
		func(p *wsl.PC) { p.Memory = func() (uint64, error) { return 0, broken } },
		func(p *wsl.PC) { p.Forbidden = func() (bool, error) { return false, broken } },
		func(p *wsl.PC) { p.Free = func(string) (uint64, error) { return 0, broken } },
	} {
		unread := pc(t, fine)
		p(&unread)
		assert.Equal(t, wsl.Other, unread.Check(t.Context()).Finding)
	}
}

func TestInstall_SaysRefusedRestartAndWhatIsStillLacking(t *testing.T) {
	missing := answers{"--version": {failed: true}, "--status": {out: "WSL_E_WSL_OPTIONAL_COMPONENT_REQUIRED", failed: true}}
	for _, tt := range []struct {
		name string
		code int
		err  error
		wsl  answers
		want wsl.Finding
	}{
		{"an administrator said no", 0, wsl.ErrRefused, fine, wsl.Refused},
		{"the installer asks for a restart", 3010, nil, fine, wsl.Restart},
		{"the installer started one", 1641, nil, fine, wsl.Restart},
		{"it is on", 0, nil, fine, wsl.Ready},
		{"it counts after a restart", 0, nil, missing, wsl.Restart},
		{"it failed", 1, nil, missing, wsl.Missing},
		{"it failed though all looks well", 1, nil, fine, wsl.Other},
	} {
		p := pc(t, tt.wsl)
		var ran []string
		p.Elevate = func(_ context.Context, args ...string) (int, error) {
			ran = args
			return tt.code, tt.err
		}
		assert.Equal(t, tt.want, p.Install(t.Context()).Finding, tt.name)
		assert.Equal(t, []string{"--install", "--no-distribution"}, ran)
	}
}
