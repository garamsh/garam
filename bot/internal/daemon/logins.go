package daemon

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// LoginHarness is one harness whose login the place keeps (LOGIN-1): a check of the place's store, the
// harness's minimal authenticated call with the store's token, and the harness's own sign-in run
// (LOGIN-2, LOGIN-4). The daemon injects the real one, which runs the harness in its image (ADR 0058);
// the conformance fixture injects a stand-in.
type LoginHarness interface {
	// Harness is the harness's name, as interface 2 names it, such as "claude-code".
	Harness() string
	// Check reads the place's store alone, with no network and no use of the account: whether it
	// holds a token of the harness's shape, and the token's digest (LOGIN-2). Its Verdict is
	// VerdictNone. An error means the check failed.
	Check(ctx context.Context) (LoginFinding, error)
	// Verify makes one minimal authenticated call of the harness with the store's token and reports
	// what the provider answered (LOGIN-2). An error means the call could not be made.
	Verify(ctx context.Context) (LoginFinding, error)
	// SignIn starts the harness's own login and answers the address the harness printed (LOGIN-4,
	// LOGIN-5). An error means no session started.
	SignIn(ctx context.Context) (LoginSignIn, error)
}

// LoginAccountHarness is a harness that can also sign in a further account of its engine (ACCT-5):
// its device sign-in hands the verified login to keep instead of writing the place's store.
type LoginAccountHarness interface {
	LoginHarness
	// SignInAccount is SignIn for an account: the run it answers is a LoginDeviceSignIn whose Wait
	// calls keep with the folder of the verified login files and answers an empty digest.
	SignInAccount(ctx context.Context, keep func(dir string) error) (LoginSignIn, error)
}

// LoginSignIn is one running sign-in (LOGIN-4).
type LoginSignIn interface {
	// URL is the address the harness printed (LOGIN-5).
	URL() string
	// Code hands the harness the code the person pasted, verifies the token the harness prints with
	// the harness's authenticated call and writes it to the place's store, answering the token's
	// digest (LOGIN-4, LOGIN-6). An error leaves the store as it was; its text is display text that
	// carries no part of the harness's output (LOGIN-7).
	Code(code string) (digest string, err error)
	// End ends the run and answers true, leaving the store as it was, unless the run has begun
	// writing the store: then it answers false, and the session ends as the write does (LOGIN-8).
	End() bool
}

// LoginDeviceSignIn is a sign-in whose person types a code the harness shows at its address, and
// that ends by itself once they do (LOGIN-10): no code comes back to the daemon, so POST
// .../session/code is not for it.
type LoginDeviceSignIn interface {
	LoginSignIn
	// UserCode is the code the person types at URL.
	UserCode() string
	// Wait blocks until the person has authorised or the run ends. It calls verifying once the
	// harness holds the login and the daemon verifies it with the harness's authenticated call, and
	// then writes the verified login to the place's store and answers its digest, as Code does. An
	// error leaves the store as it was; its text is display text (LOGIN-7).
	Wait(verifying func()) (digest string, err error)
}

// LoginToken is what the place's store holds (LOGIN-2).
type LoginToken int

const (
	// TokenNone is a store that holds no token.
	TokenNone LoginToken = iota
	// TokenMalformed is a store whose token is not of the harness's shape.
	TokenMalformed
	// TokenPresent is a store that holds a token of the harness's shape.
	TokenPresent
)

// LoginVerdict is what the harness's authenticated call found of a token (LOGIN-2).
type LoginVerdict int

const (
	// VerdictNone is a finding no call was made for.
	VerdictNone LoginVerdict = iota
	// VerdictVerified is a call the provider answered.
	VerdictVerified
	// VerdictRefused is a call the provider refused the token for.
	VerdictRefused
	// VerdictInconclusive is a call that reached no verdict, as one that could not reach the provider.
	VerdictInconclusive
)

// LoginFinding is what a check or a verification found of the place's store (LOGIN-2). It carries no
// part of the token: Digest is the token's SHA-256, which tells one token from another.
type LoginFinding struct {
	Token   LoginToken
	Digest  string
	Verdict LoginVerdict
	// Reason says why a call reached no verdict, as display text: it names the cause, such as the
	// provider's error status and type or a call that ran out of time, and carries no part of the token
	// or of the harness's other output (LOGIN-7). It is empty for a verdict.
	Reason string
}

