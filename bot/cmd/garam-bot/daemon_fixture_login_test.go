package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// fixtureClaude stands in for Claude Code's own `claude auth login` in an account's folder, which the
// daemon runs for a session of the place's own login (LOGIN-4, bot ADR 0077): a run that prints an
// address and ends by itself once the person finishes at it (LOGIN-10). Like Claude Code's, it writes
// whatever it writes into the folder, and the daemon reads none of it; the stand-in writes nothing.
type fixtureClaude struct {
	mu sync.Mutex
	// nextURL is the address the next run prints, a fresh one where empty (LOGIN-5).
	nextURL string
	// latest is the latest run, which a finish ends.
	latest *fixtureDeviceRun
}

func (c *fixtureClaude) SignInFolder(context.Context, string) (daemon.LoginSignIn, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	address := c.nextURL
	c.nextURL = ""
	if address == "" {
		address = "https://claude.example/oauth/authorize?state=" + randomToken()
	}
	c.latest = &fixtureDeviceRun{address: address, finished: make(chan error, 1), ended: make(chan struct{})}
	return c.latest, nil
}

// Status reads no folder, so the stand-in answers unknown.
func (c *fixtureClaude) Status(context.Context, string) string { return v1alpha1.LoginUnknown }

// setURL has the next run print address (LOGIN-5).
func (c *fixtureClaude) setURL(address string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextURL = address
}

// finish is the person finishing the latest run at its address: the run ends signed in, or reports no
// sign-in where refused (LOGIN-10).
func (c *fixtureClaude) finish(refused bool) error {
	c.mu.Lock()
	run := c.latest
	c.mu.Unlock()
	if run == nil {
		return errors.New("no sign-in of Claude Code has started")
	}
	var result error
	if refused {
		result = errors.New("Claude Code reported no sign-in in the account's folder")
	}
	select {
	case run.finished <- result:
		return nil
	default:
		return errors.New("the latest sign-in was already finished")
	}
}

// fixtureDeviceRun is one run of fixtureClaude.
type fixtureDeviceRun struct {
	address  string
	finished chan error
	ended    chan struct{}
	once     sync.Once
}

func (r *fixtureDeviceRun) URL() string      { return r.address }
func (r *fixtureDeviceRun) UserCode() string { return "" }

// Code refuses: Claude Code's own login on the host takes no code (LOGIN-10).
func (r *fixtureDeviceRun) Code(string) error {
	return errors.New("this sign-in takes no code")
}

func (r *fixtureDeviceRun) End() { r.once.Do(func() { close(r.ended) }) }

func (r *fixtureDeviceRun) Wait(verifying func()) error {
	select {
	case err := <-r.finished:
		if err != nil {
			return err
		}
		verifying()
		return nil
	case <-r.ended:
		return errors.New("the sign-in ended")
	}
}

// fixtureWorkspaceSigner stands in for Claude Code's `claude auth login` in a Bot's workspace
// (LOGIN-11): a run that prints an address, takes the code the person pastes, and reports the
// workspace signed in where the code is the one its address showed.
type fixtureWorkspaceSigner struct {
	mu sync.Mutex
	// codes is the code each Bot's latest run takes.
	codes map[string]string
}

func (s *fixtureWorkspaceSigner) Prepare(_ context.Context, bot string) (func(context.Context) (daemon.LoginSignIn, error), error) {
	return func(context.Context) (daemon.LoginSignIn, error) {
		code := randomToken()
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.codes == nil {
			s.codes = map[string]string{}
		}
		s.codes[bot] = code
		return &fixtureCodeRun{address: "https://claude.example/oauth/authorize?code=true&state=" + randomToken(), code: code}, nil
	}, nil
}

// code is the code bot's latest run takes, as the person reads it at the run's address.
func (s *fixtureWorkspaceSigner) code(bot string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	code, ok := s.codes[bot]
	if !ok {
		return "", errors.New("no sign-in of this Bot's workspace has started")
	}
	return code, nil
}

// fixtureCodeRun is one run of fixtureWorkspaceSigner.
type fixtureCodeRun struct {
	address, code string
}

func (r *fixtureCodeRun) URL() string { return r.address }

func (r *fixtureCodeRun) Code(code string) error {
	if code != r.code {
		return errors.New("Claude Code did not report the workspace signed in after the code")
	}
	return nil
}

func (r *fixtureCodeRun) End() {}

// randomToken is 16 random bytes in hex.
func randomToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// handleLogins serves the reference's login fixture subcommands against the stand-ins: the address
// the next sign-in prints, the code a Bot's sign-in takes, and the person finishing the place's own.
// The place's own sign-in takes no code, so its `login code` answers an empty one (LOGIN-10).
func (f *fixturePlace) handleLogins(mux *http.ServeMux, done func(http.ResponseWriter, error)) {
	mux.HandleFunc("POST /login/url", func(w http.ResponseWriter, r *http.Request) {
		f.claude.setURL(r.URL.Query().Get("url"))
		done(w, nil)
	})
	mux.HandleFunc("POST /login/code", func(w http.ResponseWriter, r *http.Request) {
		var answer reference.CodeAnswer
		if bot := r.URL.Query().Get("bot"); bot != "" {
			code, err := f.signer.code(bot)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			answer.Code = code
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answer)
	})
	mux.HandleFunc("POST /login/finish", func(w http.ResponseWriter, r *http.Request) {
		refused, err := strconv.ParseBool(r.URL.Query().Get("refused"))
		if err == nil {
			err = f.claude.finish(refused)
		}
		done(w, err)
	})
}
