package daemon

import (
	"cmp"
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
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// ErrSignedOut is an engine's answer that a login folder holds no login it takes.
var ErrSignedOut = errors.New("the engine is not signed in")

// ErrLoginUnsupported is an engine whose installed version takes no login from a login folder.
var ErrLoginUnsupported = errors.New("the engine's version on this PC takes no login from a folder of garam's, and has to be updated")

// ErrNoEngine is an engine that is not installed on the PC.
var ErrNoEngine = errors.New("the engine is not installed on this PC")

// LoginOwner is whose a login is, as its engine says.
type LoginOwner struct {
	// ID is the same for as long as the login is one provider account's.
	ID string
	// Email is what the person knows the account by, empty where the engine named none. It is for the
	// person's eyes: no log line and no error carries it.
	Email string
	// Plan is LoginPersonal or LoginShared, as far as the engine named the plan.
	Plan LoginPlan
	// Usage is what the engine said of the account's usage limits beside it, none where it said nothing.
	// AsOf is not set.
	Usage []accounts.Usage
	// Written is a digest of the login file the answer is of, where whose it is could be another's than the
	// file says. It is set beside an error too where the provider was asked and would not name the owner.
	Written string
}

// LoginPlan is what a login's plan lets its provider account's owner have others decide.
type LoginPlan string

const (
	// LoginPersonal is a plan of one person's, on which the engine was measured to take no settings of an
	// organization, which would apply over a confined session's own (ADR 0115).
	LoginPersonal LoginPlan = "personal"
	// LoginShared is every other plan, one the engine did not name among them.
	LoginShared LoginPlan = "shared"
	// loginUnasked is that of a login in a record of a daemon that did not ask for it, and loginUnknown that
	// of an account with no login the engine said the owner of. Neither is kept.
	loginUnasked LoginPlan = ""
	loginUnknown LoginPlan = "unknown"
)

// LoginEngine runs the engines' own commands on the login folders, each in a sandbox, and knows the
// workspaces that run on them (loginrun.Engines).
type LoginEngine interface {
	// Takes answers ErrLoginUnsupported or ErrNoEngine where the engine here can run on no login folder,
	// and another error where it could not tell.
	Takes(ctx context.Context, harness string) error
	// Confines looks at whether the engine keeps a confined Bot from what CONF-1 does, and answers nil,
	// ErrNotConfined, ErrNoEngine, or another error where it could not be seen. It looks once at each
	// program installed.
	Confines(ctx context.Context, harness string) error
	// Confined is what Confines last answered of the program that is installed now. looked is false where
	// it was not asked of that one. It is quick.
	Confined(harness string) (err error, looked bool)
	// SignOut runs the engine's own logout on the account's login folder, which takes the login back
	// as far as the engine does. An engine with no such command answers nil.
	SignOut(ctx context.Context, harness, account string) error
	// SignIn starts the engine's sign-in to the account. The run has ended well once the new login has
	// the account's place. method is that of v1alpha1.LoginSessionStart.
	SignIn(ctx context.Context, harness, account, method string, hooks LoginSignInHooks) (LoginSignIn, error)
	// Owner is what the engine answers of whose login the account's is. It answers ErrSignedOut where the
	// engine takes no login there, and another error where it could not tell.
	// The provider's refusal is ErrSignedOut and that it was not reached is not, as far as the engine
	// tells them apart.
	Owner(ctx context.Context, harness, account string, ask OwnerQuestion) (LoginOwner, error)
	// File readies the account's login folder and answers the state of its login file, or
	// hostworkspace.ErrNoLogin.
	File(ctx context.Context, harness, account string) (hostworkspace.LoginFile, error)
	// Console reports whether the account's login file is that of a Claude Console account, as the names in
	// its login folder tell. No file is opened.
	Console(harness, account string) bool
	// Running names the Bots whose workspaces run on the account.
	Running(ctx context.Context, harness, account string) ([]string, error)
	// Stop ends every workspace that runs on the account.
	Stop(ctx context.Context, harness, account string) error
	// DropSignIns removes what sign-ins that were killed left of accounts that held does not know.
	DropSignIns(ctx context.Context, harness string, held func(account string) bool) error
}

// OwnerQuestion is what an engine is asked with whose a login is.
type OwnerQuestion struct {
	// Renew has an engine that can renew the login first.
	Renew bool
	// Usage asks an engine that can tell without a task how much of the usage limits is used too.
	Usage bool
}

// LoginSignInHooks are what the guard does as a sign-in ends.
type LoginSignInHooks struct {
	// Place calls put, which gives the new login the account's place, or answers why it may not have it.
	Place func(put func() error) error
	// Ended is called once with whether the new login has the account's place, whoever ended the run and
	// also where SignIn answers an error, and before the run's Code, Wait or End answers.
	Ended func(signedIn bool) error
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
	Owner string `json:"owner,omitempty"`
	// Plan is what the engine's last answer said of it, empty in a record of a daemon that did not ask.
	Plan LoginPlan               `json:"plan,omitempty"`
	File hostworkspace.LoginFile `json:"file"`
	Seen time.Time               `json:"seen,omitzero"`
	// Bots were let run on it since Seen.
	Bots []string `json:"bots,omitempty"`
	// Refused is set once the login was gone or replaced, until the person signs in anew.
	Refused LoginChangeKind `json:"refused,omitempty"`
	// Unlisted is set from a sign-in until the place's account was marked for it.
	Unlisted bool `json:"unlisted,omitempty"`
	// Login is what the person signed in with, kept as long as Unlisted.
	Login accounts.Login `json:"login,omitempty"`
	// Suspect is set once a task failed as one does on a login that is not the owner's, until the engine
	// said whose it is.
	Suspect bool `json:"suspect,omitempty"`
	// Fresh is set from a sign-in until the engine said whose the login is.
	Fresh bool `json:"fresh,omitempty"`
	// Unnamed is set where the provider would not name the owner of a login just signed in to: Owner is
	// then the digest of its file, and the login is the person's as long as the file is that one.
	Unnamed bool `json:"unnamed,omitempty"`
	// Failed is set with Suspect where the provider refused the login itself at a task.
	Failed bool `json:"failed,omitempty"`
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
	// maxLoginChanges is how many changes are kept. The renewals go first, since a Bot can make as many
	// as it likes.
	maxLoginChanges = 500
	// guardHeld is how long a caller waits for a check, which goes on without it.
	guardHeld = 5 * time.Second
	// guardTimeout bounds one check, and guardRetry is how long after one with no answer the engine is
	// not asked again. It holds guardAsks questions of the engine, each of which has a bound of its own
	// (loginrun): a question that is cut short may lose the login it renews.
	guardTimeout = 15 * time.Minute
	guardRetry   = 10 * time.Second
	// guardAsks is how often one check asks whose a login is that changes meanwhile.
	guardAsks = 4
	// guardAgain is how long after an engine refused a login it is asked once more before the login is
	// refused: a Bot's engine may have been renewing it.
	guardAgain = 2 * time.Second
	// guardTrusts is how long a login file that looks as it was is taken for the same. A Bot that keeps
	// the file mapped can change it with neither its inode, its change time nor its size.
	guardTrusts = 10 * time.Minute
	// guardLooks is how long after an engine gave no answer the guard asks again by itself, where no Bot
	// has it ask, and guardDoubted the same of an account in doubt. Two answers missed further apart than
	// guardGap are not one after the other: the PC slept between them.
	guardLooks   = time.Minute
	guardDoubted = 10 * time.Minute
	guardGap     = 5 * time.Minute
	// guardDoubts is how long an engine may give no answer before the person is told that the account may
	// need a sign-in.
	guardDoubts = 10 * time.Minute
	// guardSlow is how long an engine may give no answer before a message that waits for it says so.
	guardSlow = 30 * time.Second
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
	// again, retry, looks and doubts are guardAgain, guardRetry, guardLooks and guardDoubted.
	again, retry, looks, doubts, held time.Duration
	// expire marks an account whose login was refused. It is called with mu held, so that a refusal of the
	// login before a sign-in is not marked after it.
	expire func(harness, account string)
	// named is called with the digest of the account's owner and what the engine said of them, and with
	// neither at a sign-in, and answers whether that is news. It is called with mu held, so that the email
	// of a login before a sign-in is not kept after it.
	named func(harness, account, owner string, said LoginOwner) bool
	// told is called with an engine of whose accounts there is news: a login was refused, or found good
	// for the first time or its email learnt, or came into doubt or out of it. No lock is held.
	told func(harness string)
	// back is called with an engine that answered that a login is good, so a Bot that waited for the answer
	// asks again.
	back func(harness string)

	mu   sync.Mutex
	kept keptLogins
	// checks are the checks under way or that found no answer; signing are the sign-ins under way, and
	// unstopped the refused accounts whose workspaces may still run.
	checks             map[string]*loginCheck
	signing, unstopped map[string]bool
	// unanswered are the accounts of which the engine gives no answer, each looked at again by the guard
	// (looking), and doubted those of which it gave none for guardDoubts.
	unanswered       map[string]missedAnswers
	looking, doubted map[string]bool
	// signIns counts the sign-ins to each account and its removals, and removed are the accounts removed
	// since their last sign-in, of which nothing is kept.
	signIns map[string]int
	removed map[string]bool
	// goods counts how often each account's login was found good or signed in to.
	goods map[string]int
	// unfit are the engines that can run on no login folder now, each asked again by the guard.
	unfit map[string]*unfitEngine
	// fitAsked counts the questions whether an engine takes the place's logins, and fitKnown is the
	// latest of an engine whose answer unfit holds.
	fitAsked int
	fitKnown map[string]int
	// confining are the engines the guard looks at the confinement of until one keeps a Bot confined.
	confining map[string]bool
}

// unfitEngine is why an engine can run on no login folder, and the accounts that were asked of
// meanwhile.
type unfitEngine struct {
	why      error
	accounts map[string]bool
}

// missedAnswers are answers an engine did not give, one after the other.
type missedAnswers struct{ since, last time.Time }

type loginCheck struct {
	began time.Time
	// end has the check ask no more.
	end  context.CancelFunc
	done chan struct{}
	// of is the login the answer is of, and why is why no Bot runs on it, empty where one may. Both are
	// set once done is closed.
	of    *guardedLogin
	why   string
	again time.Time
	// unanswered is set with why where that is for want of the engine's answer.
	unanswered bool
}

// NewLoginGuard reads what the place knows of its logins.
func NewLoginGuard(opts LoginGuardOptions) (*LoginGuard, error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	g := &LoginGuard{opts: opts, expire: func(string, string) {}, named: func(_, _, _ string, _ LoginOwner) bool { return false }, told: func(string) {}, back: func(string) {}, checks: map[string]*loginCheck{}, signing: map[string]bool{}, unstopped: map[string]bool{}, unanswered: map[string]missedAnswers{}, looking: map[string]bool{}, doubted: map[string]bool{}, signIns: map[string]int{}, removed: map[string]bool{}, goods: map[string]int{}, unfit: map[string]*unfitEngine{}, fitKnown: map[string]int{}, confining: map[string]bool{}, again: guardAgain, retry: guardRetry, looks: guardLooks, doubts: guardDoubted, held: guardHeld}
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

// loginLocked is what the guard knows of the login, from now on kept. That of a removed account is not.
func (g *LoginGuard) loginLocked(key string) *guardedLogin {
	if g.removed[key] {
		return &guardedLogin{}
	}
	if g.kept.Logins[key] == nil {
		g.kept.Logins[key] = &guardedLogin{}
	}

	return g.kept.Logins[key]
}

// withOwner calls do with the digest of whose login the account's is, empty where the engine has not said
// since the last sign-in. None is learnt meanwhile.
func (g *LoginGuard) withOwner(harness, account string, do func(owner string) error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if l := g.kept.Logins[harness+"/"+account]; l != nil {
		return do(l.Owner)
	}

	return do("")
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

// Doubted reports whether the engine has not said for guardDoubts whose the account's login is.
func (g *LoginGuard) Doubted(harness, account string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.doubted[harness+"/"+account]
}

// Slow reports whether the engine has not said for guardSlow whose the account's login is.
func (g *LoginGuard) Slow(harness, account string) bool {
	key := harness + "/" + account
	g.mu.Lock()
	defer g.mu.Unlock()
	since := g.unanswered[key].since
	if c := g.checks[key]; since.IsZero() && c != nil && c.again.IsZero() {
		since = c.began
	}

	return g.doubted[key] || !since.IsZero() && g.opts.Now().Sub(since) >= guardSlow
}

// Refused are the harness's accounts whose login was refused and that need a sign-in, each with the Bots
// that could have changed it.
func (g *LoginGuard) Refused(harness string) map[string][]string {
	g.mu.Lock()
	defer g.mu.Unlock()
	refused := map[string][]string{}
	for key, l := range g.kept.Logins {
		if account, ok := strings.CutPrefix(key, harness+"/"); ok && l.Refused != "" {
			refused[account] = slices.Clone(l.Bots)
		}
	}

	return refused
}

// unsure reports whether the Bot ran on the account's login and the engine has yet to say whose that is
// now, asked since a task failed on it or with no answer so far.
func (g *LoginGuard) unsure(harness, account, botName string) bool {
	key := harness + "/" + account
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.kept.Logins[key]
	_, unanswered := g.unanswered[key]

	return l != nil && l.Refused == "" && (l.Suspect || unanswered) && slices.Contains(l.Bots, botName)
}

// unlisted are the harness's accounts that were signed in to and whose mark the place did not write.
func (g *LoginGuard) unlisted(harness string) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var accounts []string
	for key, l := range g.kept.Logins {
		if account, ok := strings.CutPrefix(key, harness+"/"); ok && l.Unlisted {
			accounts = append(accounts, account)
		}
	}

	return accounts
}

// signedInWith is what the person signed in to the unlisted account with, empty where a daemon before did not
// keep it.
func (g *LoginGuard) signedInWith(harness, account string) accounts.Login {
	g.mu.Lock()
	defer g.mu.Unlock()
	if l := g.kept.Logins[harness+"/"+account]; l != nil {
		return l.Login
	}

	return ""
}

// listed notes that the place marked the account for its sign-in.
func (g *LoginGuard) listed(harness, account string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.loginLocked(harness + "/" + account)
	l.Unlisted, l.Login = false, ""

	return g.saveLocked()
}

// forget removes the account by remove and what the guard knows of its login. No sign-in to it that is
// under way gives it a login meanwhile or afterwards.
func (g *LoginGuard) forget(harness, account string, remove func() error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := remove(); err != nil {
		return err
	}
	key := harness + "/" + account
	g.removed[key] = true
	delete(g.kept.Logins, key)
	delete(g.checks, key)
	delete(g.unstopped, key)
	delete(g.unanswered, key)
	delete(g.doubted, key)
	g.signIns[key]++

	return g.saveLocked()
}

// takes asks whether the engine takes the place's logins, and notes the account where it does not: its
// login is looked at once the engine does.
func (g *LoginGuard) takes(ctx context.Context, harness, account string) error {
	g.mu.Lock()
	g.fitAsked++
	asked := g.fitAsked
	g.mu.Unlock()
	err := g.opts.Engine.Takes(ctx, harness)
	unfit := errors.Is(err, ErrLoginUnsupported) || errors.Is(err, ErrNoEngine)
	if err != nil && !unfit {
		return err
	}
	g.mu.Lock()
	if g.fitKnown[harness] > asked {
		// An answer to a later question came first, and says how the engine is now.
		defer g.mu.Unlock()
		u := g.unfit[harness]
		if u == nil {
			return nil
		}
		if account != "" {
			u.accounts[account] = true
		}

		return u.why
	}
	g.fitKnown[harness] = asked
	u := g.unfit[harness]
	news := unfit != (u != nil) || unfit && u.why.Error() != err.Error()
	var waited []string
	switch {
	case !unfit && u != nil:
		waited = slices.Collect(maps.Keys(u.accounts))
		delete(g.unfit, harness)
	case unfit && u == nil:
		u = &unfitEngine{accounts: map[string]bool{}}
		g.unfit[harness] = u
		g.work.Go(func() { g.askFit(harness, u) })
	}
	if unfit {
		u.why = err
		if account != "" {
			u.accounts[account] = true
		}
	}
	g.mu.Unlock()
	if news {
		if unfit {
			g.opts.Logger.Error("no Bot runs on an engine's login here", "harness", harness, "error", err)
		}
		g.told(harness)
	}
	for _, account := range waited {
		g.look(harness, account)
	}

	return err
}

// lookFit has the guard ask whether the engine takes the place's logins, and waits for no answer.
func (g *LoginGuard) lookFit(harness string) {
	g.work.Go(func() { g.askTakes(harness) })
}

func (g *LoginGuard) askTakes(harness string) {
	ctx, cancel := context.WithTimeout(g.ctx, guardTimeout)
	defer cancel()
	if err := g.takes(ctx, harness, ""); err != nil && g.ctx.Err() == nil {
		g.opts.Logger.Debug("an engine takes none of the place's logins now", "harness", harness, "error", err)
	}
}

// unfitted is why the engine can run on no login folder, nil where it can or was not asked.
func (g *LoginGuard) unfitted(harness string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if u := g.unfit[harness]; u != nil {
		return u.why
	}

	return nil
}

// askFit asks an engine that can run on no login folder again until it can: the person installs or
// updates it at any time.
func (g *LoginGuard) askFit(harness string, u *unfitEngine) {
	for wait(g.ctx, g.looks) {
		g.mu.Lock()
		over := g.unfit[harness] != u
		g.mu.Unlock()
		if over {
			return
		}
		g.askTakes(harness)
	}
}

// look has the guard ask about an account no login of which it knows, and waits for no answer.
func (g *LoginGuard) look(harness, account string) {
	g.work.Go(func() { g.Check(g.ctx, harness, account, "") })
}

// Check answers why the Bot does not run on the account's login now, and nothing where it may. It is
// called before each start of a workspace and each piece of work.
func (g *LoginGuard) Check(ctx context.Context, harness, account, botName string) string {
	why, _ := g.checkFor(ctx, harness, account, botName)

	return why
}

// checkFor is Check, and answers too whether the Bot waits for the login itself: for a sign-in, or for the
// engine to say that it is good.
func (g *LoginGuard) checkFor(ctx context.Context, harness, account, botName string) (why string, login bool) {
	if why := g.opts.Held(harness, account); why != "" {
		return why, false
	}
	key := harness + "/" + account
	timer := time.NewTimer(g.held)
	defer timer.Stop()
	for {
		g.mu.Lock()
		removed := g.removed[key]
		g.mu.Unlock()
		if removed {
			return needsSignIn, true
		}
		c := g.ask(harness, account)
		select {
		case <-c.done:
		case <-ctx.Done():
			return beingAsked, true
		case <-timer.C:
			return beingAsked, true
		}
		g.mu.Lock()
		// The answer may be of the login before a sign-in, and says nothing of the one there is now.
		if l := g.kept.Logins[key]; l != nil && l == c.of && (c.why != "" || l.Owner != "" || l.Refused != "") {
			why, login := c.why, c.unanswered || l.Refused != ""
			if why == "" {
				why = g.admitLocked(l, botName)
			}
			g.mu.Unlock()
			return why, login
		}
		if g.checks[key] == c {
			// One that found no answer is kept for a while, and says nothing of this login.
			delete(g.checks, key)
		}
		g.mu.Unlock()
	}
}

// goodsOf is how often the account's login was found good or signed in to, none of a nil guard.
func (g *LoginGuard) goodsOf(harness, account string) int {
	if g == nil {
		return 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.goods[harness+"/"+account]
}

// plan is what the engine said of the plan of the account's login.
func (g *LoginGuard) plan(harness, account string) LoginPlan {
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.kept.Logins[harness+"/"+account]
	if l == nil || l.Owner == "" {
		return loginUnknown
	}

	return l.Plan
}

// asking reports whether the engine is still to say that the account's login is good, never of a nil guard.
func (g *LoginGuard) asking(harness, account string) bool {
	if g == nil {
		return false
	}
	key := harness + "/" + account
	g.mu.Lock()
	defer g.mu.Unlock()
	_, unanswered := g.unanswered[key]

	return unanswered || g.checks[key] != nil
}

// beingAsked is why a Bot waits while a check goes on.
const beingAsked = "the engine is asked whose login it is"

// ask is the check of the account that is under way or found no answer just now, or a new one.
func (g *LoginGuard) ask(harness, account string) *loginCheck {
	key := harness + "/" + account
	g.mu.Lock()
	defer g.mu.Unlock()
	c := g.checks[key]
	if c == nil || !c.again.IsZero() && !g.opts.Now().Before(c.again) {
		ctx, cancel := context.WithTimeout(g.ctx, guardTimeout)
		c = &loginCheck{began: g.opts.Now(), end: cancel, done: make(chan struct{})}
		g.checks[key] = c
		g.work.Go(func() {
			defer cancel()
			of, why, unanswered := g.check(ctx, harness, account)
			news, back := g.answered(harness, account, c, of, why, unanswered)
			if news {
				g.told(harness)
			}
			if back {
				g.back(harness)
			}
		})
	}

	return c
}

// admitLocked notes that the Bot runs on the login l from now on, or answers why it does not.
func (g *LoginGuard) admitLocked(l *guardedLogin, botName string) string {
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

// Admit answers an error unless the Bot's workspace may start on the account's login. It is called while
// no sign-in can change the login: a person may have signed in since the Bot's Check, and whose the new
// login is has to be known before a Bot can change it.
func (g *LoginGuard) Admit(harness, account, botName string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.kept.Logins[harness+"/"+account]
	if l == nil || l.Owner == "" && l.Refused == "" {
		return errors.New("the engine has not said yet whose the login is")
	}
	if why := g.admitLocked(l, botName); why != "" {
		return errors.New(why)
	}

	return nil
}

// signInsTo is how many sign-ins gave the account a login, and removals took it, since the guard was
// made, none where there is no guard.
func (g *LoginGuard) signInsTo(harness, account string) int {
	if g == nil {
		return 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.signIns[harness+"/"+account]
}

// Suspect lets no Bot run on the account's login, on which a task just failed, until the engine said whose
// it is, even where the file looks as it was. The function it answers waits for that and reports whether
// it is the owner's and one the engine takes. It is false too where the person signed in meanwhile, since
// the failure was then the login's before, and once the guard is closed. failed is set where the provider
// refused the login itself: one whose owner it names to nobody has then ended.
func (g *LoginGuard) Suspect(harness, account string, failed bool) (confirm func() bool) {
	key := harness + "/" + account
	g.mu.Lock()
	defer g.mu.Unlock()
	signIns := g.signIns[key]
	// A new one, so that a check under way is not taken for the answer.
	l := *g.loginLocked(key)
	l.Suspect, l.Failed = true, l.Failed || failed
	if !g.removed[key] {
		g.kept.Logins[key] = &l
	}
	if err := g.saveLocked(); err != nil {
		g.opts.Logger.Warn("that a login is to be asked of was not kept", "harness", harness, "account", account, "error", err)
	}

	return func() bool { return g.confirm(harness, account, signIns) }
}

func (g *LoginGuard) confirm(harness, account string, signIns int) bool {
	for {
		why := g.Check(g.ctx, harness, account, "")
		if g.signInsTo(harness, account) != signIns || why == needsSignIn {
			return false
		}
		if why == "" {
			return true
		}
		if !wait(g.ctx, g.retry) {
			return false
		}
	}
}

// answered ends the check c with its answer of the login of, and answers whether the login came into
// doubt by it or out of it, and whether it found the login good.
func (g *LoginGuard) answered(harness, account string, c *loginCheck, of *guardedLogin, why string, unanswered bool) (news, back bool) {
	key := harness + "/" + account
	g.mu.Lock()
	defer g.mu.Unlock()
	defer close(c.done)
	c.of, c.why, c.unanswered = of, why, unanswered
	if g.kept.Logins[key] != of {
		// The account was signed in to or removed meanwhile, or its login came under suspicion.
		if g.checks[key] == c {
			delete(g.checks, key)
		}
		return false, false
	}
	before := g.doubted[key]
	if !unanswered {
		delete(g.checks, key)
		delete(g.unanswered, key)
		delete(g.doubted, key)
		if why == "" {
			g.goods[key]++
		}
		return before, why == ""
	}
	now := g.opts.Now()
	c.again = now.Add(g.retry)
	missed, ok := g.unanswered[key]
	if !ok || c.began.Sub(missed.last) > guardGap {
		missed.since = c.began
	}
	missed.last = now
	g.unanswered[key] = missed
	if !g.looking[key] {
		g.looking[key] = true
		g.work.Go(func() { g.lookAgain(harness, account) })
	}
	if !before && now.Sub(missed.since) < guardDoubts {
		return false, false
	}
	c.why = notConfirmed + ": " + why
	g.doubted[key] = true

	return !before, false
}

// lookAgain asks of an account until the engine answers, though no Bot has work.
func (g *LoginGuard) lookAgain(harness, account string) {
	key := harness + "/" + account
	for {
		g.mu.Lock()
		after := g.looks
		if g.doubted[key] {
			after = g.doubts
		}
		if _, ok := g.unanswered[key]; !ok {
			delete(g.looking, key)
			g.mu.Unlock()
			return
		}
		g.mu.Unlock()
		if !wait(g.ctx, after) {
			return
		}
		g.mu.Lock()
		_, ok := g.unanswered[key]
		g.mu.Unlock()
		if ok {
			g.Check(g.ctx, harness, account, "")
		}
	}
}

// notConfirmed is why the Bots of an account wait whose engine has given no answer for long.
const notConfirmed = "the engine has not said whose login the account holds, and the daemon asks it again"

// needsSignIn is why the Bots of an account wait for the person.
const needsSignIn = "the account needs a sign-in"

// seenLogin is a login as a check found it kept. A sign-in replaces kept, and what the check then finds
// is of the login before.
type seenLogin struct {
	guardedLogin
	kept *guardedLogin
}

// check answers of which login it asked, why no Bot runs on it, and whether that is for want of an
// answer.
func (g *LoginGuard) check(ctx context.Context, harness, account string) (of *guardedLogin, why string, unanswered bool) {
	key := harness + "/" + account
	g.mu.Lock()
	kept := g.loginLocked(key)
	l := seenLogin{guardedLogin: *kept, kept: kept}
	unstopped := g.unstopped[key]
	g.mu.Unlock()
	if l.Refused != "" {
		if unstopped {
			g.stop(ctx, harness, account)
		}
		return l.kept, needsSignIn, false
	}
	if err := g.takes(ctx, harness, account); err != nil {
		if g.unfitted(harness) != nil {
			// A sign-in would not help, so this is no answer that is missing.
			return l.kept, err.Error(), false
		}
		g.opts.Logger.Warn("an engine did not say whether it takes the place's logins", "harness", harness, "error", err)
		return l.kept, "the engine did not answer", true
	}
	owner := l.Owner
	// refused is the file as the engine left it when it refused the login.
	var refused hostworkspace.LoginFile
	// The person's engine made a fresh login a moment ago and no Bot has run on it, so it needs no proof
	// that it can be renewed, and a daemon that ends in the middle of a renewal loses it.
	renew := !l.Fresh || l.Suspect
	// The Bots wait for the usage too, so it is asked for once.
	asked, usage := false, []accounts.Usage(nil)
	for range guardAsks {
		file, err := g.opts.Engine.File(ctx, harness, account)
		if errors.Is(err, hostworkspace.ErrNoLogin) || err == nil && !file.Present {
			why, unanswered = g.refuse(ctx, harness, account, LoginGone, l)
			return l.kept, why, unanswered
		}
		if ctx.Err() != nil {
			// The guard is closed, or the person signed in and what is there now is not this check's.
			return l.kept, beingAsked, true
		}
		if err != nil {
			g.opts.Logger.Warn("a login folder could not be readied", "harness", harness, "account", account, "error", err)
			return l.kept, "the login folder could not be readied", true
		}
		same := l.Owner != "" && file == l.File
		if age := g.opts.Now().Sub(l.Seen); same && l.Plan != "" && !l.Suspect && age >= 0 && age < guardTrusts {
			return l.kept, "", false
		}
		// A login that looks as it was is asked of often, and each renewal ends the one before it.
		said, err := g.opts.Engine.Owner(ctx, harness, account, OwnerQuestion{Renew: renew && !same, Usage: !asked})
		asked = true
		written, unnamed := g.digest(harness, "written\x00"+said.Written), err != nil && said.Written != ""
		switch {
		case !unnamed:
		case !l.Failed && (l.Fresh && (owner == "" || owner == written) || l.Unnamed && l.Owner == written):
			// No Bot ran on a fresh one yet, and the other is what the sign-in left, to the letter.
			err = nil
		case l.Unnamed:
			// Nothing tells a renewal from another's login.
			err = ErrSignedOut
		}
		if errors.Is(err, ErrSignedOut) {
			if file == refused {
				why, unanswered = g.refuse(ctx, harness, account, LoginGone, l)
				return l.kept, why, unanswered
			}
			// An engine may have renewed the login it then refused.
			if refused, err = g.opts.Engine.File(ctx, harness, account); err != nil || !wait(ctx, g.again) {
				return l.kept, "the engine is asked whose login it is", true
			}
			continue
		}
		if err != nil {
			g.opts.Logger.Warn("an engine did not say whose login it runs on", "harness", harness, "account", account, "error", err)
			return l.kept, "the engine did not answer whose login it is", true
		}
		renew = false
		digest := g.digest(harness, said.ID)
		switch {
		case unnamed:
			digest = written
		case said.Written != "" && owner == written:
			// The provider names now whose the login is that was the person's by its file.
			owner = digest
		}
		if owner == "" {
			owner = digest
		}
		if digest != owner {
			why, unanswered = g.refuse(ctx, harness, account, LoginReplaced, l)
			return l.kept, why, unanswered
		}
		if len(said.Usage) > 0 {
			usage = said.Usage
		}
		said.Usage = usage
		// Only a file that was the same before the question and after it is known to be the owner's.
		after, err := g.opts.Engine.File(ctx, harness, account)
		if err != nil || after != file {
			continue
		}

		return g.accept(ctx, harness, account, owner, said, file, l)
	}

	return l.kept, "the login changes while the engine is asked whose it is", true
}

// wait waits for d, and answers false where ctx ends first.
func wait(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func (g *LoginGuard) digest(harness, said string) string {
	mac := hmac.New(sha256.New, []byte(g.kept.Key))
	mac.Write([]byte(harness + "\x00" + said))

	return hex.EncodeToString(mac.Sum(nil))
}

// accept keeps the file as the owner's, of whom the engine said so much, and answers as check.
func (g *LoginGuard) accept(ctx context.Context, harness, account, owner string, said LoginOwner, file hostworkspace.LoginFile, was seenLogin) (*guardedLogin, string, bool) {
	running, err := g.opts.Engine.Running(ctx, harness, account)
	if err != nil {
		return was.kept, "the place cannot tell what runs on the login", true
	}
	of, news, why := g.keep(harness, account, owner, said, file, was, running)
	if why != "" {
		return was.kept, why, true
	}
	if was.Owner == "" || news {
		g.told(harness)
	}

	return of, "", false
}

// keep writes the login down and answers it as kept and whether what was said of its owner is news, or why it could not.
func (g *LoginGuard) keep(harness, account, owner string, said LoginOwner, file hostworkspace.LoginFile, was seenLogin, running []string) (of *guardedLogin, news bool, why string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := harness + "/" + account
	if g.kept.Logins[key] != was.kept {
		return nil, false, "the login was signed in to or came under suspicion meanwhile"
	}
	before := slices.Clone(g.kept.Changes)
	if was.Owner != "" && file != was.File {
		g.changedLocked(harness, account, LoginRenewed, was.guardedLogin, running)
	}
	// The account may have been listed, and a Bot admitted, since the check read them.
	bots := slices.Clone(running)
	for _, name := range was.kept.Bots {
		if !slices.Contains(was.Bots, name) && !slices.Contains(bots, name) {
			bots = append(bots, name)
		}
	}
	g.kept.Logins[key] = &guardedLogin{Owner: owner, Plan: cmp.Or(said.Plan, LoginShared), File: file, Seen: g.opts.Now(), Bots: bots, Unlisted: was.kept.Unlisted, Login: was.kept.Login, Unnamed: said.ID == ""}
	if err := g.saveLocked(); err != nil {
		g.kept.Logins[key], g.kept.Changes = was.kept, before
		return nil, false, "the place cannot keep whose login it is: " + err.Error()
	}

	planned := was.Plan != g.kept.Logins[key].Plan

	return g.kept.Logins[key], g.named(harness, account, owner, said) || planned, ""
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
	if !was.Seen.IsZero() || kind == LoginReplaced {
		l := g.loginLocked(key)
		change := g.changedLocked(harness, account, kind, was.guardedLogin, running)
		l.Refused, l.Bots = kind, change.Bots
		if err := g.saveLocked(); err != nil {
			g.opts.Logger.Error("the change of a login was not kept", "harness", harness, "account", account, "error", err)
		}
		g.opts.Logger.Error("an engine account's login is gone or another account's, and needs a new sign-in",
			"harness", harness, "account", account, "change", string(kind), "since", change.Since, "ran", change.Bots)
	}
	g.expire(harness, account)
	g.unstopped[key] = true
	g.mu.Unlock()
	g.stop(ctx, harness, account)
	g.told(harness)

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
	for len(g.kept.Changes) > maxLoginChanges {
		oldest := 0
		for _, kind := range []LoginChangeKind{LoginRenewed, LoginSignedIn} {
			if i := slices.IndexFunc(g.kept.Changes, func(c LoginChange) bool { return c.Kind == kind }); i >= 0 {
				oldest = i
				break
			}
		}
		g.kept.Changes = slices.Delete(g.kept.Changes, oldest, oldest+1)
	}

	return change
}

// signIn runs the engine's sign-in to the account. held answers whether the place still holds the
// account, and is asked with the guard locked. ended is called once with whether the new login has the
// account's place, before the run's Code, Wait or End answers. The caller holds no lock that ended takes.
func (g *LoginGuard) signIn(ctx context.Context, harness, account, method string, held func() bool, ended func(signedIn bool) error) (LoginSignIn, error) {
	key := harness + "/" + account
	g.mu.Lock()
	if g.signing[key] {
		g.mu.Unlock()
		return nil, errors.New("a sign-in to the account is under way")
	}
	g.signing[key] = true
	g.mu.Unlock()
	if err := g.takes(ctx, harness, account); err != nil && g.unfitted(harness) != nil {
		g.mu.Lock()
		delete(g.signing, key)
		g.mu.Unlock()
		return nil, errors.Join(err, ended(false))
	}

	return g.opts.Engine.SignIn(ctx, harness, account, method, LoginSignInHooks{
		Place: func(put func() error) error {
			g.mu.Lock()
			defer g.mu.Unlock()
			if !held() {
				return errors.New("the account was removed while it was signed in to")
			}
			if err := put(); err != nil {
				return err
			}
			login := accounts.LoginSubscription
			if method == v1alpha1.MethodConsole {
				login = accounts.LoginConsole
			}
			g.signedInLocked(harness, account, login)

			return nil
		},
		Ended: func(signedIn bool) error {
			// No refusal comes between the account's mark and the end of its sign-in.
			defer func() {
				g.mu.Lock()
				defer g.mu.Unlock()
				delete(g.signing, key)
				if signedIn {
					// So that the person sees whose account it is before a Bot has work on it.
					g.look(harness, account)
				}
			}()

			return ended(signedIn)
		},
	})
}

// signedInLocked notes that the person's new login has the account's place. One that is not kept is
// another's to the next daemon, which asks for a sign-in again.
func (g *LoginGuard) signedInLocked(harness, account string, login accounts.Login) {
	key := harness + "/" + account
	g.changedLocked(harness, account, LoginSignedIn, guardedLogin{}, nil)
	if c := g.checks[key]; c != nil {
		// It asks of the login before, and would ask the engine to renew the new one.
		c.end()
		delete(g.checks, key)
	}
	delete(g.unstopped, key)
	delete(g.unanswered, key)
	delete(g.doubted, key)
	g.signIns[key]++
	g.goods[key]++
	delete(g.removed, key)
	g.kept.Logins[key] = &guardedLogin{Seen: g.opts.Now(), Unlisted: true, Login: login, Fresh: true}
	g.named(harness, account, "", LoginOwner{})
	if err := g.saveLocked(); err != nil {
		g.opts.Logger.Error("a sign-in was not kept", "harness", harness, "account", account, "error", err)
	}
}
