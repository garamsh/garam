package wsl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// Host is a PC's wsl.exe, as a running Linux needs it.
type Host interface {
	Runner
	// Stream is the standard input and output of a run of wsl.exe with
	// args, which Close ends.
	Stream(args ...string) (net.Conn, error)
}

const (
	// askToEnd bounds one asking of the distribution to turn off, and
	// terminate one ending of it.
	askToEnd  = 10 * time.Second
	terminate = time.Minute
	// clockLimit bounds one run that sets the distribution's clock, which
	// is run clockTries times at most.
	clockLimit = 10 * time.Second
	clockTries = 3
	// unitsLimit is how long the units of garam's programs have to be
	// asked to start.
	unitsLimit = time.Minute
	// units starts what is in the image of garam's programs, which the
	// start of the distribution skipped for want of it (ADR-0507). What
	// runs already stays.
	units = "set -e; systemctl start user@1000.service; " +
		"systemctl --user -M garam@ --no-block start garam-egress.service garam-bot-daemon.service"
	// bridgeProgram is the bridge in that image, and the rest of its
	// arguments what the unit of garam's Linux on a Mac gives it.
	bridgeProgram = programsMount + "/garam-linux-bridge"
)

var bridgeArguments = []string{
	"--daemon=/run/user/1000/garam-bot/api.sock",
	"--egress=/run/garam-egress/sock/control",
	"--token-broker=/run/garam-egress/sock/token-broker",
	"--lists=/run/garam-egress/sock",
	"--told=/run/garam-pc",
}

// clockSlack is how old a time the distribution may be set to: the
// bridge takes nothing from a PC whose clock is 5 seconds apart. It is
// a variable for the tests.
var clockSlack = 2 * time.Second

// Machine is garam's distribution for one start of it, which a holder runs.
type Machine struct {
	// Distributions are those of this PC, Name the one that runs and Sum
	// the image of garam's programs that it keeps.
	Distributions Distributions
	Name, Sum     string
	Host          Host
	// Image opens the image of Sum, which was checked against its signed
	// list, for a distribution that does not keep it yet. Keep are the sums
	// of the images that stay beside it.
	Image func() (io.ReadCloser, error)
	Keep  []string

	done  chan struct{}
	ended sync.Once
	// held is the run that keeps the distribution going: Windows ends one
	// that no program of its own holds.
	let     context.CancelFunc
	held    chan struct{}
	turning sync.Mutex
	// over says that no run of the distribution is to be started any more,
	// as one would start it again.
	over atomic.Bool
	// ours says that the distribution was read as garam's and is held.
	ours atomic.Bool
	// clocking is held while the clock is set, apart from turning, so that
	// an asking to turn off does not wait for it.
	clocking sync.Mutex
	// left says that what may still run of the distribution was not ended.
	left bool
}

// NewMachine is the machine of name, which nothing has started.
func NewMachine(d Distributions, host Host, name, sum string) *Machine {
	return &Machine{Distributions: d, Host: host, Name: name, Sum: sum, done: make(chan struct{})}
}

// Done is closed once the distribution runs no more.
func (m *Machine) Done() <-chan struct{} { return m.done }

// Start starts the distribution, and garam's programs in it once the walls
// are read as closed (ADR-0477 decision 13). One that still runs, as after
// a holder that was killed, is ended first: its disk does not say whether
// it does, for WSL keeps that attached while its virtual machine runs.
func (m *Machine) Start(ctx context.Context) error {
	if err := m.Distributions.mine(ctx, m.Name); err != nil {
		return err
	}
	if err := m.end(ctx); err != nil {
		m.left = true
		return err
	}
	m.left = false
	holding, let := context.WithCancel(context.WithoutCancel(ctx))
	m.let, m.held = let, make(chan struct{})
	go m.hold(holding)
	m.ours.Store(true)
	if err := m.attach(ctx); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, unitsLimit)
	defer cancel()
	if err := m.Distributions.asRoot(ctx, m.Name, units, nil); err != nil {
		return fmt.Errorf("start garam's programs in %s: %w", m.Name, err)
	}
	select {
	case <-m.done:
		// What mounted or started after the hold was lost may have started
		// the distribution again, which Stop ends.
		return fmt.Errorf("%s was not held while its programs were started", m.Name)
	default:
	}
	return nil
}