// VerifyEvery is the longest a signed-in login goes without an authenticated call of the harness
// (LOGIN-2): a call uses the owner's subscription, so it is made seldom.
const VerifyEvery = 12 * time.Hour

// failedTaskVerifyGap is the shortest time between two verifications a subscription Bot's failed task
// asks for (LOGIN-2).
const failedTaskVerifyGap = 10 * time.Minute

// login is one harness's login at the place (LOGIN-1). The credential is never here: it stays in the
// place's store, which the daemon reaches only through the harness's own runs (LOGIN-7, ADR 0058).
type login struct {
	v1alpha1.Login
	// harness is the harness's own check and sign-in (LOGIN-2, LOGIN-4).
	harness LoginHarness
	// run is the running sign-in, nil when none runs (LOGIN-4).
	run LoginSignIn
	// stop ends the start of a Bot's session that is still waiting for its address; nil otherwise.
	stop context.CancelFunc
	// decided is the digest of the token the last verification reached a verdict on, and decidedAt
	// when: a check that finds another token in the store has it verified (LOGIN-2).
	decided   string
	decidedAt time.Time
	// verifiedAt is when the store's token was last verified, zero when it was not since the start.
	verifiedAt time.Time
	// verifyDue has the next tick verify the login; lastVerify is when the last verification ran.
	verifyDue  bool
	lastVerify time.Time
}

// active says whether a session still runs: starting, waiting for its code or verifying it (LOGIN-4).
func active(session *v1alpha1.LoginSession) bool {
	if session == nil {
		return false
	}
	switch session.State {
	case v1alpha1.SessionStarting, v1alpha1.SessionWaitingForCode, v1alpha1.SessionVerifying:
		return true
	}
	return false
}

// ErrClaudeSignIn is the answer to a sign-in session of Claude at a place that runs none: it has no
// ClaudeSigner, so it keeps no Claude account folder to sign in to (bot ADR 0077).
var ErrClaudeSignIn = fmt.Errorf("%w: this place keeps no Claude account folder to sign in to, so it runs no Claude sign-in", ErrInvalidRequest)

// loginLocked is the login of a harness, or ErrNotFound (LOGIN-1). s.mu is held.
func (s *service) loginLocked(harness string) (*login, error) {
	s.ageLoginsLocked()
	l, ok := s.logins[harness]
	if !ok {
		return nil, fmt.Errorf("%w: the place keeps no login for harness %s", ErrNotFound, harness)
	}
	return l, nil
}

// sessionLoginLocked is loginLocked, except that where bots is true a place that keeps no `claude-code`
// login and signs Bots in serves their sessions on a login it does not keep (LOGIN-11): a Bot signs in
// inside its workspace and needs no Claude account of the PC. s.mu is held.
func (s *service) sessionLoginLocked(harness string, bots bool) (*login, error) {
	l, err := s.loginLocked(harness)
	if err != nil && bots && s.signer != nil && harness == hostworkspace.ClaudeHarness && errors.Is(err, ErrNotFound) {
		return &login{Login: v1alpha1.Login{Harness: harness, State: v1alpha1.LoginUnknown, Message: claudeLoginMessage}}, nil
	}
	return l, err
}

// Logins lists the place's logins, sorted by harness (LOGIN-1).
func (s *service) Logins() []v1alpha1.Login {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ageLoginsLocked()
	logins := make([]v1alpha1.Login, 0, len(s.logins))
	for _, name := range slices.Sorted(maps.Keys(s.logins)) {
		logins = append(logins, s.viewLocked(s.logins[name]))
	}
	return logins
}

// Login is one login (LOGIN-1).
func (s *service) Login(harness string) (v1alpha1.Login, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.sessionLoginLocked(harness, true)
	if err != nil {
		return v1alpha1.Login{}, err
	}
	return s.viewLocked(l), nil
}

// updateSessionLocked replaces l's session with a changed copy of it. A session a reader holds, from
// Login or Logins or the HTTP handler encoding one after s.mu is released, is never written to: each
// transition makes a new value. s.mu is held.
func (s *service) updateSessionLocked(l *login, change func(*v1alpha1.LoginSession)) {
	next := *l.Session
	change(&next)
	l.Session = &next
}

