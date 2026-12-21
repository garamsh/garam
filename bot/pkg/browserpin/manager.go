package browserpin

import (
	"context"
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

func (m *Manager) keptPath() string { return filepath.Join(m.opts.Dir, "browser-pin.json") }

func (m *Manager) load() {
	pin, err := os.ReadFile(m.keptPath())
	if err != nil {
		return
	}
	signature, err := os.ReadFile(m.keptPath() + ".sig")
	if err != nil {
		return
	}
	if p, err := Parse(pin, signature, m.opts.Keys, m.opts.Now()); err == nil {
		m.pin, m.read = p, true
	}
}

// Browser answers the path of the browser and the pin's version, and false where the PC has read no
// pin, the pin's notAfter has passed, or its build is not installed: the browser target is off.
func (m *Manager) Browser() (string, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.read || !m.opts.Now().Before(m.pin.NotAfter) {
		return "", "", false
	}
	binary := BinaryPath(m.opts.Dir, m.pin.Version)
	if info, err := os.Stat(binary); err != nil || !info.Mode().IsRegular() {
		return "", "", false
	}
	return binary, m.pin.Version, true
}

// Refresh reads the pin, verifies it, installs the build it names and keeps the pin. A pin that fails
// its signature, is invalid or is expired changes nothing: the build and the pin held stay, and the
// held pin's own notAfter still ends the browser.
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
	if err := Install(ctx, m.opts.Client, m.opts.BuildBase, m.opts.Dir, parsed); err != nil {
		return err
	}
	if err := m.keep(pin, signature); err != nil {
		return err
	}
	m.mu.Lock()
	m.pin, m.read = parsed, true
	m.mu.Unlock()
	return nil
}

func (m *Manager) keep(pin, signature []byte) error {
	for path, data := range map[string][]byte{m.keptPath(): pin, m.keptPath() + ".sig": signature} {
		temp := path + ".new"
		if err := os.WriteFile(temp, data, 0o600); err != nil {
			return fmt.Errorf("keep the pin: %w", err)
		}
		if err := os.Rename(temp, path); err != nil {
			return fmt.Errorf("keep the pin: %w", err)
		}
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

// Run reads the pin whenever wanted answers true, now and then every ReadInterval, until ctx ends. A
// read that fails is logged and tried again at the next interval, or after a minute where the PC holds
// no usable browser, so a PC that was offline at the start does not wait a day.
func (m *Manager) Run(ctx context.Context, wanted func() bool) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		next := ReadInterval
		if wanted() {
			if err := m.Refresh(ctx); err != nil {
				m.opts.Logger.Warn("the browser pin could not be read", "error", err)
			}
			if _, _, ok := m.Browser(); !ok {
				next = time.Minute
			}
		} else {
			next = time.Minute
		}
		timer.Reset(next)
	}
}
