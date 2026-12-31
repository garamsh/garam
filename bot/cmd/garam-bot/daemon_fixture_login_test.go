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

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// fixtureEngine stands in for the engines on the accounts' login folders (bot ADR 0109). A sign-in of
// Claude Code takes the code its address shows (LOGIN-6), and one of Codex ends by itself once the
// person finishes at its address (LOGIN-10).
type fixtureEngine struct {
	mu sync.Mutex
	// nextURL is the address the next run prints, a fresh one where empty (LOGIN-5).
	nextURL string
	// files are the login files by harness and account.
	files map[string]hostworkspace.LoginFile
	// code is the code the latest run of Claude Code takes, and device the latest run of Codex.
	code   string
	device *fixtureDeviceRun
}

func (e *fixtureEngine) Confines(context.Context, string) error { return nil }

func (e *fixtureEngine) Confined(string) (error, bool) { return nil, true } //nolint:revive // as daemon.LoginEngine has it

func (e *fixtureEngine) SignOut(context.Context, string, string) error { return nil }

func (e *fixtureEngine) Takes(context.Context, string) error { return nil }

func (e *fixtureEngine) Owner(context.Context, string, string, daemon.OwnerQuestion) (daemon.LoginOwner, error) {
	return daemon.LoginOwner{ID: "the person"}, nil
}

func (e *fixtureEngine) File(_ context.Context, harness, account string) (hostworkspace.LoginFile, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	file := e.files[harness+"/"+account]
	if !file.Present {
		return file, hostworkspace.ErrNoLogin
	}
	return file, nil
}

func (e *fixtureEngine) Console(string, string) bool { return false }

func (e *fixtureEngine) Running(context.Context, string, string) ([]string, error) { return nil, nil }

func (e *fixtureEngine) Stop(context.Context, string, string) error { return nil }

func (e *fixtureEngine) DropSignIns(context.Context, string, func(string) bool) error { return nil }

func (e *fixtureEngine) SignIn(_ context.Context, harness, account, _ string, hooks daemon.LoginSignInHooks) (daemon.LoginSignIn, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	address := e.nextURL
	e.nextURL = ""
	if address == "" {
		address = "https://engine.example/oauth/authorize?state=" + randomToken()
	}
	run := &fixtureSignIn{engine: e, key: harness + "/" + account, hooks: hooks, address: address, done: make(chan struct{})}
	if harness == hostworkspace.ClaudeHarness {
		run.code = randomToken()
		e.code = run.code
		return run, nil
	}
	e.device = &fixtureDeviceRun{fixtureSignIn: run}
	return e.device, nil
}

// setURL has the next run print address (LOGIN-5).
func (e *fixtureEngine) setURL(address string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.nextURL = address
}

// codeOf is the code the latest run of harness takes, empty where its runs take none.
func (e *fixtureEngine) codeOf(harness string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if harness != hostworkspace.ClaudeHarness {
		return ""
	}
	return e.code
}

// finish is the person finishing the latest run of Codex at its address (LOGIN-10).
func (e *fixtureEngine) finish(refused bool) error {
	e.mu.Lock()
	run := e.device
	e.mu.Unlock()
	if run == nil {
		return errors.New("no sign-in that ends by itself has started")
	}
	if refused {
		_ = run.finish(errors.New("the engine reports no sign-in"))
		return nil
	}
	return run.finish(nil)
}

// fixtureSignIn is one run of fixtureEngine.
type fixtureSignIn struct {
	engine             *fixtureEngine
	key, address, code string
	hooks              daemon.LoginSignInHooks
	once               sync.Once
	done               chan struct{}
	err                error
}

func (r *fixtureSignIn) URL() string { return r.address }

func (r *fixtureSignIn) Code(code string) error {
	if r.code == "" || code != r.code {
		return r.finish(daemon.ErrCodeRefused)
	}
	return r.finish(nil)
}

func (r *fixtureSignIn) End() { _ = r.finish(errors.New("the sign-in ended")) }

// finish ends the run once, whoever ends it first, and answers its result to all.
func (r *fixtureSignIn) finish(err error) error {
	r.once.Do(func() {
		if err == nil {
			err = r.hooks.Place(func() error {
				r.engine.mu.Lock()
				defer r.engine.mu.Unlock()
				r.engine.files[r.key] = hostworkspace.LoginFile{Present: true, Inode: r.engine.files[r.key].Inode + 1}
				return nil
			})
		}
		r.err = errors.Join(err, r.hooks.Ended(err == nil))
		close(r.done)
	})
	<-r.done
	return r.err
}

// fixtureDeviceRun is a run that ends by itself (LOGIN-10).
type fixtureDeviceRun struct{ *fixtureSignIn }

func (r *fixtureDeviceRun) UserCode() string { return "WXYZ-12345" }

func (r *fixtureDeviceRun) Wait(verifying func()) error {
	<-r.done
	if r.err == nil {
		verifying()
	}
	return r.err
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
// the next sign-in prints, the code a sign-in takes, and the person finishing one that takes none, for
// which `login code` answers an empty one (LOGIN-10).
func (f *fixturePlace) handleLogins(mux *http.ServeMux, done func(http.ResponseWriter, error)) {
	mux.HandleFunc("POST /login/url", func(w http.ResponseWriter, r *http.Request) {
		f.engine.setURL(r.URL.Query().Get("url"))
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
		} else {
			answer.Code = f.engine.codeOf(r.URL.Query().Get("harness"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answer)
	})
	mux.HandleFunc("POST /login/finish", func(w http.ResponseWriter, r *http.Request) {
		refused, err := strconv.ParseBool(r.URL.Query().Get("refused"))
		if err == nil {
			err = f.engine.finish(refused)
		}
		done(w, err)
	})
}