// attach mounts the image, which is put in first where the distribution
// does not hold it whole.
func (m *Machine) attach(ctx context.Context) (err error) {
	err = m.Distributions.AttachPrograms(ctx, m.Name, m.Sum)
	if !errors.Is(err, ErrPrograms) || m.Image == nil {
		return err
	}
	image, err := m.Image()
	if err != nil {
		return fmt.Errorf("open the image of garam's programs: %w", err)
	}
	defer func() { err = errors.Join(err, image.Close()) }()
	if err := m.Distributions.PutPrograms(ctx, m.Name, image, m.Sum, m.Keep...); err != nil {
		return err
	}
	return m.Distributions.AttachPrograms(ctx, m.Name, m.Sum)
}

// hold keeps the distribution running until ctx or it ends. One that is no
// longer held is ended, so that Done says the truth.
func (m *Machine) hold(ctx context.Context) {
	defer close(m.held)
	_, _ = m.Host.Run(ctx, nil, "--distribution", m.Name, "--user", "root", "--exec", "/bin/sleep", "infinity")
	if ctx.Err() == nil {
		m.over.Store(true)
		// Where this fails, Stop says so.
		_ = m.end(context.WithoutCancel(ctx))
		m.gone()
	}
}

func (m *Machine) gone() { m.ended.Do(func() { close(m.done) }) }

func (m *Machine) end(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, terminate)
	defer cancel()
	if _, err := m.Host.Run(ctx, nil, "--terminate", m.Name); err != nil {
		return fmt.Errorf("end %s: %w", m.Name, err)
	}
	return nil
}

// SetClock sets the distribution's clock to the PC's, which stood still
// for neither while the other slept. One that is not held is left
// alone, as a run would start it. WSL may be slow just after the PC
// woke, and the time a run was told is as old as the run took, so one
// that failed or was slow is run again.
func (m *Machine) SetClock(ctx context.Context) error {
	m.clocking.Lock()
	defer m.clocking.Unlock()
	var err error
	for range clockTries {
		if !m.ours.Load() || m.over.Load() {
			break
		}
		limited, cancel := context.WithTimeout(ctx, clockLimit)
		began := time.Now()
		now := strconv.FormatFloat(float64(began.UnixMilli())/1000, 'f', 3, 64)
		err = m.Distributions.asRoot(limited, m.Name, "date -u -s @"+now, nil)
		cancel()
		if took := time.Since(began); err == nil && took > clockSlack {
			err = fmt.Errorf("WSL took %s to set it", took)
		}
		if err == nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("set the clock of %s: %w", m.Name, err)
	}
	return nil
}

// Connect reaches the bridge, which is all that listens for the PC: a
// program of the distribution's, and its standard input and output.
func (m *Machine) Connect(_ context.Context, port uint32) (net.Conn, error) {
	if port != bridge.Port {
		return nil, fmt.Errorf("garam's Linux on Windows has nothing at port %d", port)
	}
	// A run would start the distribution again.
	if m.over.Load() {
		return nil, errors.New("garam's Linux runs no more")
	}
	args := append([]string{"--distribution", m.Name, "--user", "garam", "--exec", bridgeProgram}, bridgeArguments...)
	return m.Host.Stream(args...)
}

// TurnOff asks the distribution to end in order, and does not wait for it.
func (m *Machine) TurnOff() error {
	if !m.turning.TryLock() {
		return nil
	}
	if m.over.Load() {
		m.turning.Unlock()
		return nil
	}
	go func() {
		defer m.turning.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), askToEnd)
		defer cancel()
		// One that does not hear it is stopped by the holder in time.
		_ = m.Distributions.asRoot(ctx, m.Name, "systemctl --no-block poweroff", nil)
	}()
	return nil
}

// Stop ends the distribution at once, and returns once it runs no more.
func (m *Machine) Stop() error {
	m.over.Store(true)
	// An asking in flight would start what is ended here.
	m.turning.Lock()
	m.turning.Unlock() //nolint:staticcheck // it only waits
	m.clocking.Lock()
	m.clocking.Unlock() //nolint:staticcheck // it only waits
	// A Start that held nothing started nothing, and the name may be one
	// that garam did not make.
	if m.let != nil || m.left {
		if err := m.end(context.Background()); err != nil {
			return err
		}
	}
	if m.let != nil {
		m.let()
		<-m.held
	}
	m.gone()
	return nil
}
