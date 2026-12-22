package daemon

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// ErrSignedOut is an engine's answer that a login folder holds no login it takes.
var ErrSignedOut = errors.New("the engine is not signed in")

// LoginEngine runs the engines' own commands on the login folders, each in a sandbox, and knows the
// workspaces that run on them (loginrun.Engines).
type LoginEngine interface {
	// SignIn starts the engine's sign-in to the account. The run has ended well once the new login has
	// the account's place.
	SignIn(ctx context.Context, harness, account string) (LoginSignIn, error)
	// Owner is what the engine answers of whose login the account's is, the same for as long as it is
	// one provider account's. renew has an engine that can renew the login first. It answers
	// ErrSignedOut where the engine takes no login there, and another error where it could not tell.
	Owner(ctx context.Context, harness, account string, renew bool) (string, error)
	// File readies the account's login folder and answers the state of its login file, or
	// hostworkspace.ErrNoLogin.
	File(ctx context.Context, harness, account string) (hostworkspace.LoginFile, error)
	// Running names the Bots whose workspaces run on the account.
	Running(ctx context.Context, harness, account string) ([]string, error)
	// Stop ends every workspace that runs on the account.
	Stop(ctx context.Context, harness, account string) error
}

// LoginChangeKind is what a change of a login was.
type LoginChangeKind string

// The kinds of LoginChange.
const (
	// LoginSignedIn is a sign-in of the person's.
	LoginSignedIn LoginChangeKind = "signedIn"
	// LoginRenewed is a login file that changed and is still the account's.
	LoginRenewed LoginChangeKind = "renewed"
	// LoginGone is a login that is no longer there or that the engine no longer takes.
	LoginGone LoginChangeKind = "gone"
	// LoginReplaced is the login of another provider account.
	LoginReplaced LoginChangeKind = "replaced"
)

// LoginChange is one change of an account's login the daemon saw. It names every Bot that could have
// made it, and so no one Bot where there are more.
type LoginChange struct {
	At      time.Time       `json:"at"`
	Harness string          `json:"harness"`
	Account string          `json:"account"`
	Kind    LoginChangeKind `json:"kind"`
	// Since is when the login was last seen as it was, zero where it was not.
	Since time.Time `json:"since,omitzero"`
	// Bots ran on the account between Since and At.
	Bots []string `json:"bots,omitempty"`
}

// guardedLogin is what the place keeps of one account's login.
type guardedLogin struct {
	// Owner is the keyed digest of the engine's answer of whose login it is, empty until it answered
	// after a sign-in.
	Owner string                  `json:"owner,omitempty"`
	File  hostworkspace.LoginFile `json:"file"`
	Seen  time.Time               `json:"seen,omitzero"`
	// Bots were let run on it since Seen.
	Bots []string `json:"bots,omitempty"`
	// Refused is set once the login was gone or replaced, until the person signs in anew.
	Refused LoginChangeKind `json:"refused,omitempty"`
}

// keptLogins is the guard's file.
type keptLogins struct {
	// Key keys the digests, so that they tell nobody whose login it was.
	Key     string                   `json:"key"`
	Logins  map[string]*guardedLogin `json:"logins,omitempty"`
	Changes []LoginChange            `json:"changes,omitempty"`
}

const (
	guardFile = "logins.json"
	// maxLoginChanges is how many changes are kept, the latest.
	maxLoginChanges = 500
	// guardHeld is how long a caller waits for a check, which goes on without it.
	guardHeld = 5 * time.Second
	// guardTimeout bounds one check, and guardRetry is how long after one with no answer the engine is
	// not asked again.
	guardTimeout = 90 * time.Second
	guardRetry   = 10 * time.Second
	// guardAsks is how often one check asks whose a login is that changes meanwhile.
	guardAsks = 4
)

// LoginGuardOptions configure a LoginGuard.
type LoginGuardOptions struct {
	// StateDir is the place's state folder.
	StateDir string
	Engine   LoginEngine
	// Held answers why an account has no login folder yet (LoginMoves.Held).
	Held func(harness, account string) string
	Now  func() time.Time
	// Logger is where a login that is gone or replaced is said. Nil, slog.Default.
	Logger *slog.Logger
}