// sessionIs says whether l's session is the one of id, whatever its transitions since. s.mu is held.
func sessionIs(l *login, id string) bool { return l.Session != nil && l.Session.ID == id }

// endSessionLocked ends l's running session in state, dropping its address and its run (LOGIN-8).
// s.mu is held.
func (s *service) endSessionLocked(l *login, state, message string) {
	if l.stop != nil {
		l.stop()
		l.stop = nil
	}
	if l.run != nil {
		l.run.End()
		l.run = nil
	}
	if l.Session == nil {
		return
	}
	s.updateSessionLocked(l, func(session *v1alpha1.LoginSession) {
		session.State, session.Message, session.UpdatedAt = state, message, s.clock()
		session.URL, session.UserCode, session.ExpiresAt = "", "", nil
	})
	// A session that ends is followed by a check (LOGIN-2): the login is due at the next tick.
	l.CheckedAt = nil
	s.changed(v1alpha1.ChangeLogin, l.Harness)
}

// ageLoginsLocked expires a session that waited for its code past its expiresAt, ending its run
// (LOGIN-8). s.mu is held.
func (s *service) ageLoginsLocked() {
	now := s.clock()
	for _, l := range s.slotsLocked() {
		if l.Session != nil && l.Session.State == v1alpha1.SessionWaitingForCode &&
			l.Session.ExpiresAt != nil && !now.Before(*l.Session.ExpiresAt) {
			s.endSessionLocked(l, v1alpha1.SessionExpired, "no code came within 10 minutes")
		}
	}
}

// slotsLocked are the places a session is kept: each login's, and each Bot's own (LOGIN-11), so that a
// Bot's sign-in neither waits for nor blocks another's or the place's. s.mu is held.
func (s *service) slotsLocked() []*login {
	slots := make([]*login, 0, len(s.logins)+len(s.botSlots))
	for _, l := range s.logins {
		slots = append(slots, l)
	}
	for _, l := range s.botSlots {
		slots = append(slots, l)
	}
	return slots
}

// viewLocked is the login as a reader sees it: its own session where one runs, else the running session
// of a Bot, else the latest session ended. s.mu is held.
func (s *service) viewLocked(l *login) v1alpha1.Login {
	out := l.Login
	if l.Harness != hostworkspace.ClaudeHarness {
		return out
	}
	out.BotSessions = s.botSessionsLocked()
	if active(out.Session) {
		return out
	}
	for _, bot := range slices.Sorted(maps.Keys(s.botSlots)) {
		next := s.botSlots[bot].Session
		if next == nil {
			continue
		}
		if active(next) || out.Session == nil || next.UpdatedAt.After(out.Session.UpdatedAt) {
			out.Session = next
			if active(next) {
				break
			}
		}
	}
	return out
}

// botSessionsLocked lists the session of every Bot's slot, sorted by Bot (LOGIN-12), and is nil where no
// Bot has signed in. A session is replaced whole on each change, so the copy shares nothing a later
// change writes. s.mu is held.
func (s *service) botSessionsLocked() []v1alpha1.LoginSession {
	var sessions []v1alpha1.LoginSession
	for _, bot := range slices.Sorted(maps.Keys(s.botSlots)) {
		if session := s.botSlots[bot].Session; session != nil {
			sessions = append(sessions, *session)
		}
	}
	return sessions
}

// botSlotLocked is the slot of bot's session, made at the first. s.mu is held.
func (s *service) botSlotLocked(bot string) *login {
	if s.botSlots == nil {
		s.botSlots = map[string]*login{}
	}
	slot, ok := s.botSlots[bot]
	if !ok {
		slot = &login{Login: v1alpha1.Login{Harness: hostworkspace.ClaudeHarness, State: v1alpha1.LoginUnknown}}
		s.botSlots[bot] = slot
	}
	return slot
}

// StartLogin starts a session of a harness's login and answers the login with its new session
// (LOGIN-4). It holds the answer up to SessionHeld for the session to leave starting, and answers it
// still starting past that; the watch carries the rest.
func (s *service) StartLogin(ctx context.Context, harness, account string) (v1alpha1.Login, error) {
	return s.startLogin(ctx, harness, account, "", nil)
}

