//go:build !linux

package hostworkspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// supported reports whether the host can run the sandbox: only Linux can (ADR 0220 leaves macOS
// and Windows open).
func supported() error {
	return errors.New("hostworkspace: the host sandbox runs on Linux alone")
}

func removeFolder(dir string) error { return os.RemoveAll(dir) }

func (p *Provider) layOut(v1alpha1.Name, v1alpha1.Spec) (func(), error) {
	return func() {}, supported()
}

func (p *Provider) readyHome(v1alpha1.Name) error { return supported() }

func (p *Provider) limitUnit(v1alpha1.Name, Bound, release) error { return nil }

func (p *Provider) startRunner(v1alpha1.Name, release) (*runnerClient, error) {
	return nil, supported()
}

func (p *Provider) launch(v1alpha1.Name, v1alpha1.Spec, Limits, release) (runnerLaunch, error) {
	return runnerLaunch{}, supported()
}

func (p *Provider) begin(v1alpha1.Name, *process, runnerLaunch) {}

func (b bubblewrap) spawnRunner([]string, string) (runnerProcess, error) {
	return runnerProcess{}, supported()
}

func runnerOf(net.Conn, func() error) (runnerProcess, error) { return runnerProcess{}, supported() }

func (p *Provider) follow(*process, runnerLaunch) {}

func awaitSandbox(string) {}

func (p *Provider) awaitReady(v1alpha1.Name, *process) {}

func readPlaceholders(string) []string { return nil }

const placeholdersFile = "placeholders"

// RunnerMain refuses: the host sandbox runs on Linux alone.
func RunnerMain(_ []string, stderr io.Writer) int {
	fmt.Fprintln(stderr, supported())

	return 1
}

func (p *Provider) checkFollowsNoLink() error { return supported() }

// LoginFile refuses: the host sandbox runs on Linux alone.
func (p *Provider) LoginFile(context.Context, string, string) (LoginFile, error) {
	return LoginFile{}, supported()
}

// RunEngine refuses: the host sandbox runs on Linux alone.
func (p *Provider) RunEngine(context.Context, EngineCommand) (int, error) { return 0, supported() }

// TryLogin refuses: the host sandbox runs on Linux alone.
func (p *Provider) TryLogin(context.Context, EngineCommand, []byte) (int, error) {
	return 0, supported()
}

// DropSignIns refuses: the host sandbox runs on Linux alone.
func (p *Provider) DropSignIns(context.Context, string, func(account string) bool) error {
	return supported()
}

// SignIn refuses: the host sandbox runs on Linux alone.
func (p *Provider) SignIn(context.Context, EngineCommand, ...*Provider) (int, error) {
	return 0, supported()
}

// changeTime is no time: no engine runs here.
func changeTime(fs.FileInfo) time.Time { return time.Time{} }

// StopAccount refuses: the host sandbox runs on Linux alone.
func (p *Provider) StopAccount(context.Context, string, string, time.Duration) error {
	return supported()
}

// ErrShown and ErrLeftBehind are SetAside's answers on Linux.
var (
	ErrShown      = errors.New("a workspace still runs on the folder")
	ErrLeftBehind = errors.New("the folder was set aside before")
)

// Shown refuses: the host sandbox runs on Linux alone.
func Shown(string, string) error { return supported() }

// SetAside refuses: the host sandbox runs on Linux alone.
func (p *Provider) SetAside(context.Context, string, string, string) error { return supported() }

// Records refuses: the host sandbox runs on Linux alone.
func (p *Provider) Records(context.Context, string, string) ([]Record, int, error) {
	return nil, 0, supported()
}

// CopyRecords refuses: the host sandbox runs on Linux alone.
func (p *Provider) CopyRecords(context.Context, v1alpha1.Name, string, string, []string) (files, unread int, err error) {
	return 0, 0, supported()
}

// Take refuses: the host sandbox runs on Linux alone.
func (p *Provider) Take(context.Context, v1alpha1.Provider, v1alpha1.Name, v1alpha1.Name) (bool, error) {
	return false, fmt.Errorf("%w: the host sandbox runs on Linux alone", v1alpha1.ErrUnsupported)
}
