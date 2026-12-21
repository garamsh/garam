package browserpin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
)

// ReadInterval is how often the daemon reads the pin (ADR 0366 §2).
const ReadInterval = 24 * time.Hour

// The reasons the browser target is off.
var (
	// ErrNoPin is a PC that has read no pin.
	ErrNoPin = errors.New("no browser pin has been read")
	// ErrNotInstalled is a pin whose build is not on the PC.
	ErrNotInstalled = errors.New("the pinned browser is not installed")
)

// maxPin bounds the pin and its signature, which are a few hundred bytes.
const maxPin = 64 << 10

// Options are what a Manager needs.
type Options struct {
	// PinURL is where browser-pin.json is, and the signature is at PinURL + ".sig".
	PinURL string
	// BuildBase is the storage a build is fetched from; empty is DefaultBuildBase.
	BuildBase string
	// Dir is the folder the builds are unpacked under and the verified pin is kept in.
	Dir string
	// Keys are the keys a pin's signature must be one of.
	Keys openpgp.EntityList
	// Client fetches the pin and the build; nil is a client with a timeout.
	Client *http.Client
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// InUse answers whether a task is running the build of a version; nil is none. A build in use is
	// not removed when a newer one is installed.
	InUse func(version string) bool
	// Logger reports a read that failed.
	Logger *slog.Logger
}

// Manager keeps the browser target's build as the signed pin names it.
type Manager struct {
	opts Options
	mu   sync.Mutex
	pin  Pin
	read bool
}

// New returns a Manager. It loads the pin kept from an earlier read, verified again, so a restart
// keeps the notAfter of the last pin the PC read.
func New(opts Options) *Manager {
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 10 * time.Minute}
	}
	if opts.BuildBase == "" {
		opts.BuildBase = DefaultBuildBase
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	m := &Manager{opts: opts}
	m.load()
	return m
}

func (m *Manager) keptPath() string { return filepath.Join(m.opts.Dir, "browser-pin.kept") }

// kept is the file a verified pin is kept in: the pin and its signature in one, so a restart never
// finds the pin of one read beside the signature of another.
type kept struct {
	Pin       []byte `json:"pin"`
	Signature []byte `json:"signature"`
}

// load takes the kept pin back after a restart, verified again against the keys. An expired pin is
// held, so an older pin cannot replace it; a file that is missing, torn or fails the signature is no
// pin read.
func (m *Manager) load() {
	data, err := os.ReadFile(m.keptPath())
	if err != nil {
		return
	}
	var k kept
	if err := json.Unmarshal(data, &k); err != nil {
		return
	}
	if p, err := Verify(k.Pin, k.Signature, m.opts.Keys, m.opts.Now()); err == nil {
		m.pin, m.read = p, true
	}
}

// Browser answers the path of the browser and the pin's version. Where the browser target is off it
// answers why: no pin read, the pin's notAfter passed (ErrExpired), or its build not installed.
func (m *Manager) Browser() (path, version string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.read {
		return "", "", ErrNoPin
	}
	if !m.opts.Now().Before(m.pin.NotAfter) {
		return "", "", fmt.Errorf("%w: %s", ErrExpired, m.pin.NotAfter.Format(time.RFC3339))
	}
	binary := BinaryPath(m.opts.Dir, m.pin.Version)
	if info, err := os.Stat(binary); err != nil || !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("%w: %s", ErrNotInstalled, m.pin.Version)
	}
	return binary, m.pin.Version, nil
}

// Refresh reads the pin, verifies it, installs the build it names and keeps the pin. A pin that fails
// its signature, is invalid, is expired, or is older than the pin held (ErrRollback) changes nothing:
// the build and the pin held stay, and the held pin's own notAfter still ends the browser. A pin the
// PC already holds is not kept again.
func (m *Manager) Refresh(ctx context.Context) error {
	pin, err := m.fetch(ctx, m.opts.PinURL)
	if err != nil {
		return fmt.Errorf("read the pin: %w", err)
	}
	signature, err := m.fetch(ctx, m.opts.PinURL+".sig")
	if err != nil {
		return fmt.Errorf("read the pin's signature: %w", err)
	}
	parsed, err := Parse(pin, signature, m.opts.Keys, m.opts.Now())
	if err != nil {
		return err
	}
	m.mu.Lock()
	held, read := m.pin, m.read
	m.mu.Unlock()
	if read && parsed.OlderThan(held) {
		return fmt.Errorf("%w: %s until %s against %s until %s", ErrRollback,
			parsed.Version, parsed.NotAfter.Format(time.RFC3339), held.Version, held.NotAfter.Format(time.RFC3339))
	}
	if err := Install(ctx, m.opts.Client, m.opts.BuildBase, m.opts.Dir, parsed); err != nil {
		return err
	}
	if !(read && parsed.Same(held)) {
		if err := m.keep(pin, signature); err != nil {
			return err
		}
		m.mu.Lock()
		m.pin, m.read = parsed, true
		m.mu.Unlock()
	}
	return m.prune()
}

// prune removes the builds the pin held does not name, except one a task runs.
func (m *Manager) prune() error {
	m.mu.Lock()
	version, read := m.pin.Version, m.read
	m.mu.Unlock()
	if !read {
		return nil
	}
	return Prune(m.opts.Dir, version, m.opts.InUse)
}

// keep writes the pin and its signature as one file, renamed in place.
func (m *Manager) keep(pin, signature []byte) error {
	data, err := json.Marshal(kept{Pin: pin, Signature: signature})
	if err != nil {
		return fmt.Errorf("keep the pin: %w", err)
	}
	temp, err := os.CreateTemp(m.opts.Dir, ".kept-*")
	if err != nil {
		return fmt.Errorf("keep the pin: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("keep the pin: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("keep the pin: %w", err)
	}
	if err := os.Rename(temp.Name(), m.keptPath()); err != nil {
		return fmt.Errorf("keep the pin: %w", err)
	}
	return nil
}

func (m *Manager) fetch(ctx context.Context, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := m.opts.Client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New(response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxPin+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxPin {
		return nil, errors.New("the answer is larger than a pin can be")
	}
	return body, nil
}

// Retry delays: a read that failed is tried again after retryMin, doubling to retryMax.
const (
	retryMin = time.Minute
	retryMax = time.Hour
)

// Run reads the pin whenever wanted answers true, now and then every ReadInterval, until ctx ends. A
// read that fails, or leaves the PC with no usable browser, is logged and tried again after a minute,
// doubling to an hour while it keeps failing, so a PC that was offline at the start does not wait a day
// and a pin server that is down is not hammered. Builds no longer pinned are removed on each turn, so
// one a task was running goes once the task is done.
func (m *Manager) Run(ctx context.Context, wanted func() bool) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	delay := retryMin
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if err := m.prune(); err != nil {
			m.opts.Logger.Warn("an old browser build could not be removed", "error", err)
		}
		next := retryMin
		if wanted() {
			failed := false
			if err := m.Refresh(ctx); err != nil {
				failed = true
				m.opts.Logger.Warn("the browser pin could not be read", "error", err)
			}
			if _, _, err := m.Browser(); err != nil {
				failed = true
			}
			if failed {
				next, delay = delay, min(delay*2, retryMax)
			} else {
				next, delay = ReadInterval, retryMin
			}
		}
		timer.Reset(next)
	}
}