// LoginGuard lets a Bot run on a login only while it is the login the person signed in to (bot ADR
// 0109). A Bot may delete the login it shares or put another account's there. The guard opens no
// login: it asks the engine whose one is after the file changed, and where it is gone or another's,
// it stops every Bot of the account and lets none run until the person signs in.
type LoginGuard struct {
	opts   LoginGuardOptions
	ctx    context.Context
	cancel context.CancelFunc
	work   sync.WaitGroup
	// told is called with an account whose login was found good for the first time, or was refused and
	// needs a sign-in, and with no lock held.
	told func(harness, account string, refused bool)

	mu   sync.Mutex
	kept keptLogins
	// checks are the checks under way or that found no answer; signing are the sign-ins under way, and
	// unstopped the refused accounts whose workspaces may still run.
	checks             map[string]*loginCheck
	signing, unstopped map[string]bool
}

type loginCheck struct {
	done chan struct{}
	// why is set once done is closed: why no Bot runs on the login, empty where one may.
	why   string
	again time.Time
}

// NewLoginGuard reads what the place knows of its logins.
func NewLoginGuard(opts LoginGuardOptions) (*LoginGuard, error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	g := &LoginGuard{opts: opts, told: func(string, string, bool) {}, checks: map[string]*loginCheck{}, signing: map[string]bool{}, unstopped: map[string]bool{}}
	raw, err := os.ReadFile(g.path())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		key := make([]byte, sha256.Size)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		g.kept.Key = hex.EncodeToString(key)
	case err != nil:
		return nil, fmt.Errorf("what the place knows of its logins: %w", err)
	default:
		if err := json.Unmarshal(raw, &g.kept); err != nil {
			return nil, fmt.Errorf("what the place knows of its logins, %s: %w", g.path(), err)
		}
		if g.kept.Key == "" {
			return nil, fmt.Errorf("what the place knows of its logins, %s, has no key", g.path())
		}
	}
	if g.kept.Logins == nil {
		g.kept.Logins = map[string]*guardedLogin{}
	}
	g.ctx, g.cancel = context.WithCancel(context.Background())

	return g, nil
}

// Close ends the checks under way.
func (g *LoginGuard) Close() error {
	g.cancel()
	g.work.Wait()

	return nil
}

func (g *LoginGuard) path() string { return filepath.Join(AccountsDir(g.opts.StateDir), guardFile) }

func (g *LoginGuard) saveLocked() error {
	raw, err := json.Marshal(g.kept)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(g.path()), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(g.path()+".tmp", raw, 0o600); err != nil {
		return err
	}

	return os.Rename(g.path()+".tmp", g.path())
}

func (g *LoginGuard) loginLocked(key string) *guardedLogin {
	if g.kept.Logins[key] == nil {
		g.kept.Logins[key] = &guardedLogin{}
	}

	return g.kept.Logins[key]
}

// Changes are the changes of the logins the daemon saw, the oldest first.
func (g *LoginGuard) Changes() []LoginChange {
	g.mu.Lock()
	defer g.mu.Unlock()

	return slices.Clone(g.kept.Changes)
}

// SignedInOnce reports whether the account has had a login at this place.
func (g *LoginGuard) SignedInOnce(harness, account string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.kept.Logins[harness+"/"+account]

	return l != nil && (l.Owner != "" || l.Refused != "" || !l.Seen.IsZero())
}

// look has the guard ask about an account no login of which it knows, and waits for no answer.
func (g *LoginGuard) look(harness, account string) {
	g.work.Go(func() { g.Check(g.ctx, harness, account, "") })
}