// StartBotLogin starts a session that signs in the workspace of bot, which is a Bot of claude-code
// (LOGIN-11). The Bot's workspace is found before the session is made, so that a Bot with no
// workspace, or one that does not run, is refused and starts no session.
func (s *service) StartBotLogin(ctx context.Context, harness, bot string) (v1alpha1.Login, error) {
	signer, err := s.botSignerOf(harness, bot)
	if err != nil {
		return v1alpha1.Login{}, err
	}
	start, err := signer.Prepare(ctx, bot)
	if err != nil {
		return v1alpha1.Login{}, err
	}

	return s.startLogin(ctx, harness, "", bot, start)
}

// startLogin starts a session of the place's login of harness, of account, or of the workspace of bot.
func (s *service) startLogin(ctx context.Context, harness, account, bot string, prepared func(context.Context) (LoginSignIn, error)) (v1alpha1.Login, error) {
	s.mu.Lock()
	l, err := s.sessionLoginLocked(harness, bot != "")
	if err != nil {
		s.mu.Unlock()
		if harness == hostworkspace.ClaudeHarness && errors.Is(err, ErrNotFound) {
			return v1alpha1.Login{}, ErrClaudeSignIn
		}
		return v1alpha1.Login{}, err
	}
	signIn := prepared
	if bot == "" {
		signIn, err = s.accountSignInLocked(l, harness, account)
	}
	if err != nil {
		s.mu.Unlock()
		return v1alpha1.Login{}, err
	}
	// A Bot's sign-in has the slot of that Bot, which no other session of the place holds.
	target := l
	if bot != "" {
		target = s.botSlotLocked(bot)
	}
	if active(target.Session) {
		state := target.Session.State
		s.mu.Unlock()
		owner := "harness"
		if bot != "" {
			owner = "Bot"
		}
		return v1alpha1.Login{}, fmt.Errorf("%w: a session of this %s is %s", ErrLoginInProgress, owner, state)
	}
	now := s.clock()
	session := &v1alpha1.LoginSession{ID: newUUID(), State: v1alpha1.SessionStarting, CreatedAt: now, UpdatedAt: now}
	if account != "" && account != accounts.DefaultID {
		session.Account = account
	}
	session.Bot = bot
	target.Session, target.run = session, nil
	s.changed(v1alpha1.ChangeLogin, harness)
	s.mu.Unlock()

	// The run outlives the request that started it: a client that disconnects, or an address that
	// takes longer than the hold, leaves the session to the watch (LOGIN-4).
	runCtx := context.WithoutCancel(ctx)
	if bot != "" {
		// A Bot's sign-in touches no store of the place, so it takes no part in loginRun, and ending
		// the session ends its wait for the address.
		var stop context.CancelFunc
		runCtx, stop = context.WithCancel(runCtx)
		s.mu.Lock()
		target.stop = stop
		s.mu.Unlock()
	}
	place, l := l, target
	updated := make(chan struct{})
	go func() {
		defer close(updated)
		if bot == "" {
			s.loginRun.Lock()
		}
		run, err := signIn(runCtx)
		if bot == "" {
			s.loginRun.Unlock()
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if !sessionIs(l, session.ID) || l.Session.State != v1alpha1.SessionStarting {
			// The session ended or was replaced while the run started: end what it made.
			if run != nil {
				run.End()
			}
			return
		}
		if err != nil {
			message := "the harness's login printed no address"
			if harness == hostworkspace.ClaudeHarness {
				// The runner's errors are display text that carries none of Claude Code's output (LOGIN-7).
				message = err.Error()
			}
			s.endSessionLocked(l, v1alpha1.SessionFailed, message)
			return
		}
		address := run.URL()
		if !httpsURL(address) {
			run.End()
			s.endSessionLocked(l, v1alpha1.SessionFailed, "the harness's login printed no https address")
			return
		}
		expires := s.clock().Add(v1alpha1.CodeWait)
		l.run = run
		device, isDevice := run.(LoginDeviceSignIn)
		s.updateSessionLocked(l, func(next *v1alpha1.LoginSession) {
			next.State, next.URL, next.ExpiresAt = v1alpha1.SessionWaitingForCode, address, &expires
			next.UpdatedAt = s.clock()
			if isDevice {
				next.UserCode = device.UserCode()
			}
		})
		if isDevice {
			go s.awaitDevice(l, session.ID, device)
		}
		s.changed(v1alpha1.ChangeLogin, harness)
	}()
	select {
	case <-updated:
	case <-time.After(v1alpha1.SessionHeld):
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withSessionLocked(place.Login, l), nil
}

// withSessionLocked is the login as it answers a request about the session of slot l, with the sessions
// of every Bot (LOGIN-12). s.mu is held.
func (s *service) withSessionLocked(place v1alpha1.Login, l *login) v1alpha1.Login {
	place.Session = l.Session
	if place.Harness == hostworkspace.ClaudeHarness {
		place.BotSessions = s.botSessionsLocked()
	}
	return place
}

// awaitDevice follows a device sign-in to its end (LOGIN-10): the person types the code at the
// address, the harness holds the login, and the daemon verifies and writes it as a code's session
// does (LOGIN-4).
func (s *service) awaitDevice(l *login, id string, device LoginDeviceSignIn) {
	digest, err := device.Wait(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if sessionIs(l, id) && l.Session.State == v1alpha1.SessionWaitingForCode {
			s.updateSessionLocked(l, func(next *v1alpha1.LoginSession) {
				next.State, next.UpdatedAt, next.ExpiresAt = v1alpha1.SessionVerifying, s.clock(), nil
			})
			s.changed(v1alpha1.ChangeLogin, l.Harness)
		}
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil && digest != "" {
		s.verifiedLocked(l, digest, s.clock())
		s.refreshLoginBotsLocked(l.Harness)
	}
	if !sessionIs(l, id) || !active(l.Session) {
		// The session was cancelled or expired while the harness ran.
		return
	}
	if err != nil {
		s.endSessionLocked(l, v1alpha1.SessionFailed, err.Error())
		return
	}
	s.endSessionLocked(l, v1alpha1.SessionSucceeded, "")
}

// AnswerLoginCode hands a session the code the person pasted, once (LOGIN-6). It holds the answer up
// to SessionHeld while the session verifies, and answers it still verifying past that.
func (s *service) AnswerLoginCode(ctx context.Context, harness, id, code string) (v1alpha1.Login, error) {
	if code == "" || len(code) > v1alpha1.MaxLoginCode || strings.ContainsAny(code, "\r\n") {
		return v1alpha1.Login{}, fmt.Errorf("%w: a code is one line of 1 to 1024 bytes", ErrInvalidRequest)
	}
	s.mu.Lock()
	l, err := s.sessionLoginLocked(harness, true)
	if err != nil {
		s.mu.Unlock()
		return v1alpha1.Login{}, err
	}
	place := l
	if !sessionIs(l, id) {
		// The session of a Bot's own slot.
		for _, slot := range s.botSlots {
			if sessionIs(slot, id) {
				l = slot
			}
		}
	}
	if l.Session == nil || l.Session.ID != id || l.Session.State != v1alpha1.SessionWaitingForCode {
		s.mu.Unlock()
		return v1alpha1.Login{}, fmt.Errorf("%w: no session of this id waits for a code", ErrLoginNotWaiting)
	}
	run := l.run
	if _, device := run.(LoginDeviceSignIn); device {
		s.mu.Unlock()
		return v1alpha1.Login{}, fmt.Errorf("%w: this sign-in takes no code, the person types the one shown at the address", ErrLoginNotWaiting)
	}
	s.updateSessionLocked(l, func(next *v1alpha1.LoginSession) {
		next.State, next.UpdatedAt = v1alpha1.SessionVerifying, s.clock()
	})
	s.changed(v1alpha1.ChangeLogin, harness)
	s.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		if l == place {
			s.loginRun.Lock()
		}
		digest, err := run.Code(code)
		if l == place {
			s.loginRun.Unlock()
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if err == nil {
			// The store holds the new token, verified by the harness's own call (LOGIN-4), whatever
			// became of the session meanwhile. A further account's sign-in answers no digest: it
			// changed no token of the place's own login.
			if digest != "" {
				s.verifiedLocked(l, digest, s.clock())
			}
			s.refreshLoginBotsLocked(harness)
		}
		if l.Session == nil || l.Session.State != v1alpha1.SessionVerifying {
			// The session was cancelled or expired while the harness took the code.
			return
		}
		if err != nil {
			s.endSessionLocked(l, v1alpha1.SessionFailed, err.Error())
			return
		}
		s.endSessionLocked(l, v1alpha1.SessionSucceeded, "")
	}()
	select {
	case <-done:
	case <-time.After(v1alpha1.SessionHeld):
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withSessionLocked(place.Login, l), nil
}

// CancelLogin ends a running session as cancelled, and leaves an ended one as it is (LOGIN-8). Where bot
// is empty it is the session of the place's own login, and no Bot's; where bot is named it is that
// Bot's, and no other (LOGIN-11).
func (s *service) CancelLogin(harness, bot string) (v1alpha1.Login, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.loginLocked(harness)
	if err != nil {
		return v1alpha1.Login{}, err
	}
	if bot != "" {
		slot, ok := s.botSlots[bot]
		if !ok || slot.Session == nil {
			return v1alpha1.Login{}, fmt.Errorf("%w: this Bot has no session", ErrNotFound)
		}
		if active(slot.Session) {
			s.endSessionLocked(slot, v1alpha1.SessionCancelled, "")
		}
		return s.withSessionLocked(l.Login, slot), nil
	}
	if l.Session == nil {
		return v1alpha1.Login{}, fmt.Errorf("%w: this harness has no session", ErrNotFound)
	}
	if active(l.Session) {
		if l.Session.State == v1alpha1.SessionVerifying && l.run != nil && !l.run.End() {
			// The run has begun writing the store, which a cancel no longer stops: the session ends
			// as the write does (LOGIN-8).
			return s.viewLocked(l), nil
		}
		s.endSessionLocked(l, v1alpha1.SessionCancelled, "")
	}
	return s.viewLocked(l), nil
}

// LoginOwners are the uids the place names as its login's (T-5).
func (s *service) LoginOwners() []int { return s.opts.LoginOwners }

// SetLoginState records a login's state as a verification would (LOGIN-2). The conformance fixture
// drives it, since it keeps a stand-in for the harness.
func (s *service) SetLoginState(harness, state, account string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.sessionLoginLocked(harness, true)
	if err != nil {
		return err
	}
	now := s.clock()
	l.State, l.CheckedAt, l.Account, l.Message = state, &now, account, ""
	s.changed(v1alpha1.ChangeLogin, harness)
	s.refreshLoginBotsLocked(harness)
	return nil
}

// refreshLoginBotsLocked writes the Available condition of each Bot whose harness's login now
// decides it (DMN-2, garam-bot#1449). s.mu is held.
func (s *service) refreshLoginBotsLocked(harness string) {
	for _, o := range s.objects {
		if bot, ok := o.value.(*declaration.Bot); ok && bot.Spec.Agent.Harness == harness {
			s.refreshLocked(o)
		}
	}
}

// verifiedLocked records a verification that the store's token, of digest, works (LOGIN-2). s.mu is
// held.
func (s *service) verifiedLocked(l *login, digest string, now time.Time) {
	l.decided, l.decidedAt, l.verifiedAt, l.lastVerify, l.verifyDue = digest, now, now, now, false
	l.State, l.CheckedAt = v1alpha1.LoginLoggedIn, &now
	l.Message = "verified by a call of the harness at " + now.Format(time.RFC3339)
	s.changed(v1alpha1.ChangeLogin, l.Harness)
}

// sinceVerified is a message's tail naming the last verification, empty where there was none.
func (l *login) sinceVerified() string {
	if l.verifiedAt.IsZero() {
		return ""
	}
	return "; last verified at " + l.verifiedAt.Format(time.RFC3339)
}

// verifyLogin makes the harness's authenticated call with the store's token and records what it found
// (LOGIN-2). A call that reaches no verdict leaves the state as the last one found it.
func (s *service) verifyLogin(ctx context.Context, l *login) {
	s.loginRun.Lock()
	finding, err := l.harness.Verify(ctx)
	s.loginRun.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.logins[l.Harness]; !ok {
		return
	}
	now := s.clock()
	l.lastVerify, l.verifyDue, l.CheckedAt = now, false, &now
	switch {
	case err == nil && finding.Token == TokenNone:
		s.storeEmptyLocked(l, "the store holds no token")
	case err == nil && finding.Token == TokenMalformed:
		s.storeEmptyLocked(l, "the store's token is not of the harness's shape: sign in again")
	case err == nil && finding.Verdict == VerdictVerified:
		s.verifiedLocked(l, finding.Digest, now)
	case err == nil && finding.Verdict == VerdictRefused:
		l.decided, l.decidedAt = finding.Digest, now
		l.State = v1alpha1.LoginExpired
		l.Message = "the harness's provider refused the store's token at " + now.Format(time.RFC3339) + ": sign in again"
	default:
		// No verdict: the state stays what the last verdict found, unknown where there was none
		// since the start. The log and the message say why, so a login that stays unknown can be
		// told from one whose provider cannot be reached.
		reason := finding.Reason
		if err != nil {
			reason = "the harness's call could not be run"
			s.log.Warn("a login's verification reached no verdict", "harness", l.Harness, "reason", reason, "error", err)
		} else {
			if reason == "" {
				reason = "the harness gave no reason"
			}
			s.log.Warn("a login's verification reached no verdict", "harness", l.Harness, "reason", reason)
		}
		l.Message = "the verification at " + now.Format(time.RFC3339) + " reached no verdict: " + reason + l.sinceVerified()
	}
	s.changed(v1alpha1.ChangeLogin, l.Harness)
	s.refreshLoginBotsLocked(l.Harness)
}

// storeEmptyLocked records a store that holds no usable token (LOGIN-2). s.mu is held.
func (s *service) storeEmptyLocked(l *login, message string) {
	l.decided, l.decidedAt, l.verifiedAt = "", time.Time{}, time.Time{}
	l.State, l.Message = v1alpha1.LoginMissing, message
}

// checkLogin reads the store alone and records what it found (LOGIN-2). A token other than the one
// the last verdict was on is verified at the next tick; the same token keeps that verdict, and the
// message says when it was reached.
func (s *service) checkLogin(ctx context.Context, l *login) {
	s.loginRun.Lock()
	finding, err := l.harness.Check(ctx)
	s.loginRun.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.logins[l.Harness]; !ok {
		return
	}
	now := s.clock()
	l.CheckedAt = &now
	switch {
	case err != nil:
		s.log.Warn("a login's store could not be checked", "harness", l.Harness, "error", err)
		l.State, l.Message = v1alpha1.LoginUnknown, "the check of the store failed"+l.sinceVerified()
	case finding.Token == TokenNone:
		s.storeEmptyLocked(l, "the store holds no token")
	case finding.Token == TokenMalformed:
		s.storeEmptyLocked(l, "the store's token is not of the harness's shape: sign in again")
	case finding.Digest != l.decided:
		// Another token, or one no verdict was reached on: verified at the next tick.
		l.verifyDue = true
	case l.State == v1alpha1.LoginLoggedIn:
		l.Message = "verified by a call of the harness at " + l.verifiedAt.Format(time.RFC3339) +
			"; the store holds the same token, checked at " + now.Format(time.RFC3339)
	}
	s.changed(v1alpha1.ChangeLogin, l.Harness)
	s.refreshLoginBotsLocked(l.Harness)
}

// verifyDueLocked says whether a login's verification is due: asked for, never made since the start,
// or VerifyEvery after the last verdict that signed it in, tried again every CheckEvery while a
// verification reaches none (LOGIN-2). s.mu is held.
func (s *service) verifyDueLocked(l *login, now time.Time) bool {
	return l.verifyDue || l.lastVerify.IsZero() ||
		(l.State == v1alpha1.LoginLoggedIn && now.Sub(l.decidedAt) >= VerifyEvery && now.Sub(l.lastVerify) >= v1alpha1.CheckEvery)
}

// verifyAfterFailedTaskLocked asks for a verification of the login a subscription Bot uses, after
// one of its tasks failed: the token may have stopped working (LOGIN-2). It asks at most once every
// failedTaskVerifyGap, so a Bot that keeps failing does not keep spending the subscription. s.mu is
// held.
func (s *service) verifyAfterFailedTaskLocked(bot *declaration.Bot) {
	l, ok := s.logins[bot.Spec.Agent.Harness]
	if !ok || l.harness == nil || l.State != v1alpha1.LoginLoggedIn {
		return
	}
	if s.clock().Sub(l.lastVerify) >= failedTaskVerifyGap {
		l.verifyDue = true
	}
}

// checkLogins runs the due verifications and checks, one at a time (DMN-8). It runs them off the
// lock, since each reaches the harness's image.
func (s *service) checkLogins(ctx context.Context) {
	s.mu.Lock()
	now := s.clock()
	var verify, check []*login
	for _, l := range s.logins {
		switch {
		case l.harness == nil:
			// Claude's sign-in session alone: no store the daemon reads (bot ADR 0077).
		case s.verifyDueLocked(l, now):
			verify = append(verify, l)
		case l.CheckedAt == nil || now.Sub(*l.CheckedAt) >= v1alpha1.CheckEvery:
			check = append(check, l)
		}
	}
	s.mu.Unlock()
	for _, l := range verify {
		if ctx.Err() != nil {
			return
		}
		s.verifyLogin(ctx, l)
	}
	for _, l := range check {
		if ctx.Err() != nil {
			return
		}
		s.checkLogin(ctx, l)
	}
}

// httpsURL says whether address is one a session may answer: an absolute https URL of at most
// MaxLoginURL bytes (LOGIN-5).
func httpsURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && len(address) <= v1alpha1.MaxLoginURL && u.Scheme == "https" && u.Host != ""
}

// loginBlocksLocked says whether the Bot's model source is missing: the place keeps a login for the
// Bot's harness, and its harness has not signed it in (DMN-2, garam-bot#1449). s.mu is held.
func (s *service) loginBlocksLocked(bot *declaration.Bot) bool {
	l, ok := s.logins[bot.Spec.Agent.Harness]
	return ok && l.harness != nil && l.State != v1alpha1.LoginLoggedIn
}

// authKindLocked is how a Bot reaches its model (OBJ-9): the subscription its declaration names
// (AUTH-1), and else the place's login where the place keeps a login for the Bot's harness, and the
// model gateway otherwise. A declared `apiKey` lowers nothing: where the place keeps the harness's login
// the Bot may use it, and where it cannot be told the answer is `subscription` (ADR 0058 decision 6). s.mu
// is held.
func (s *service) authKindLocked(bot *declaration.Bot) string {
	if bot.Spec.Agent.Auth == declaration.AuthSubscription {
		return v1alpha1.AuthKindSubscription
	}
	if _, ok := s.logins[bot.Spec.Agent.Harness]; ok {
		return v1alpha1.AuthKindSubscription
	}
	return v1alpha1.AuthKindAPIKey
}

// ErrConnectorOwner is a login owner uid that is the garam-connector account's: a controller's
// connector is admitted to the socket but never the login's (T-5, ADR 0058).
var ErrConnectorOwner = errors.New("the garam-connector uid is not a login owner")

// connectorAccount is the account garam's host connector runs as on a packaged PC. It is admitted to
// the socket (ADR 0057), and the daemon refuses it as a login owner (T-5).
const connectorAccount = "garam-connector"

// connectorUIDOf resolves the connector's account to its uid, and false where the host has none. It
// is a variable so a test can name one.
var connectorUIDOf = func() (int, bool) {
	account, err := user.Lookup(connectorAccount)
	if err != nil {
		return 0, false
	}
	uid, err := strconv.Atoi(account.Uid)
	if err != nil {
		return 0, false
	}
	return uid, true
}

// RefuseConnectorLoginOwner refuses a login owner uid that is the connector account's: garam's
// connector is admitted to everything but a login, and the daemon refuses it here (T-5, CLI-11).
func RefuseConnectorLoginOwner(owners []int) error {
	uid, ok := connectorUIDOf()
	if ok && slices.Contains(owners, uid) {
		return fmt.Errorf("%w: uid %d", ErrConnectorOwner, uid)
	}
	return nil
}