// Check answers why the Bot does not run on the account's login now, and nothing where it may. It is
// called before each start of a workspace and each piece of work.
func (g *LoginGuard) Check(ctx context.Context, harness, account, botName string) string {
	if why := g.opts.Held(harness, account); why != "" {
		return why
	}
	key := harness + "/" + account
	g.mu.Lock()
	c := g.checks[key]
	if c == nil || !c.again.IsZero() && !g.opts.Now().Before(c.again) {
		c = &loginCheck{done: make(chan struct{})}
		g.checks[key] = c
		g.work.Go(func() {
			ctx, cancel := context.WithTimeout(g.ctx, guardTimeout)
			defer cancel()
			why, unanswered := g.check(ctx, harness, account)
			g.mu.Lock()
			defer g.mu.Unlock()
			c.why = why
			if unanswered {
				c.again = g.opts.Now().Add(guardRetry)
			} else if g.checks[key] == c {
				delete(g.checks, key)
			}
			close(c.done)
		})
	}
	g.mu.Unlock()
	timer := time.NewTimer(guardHeld)
	defer timer.Stop()
	select {
	case <-c.done:
	case <-ctx.Done():
		return "the engine is asked whose login it is"
	case <-timer.C:
		return "the engine is asked whose login it is"
	}
	if c.why != "" {
		return c.why
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.loginLocked(key)
	if l.Refused != "" {
		return needsSignIn
	}
	if botName != "" && !slices.Contains(l.Bots, botName) {
		l.Bots = append(l.Bots, botName)
		if err := g.saveLocked(); err != nil {
			l.Bots = l.Bots[:len(l.Bots)-1]
			return "the place cannot keep what runs on the login: " + err.Error()
		}
	}

	return ""
}

// needsSignIn is why the Bots of an account wait for the person.
const needsSignIn = "the account needs a sign-in"

// seenLogin is a login as a check found it kept. A sign-in replaces kept, and what the check then finds
// is of the login before.
type seenLogin struct {
	guardedLogin
	kept *guardedLogin
}

// check answers why no Bot runs on the login, and whether that is for want of an answer.
func (g *LoginGuard) check(ctx context.Context, harness, account string) (why string, unanswered bool) {
	key := harness + "/" + account
	g.mu.Lock()
	l := seenLogin{guardedLogin: *g.loginLocked(key), kept: g.loginLocked(key)}
	unstopped := g.unstopped[key]
	g.mu.Unlock()
	if l.Refused != "" {
		if unstopped {
			g.stop(ctx, harness, account)
		}
		return needsSignIn, false
	}
	owner := l.Owner
	for ask := range guardAsks {
		file, err := g.opts.Engine.File(ctx, harness, account)
		if errors.Is(err, hostworkspace.ErrNoLogin) || err == nil && !file.Present {
			return g.refuse(ctx, harness, account, LoginGone, l)
		}
		if err != nil {
			g.opts.Logger.Warn("a login folder could not be readied", "harness", harness, "account", account, "error", err)
			return "the login folder could not be readied", true
		}
		if l.Owner != "" && file == l.File {
			return "", false
		}
		said, err := g.opts.Engine.Owner(ctx, harness, account, ask == 0)
		if errors.Is(err, ErrSignedOut) {
			return g.refuse(ctx, harness, account, LoginGone, l)
		}
		if err != nil {
			g.opts.Logger.Warn("an engine did not say whose login it runs on", "harness", harness, "account", account, "error", err)
			return "the engine did not answer whose login it is", true
		}
		digest := g.digest(harness, said)
		if owner == "" {
			owner = digest
		}
		if digest != owner {
			return g.refuse(ctx, harness, account, LoginReplaced, l)
		}
		// Only a file that was the same before the question and after it is known to be the owner's.
		after, err := g.opts.Engine.File(ctx, harness, account)
		if err != nil || after != file {
			continue
		}

		return g.accept(ctx, harness, account, owner, file, l)
	}

	return "the login changes while the engine is asked whose it is", true
}

func (g *LoginGuard) digest(harness, said string) string {
	mac := hmac.New(sha256.New, []byte(g.kept.Key))
	mac.Write([]byte(harness + "\x00" + said))

	return hex.EncodeToString(mac.Sum(nil))
}

// accept keeps the file as the owner's.
func (g *LoginGuard) accept(ctx context.Context, harness, account, owner string, file hostworkspace.LoginFile, was seenLogin) (string, bool) {
	running, err := g.opts.Engine.Running(ctx, harness, account)
	if err != nil {
		return "the place cannot tell what runs on the login", true
	}
	if why := g.keep(harness, account, owner, file, was, running); why != "" {
		return why, true
	}
	if was.Owner == "" {
		g.told(harness, account, false)
	}

	return "", false
}

// keep writes the login down, and answers why it could not.
func (g *LoginGuard) keep(harness, account, owner string, file hostworkspace.LoginFile, was seenLogin, running []string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := harness + "/" + account
	if g.kept.Logins[key] != was.kept {
		return "the account was signed in to meanwhile"
	}
	before := slices.Clone(g.kept.Changes)
	if was.Owner != "" {
		g.changedLocked(harness, account, LoginRenewed, was.guardedLogin, running)
	}
	g.kept.Logins[key] = &guardedLogin{Owner: owner, File: file, Seen: g.opts.Now(), Bots: running}
	if err := g.saveLocked(); err != nil {
		g.kept.Logins[key], g.kept.Changes = was.kept, before
		return "the place cannot keep whose login it is: " + err.Error()
	}

	return ""
}

// refuse lets no Bot run on the login until the person signs in, and stops those that do. A login that
// changes while the person signs in is not judged.
func (g *LoginGuard) refuse(ctx context.Context, harness, account string, kind LoginChangeKind, was seenLogin) (string, bool) {
	key := harness + "/" + account
	running, err := g.opts.Engine.Running(ctx, harness, account)
	if err != nil {
		g.opts.Logger.Warn("the workspaces of a login could not be listed", "harness", harness, "account", account, "error", err)
	}
	g.mu.Lock()
	if g.signing[key] || g.kept.Logins[key] != was.kept {
		g.mu.Unlock()
		return "a sign-in to the account is under way", true
	}
	if was.Owner != "" || kind == LoginReplaced {
		l := g.loginLocked(key)
		l.Refused = kind
		change := g.changedLocked(harness, account, kind, was.guardedLogin, running)
		if err := g.saveLocked(); err != nil {
			g.opts.Logger.Error("the change of a login was not kept", "harness", harness, "account", account, "error", err)
		}
		g.opts.Logger.Error("an engine account's login is gone or another account's, and needs a new sign-in",
			"harness", harness, "account", account, "change", string(kind), "since", change.Since, "ran", change.Bots)
	}
	g.unstopped[key] = true
	g.mu.Unlock()
	g.stop(ctx, harness, account)
	g.told(harness, account, true)

	return needsSignIn, false
}

// stop ends the workspaces of a refused account, and is tried again at the next check where one stays.
func (g *LoginGuard) stop(ctx context.Context, harness, account string) {
	if err := g.opts.Engine.Stop(ctx, harness, account); err != nil {
		g.opts.Logger.Error("a workspace on a refused login was not stopped", "harness", harness, "account", account, "error", err)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.unstopped, harness+"/"+account)
}

func (g *LoginGuard) changedLocked(harness, account string, kind LoginChangeKind, was guardedLogin, running []string) LoginChange {
	bots := slices.Concat(g.loginLocked(harness+"/"+account).Bots, running)
	slices.Sort(bots)
	change := LoginChange{At: g.opts.Now(), Harness: harness, Account: account, Kind: kind, Since: was.Seen, Bots: slices.Compact(bots)}
	g.kept.Changes = append(g.kept.Changes, change)
	if over := len(g.kept.Changes) - maxLoginChanges; over > 0 {
		g.kept.Changes = slices.Delete(g.kept.Changes, 0, over)
	}

	return change
}

// signIn runs the engine's sign-in to the account. ended is called once with whether the new login has
// the account's place, before the run's Code or Wait answers.
func (g *LoginGuard) signIn(ctx context.Context, harness, account string, ended func(signedIn bool) error) (LoginSignIn, error) {
	key := harness + "/" + account
	g.mu.Lock()
	if g.signing[key] {
		g.mu.Unlock()
		return nil, errors.New("a sign-in to the account is under way")
	}
	g.signing[key] = true
	g.mu.Unlock()
	run := &guardedSignIn{}
	run.end = func(signedIn bool) error {
		// End is called with the service locked, which ended waits for, so the second caller waits for none.
		if !run.ended.CompareAndSwap(false, true) {
			return nil
		}
		g.mu.Lock()
		delete(g.signing, key)
		delete(g.checks, key)
		var err error
		if signedIn {
			g.changedLocked(harness, account, LoginSignedIn, guardedLogin{}, nil)
			delete(g.unstopped, key)
			g.kept.Logins[key] = &guardedLogin{Seen: g.opts.Now()}
			err = g.saveLocked()
		}
		g.mu.Unlock()

		return errors.Join(err, ended(signedIn))
	}
	engineRun, err := g.opts.Engine.SignIn(ctx, harness, account)
	if err != nil {
		return nil, errors.Join(err, run.end(false))
	}
	run.LoginSignIn = engineRun
	if device, ok := engineRun.(LoginDeviceSignIn); ok {
		return &guardedDeviceSignIn{guardedSignIn: run, device: device}, nil
	}

	return run, nil
}

// guardedSignIn is a sign-in whose end the guard learns of.
type guardedSignIn struct {
	LoginSignIn
	ended atomic.Bool
	end   func(signedIn bool) error
}

// Code hands the engine the code and answers once the new login has the account's place.
func (r *guardedSignIn) Code(code string) error {
	if err := r.LoginSignIn.Code(code); err != nil {
		return errors.Join(err, r.end(false))
	}

	return r.end(true)
}

func (r *guardedSignIn) End() {
	r.LoginSignIn.End()
	_ = r.end(false)
}

type guardedDeviceSignIn struct {
	*guardedSignIn
	device LoginDeviceSignIn
}

func (r *guardedDeviceSignIn) UserCode() string { return r.device.UserCode() }

func (r *guardedDeviceSignIn) Wait(verifying func()) error {
	if err := r.device.Wait(verifying); err != nil {
		return errors.Join(err, r.end(false))
	}

	return r.end(true)
}
