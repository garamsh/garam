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

// The failures of a sign-in that a client is told the reason of (LOGIN-3).
var (
	// ErrCodeRefused is an engine that said that the pasted code is none of its own.
	ErrCodeRefused = errors.New("the engine did not take the code")
	// ErrSignInTimedOut is an engine that neither finished its sign-in nor refused the code in time.
	ErrSignInTimedOut = errors.New("the engine's sign-in was not finished in time")
)

// failureReason is the reason of a session that failed with err, empty for none a client acts on.
func failureReason(err error) string {
	switch {
	case errors.Is(err, ErrCodeRefused):
		return v1alpha1.SessionCodeRefused
	case errors.Is(err, ErrSignInTimedOut):
		return v1alpha1.SessionTimedOut
	case errors.Is(err, ErrLoginUnsupported):
		return v1alpha1.SessionUnsupported
	}

	return ""
}

// LoginSignIn is one running sign-in (LOGIN-4): a run of the engine's own login command, whose
// result the daemon never reads (bot ADR 0077, ADR 0097).
type LoginSignIn interface {
	// URL is the address the engine's login printed (LOGIN-5).
	URL() string
	// Code hands the engine's login the code the person pasted and answers once the login reports
	// itself signed in (LOGIN-6). Its error is display text that carries no part of the engine's
	// output (LOGIN-7).
	Code(code string) error
	// End ends the run. The daemon writes nothing the run could be in the middle of, so it always
	// stops the run (LOGIN-8).
	End()
}

// LoginDeviceSignIn is a sign-in whose person finishes the login at its address, and that ends by
// itself once they do (LOGIN-10): no code comes back to the daemon, so POST .../session/code is not
// for it.
type LoginDeviceSignIn interface {
	LoginSignIn
	// UserCode is the code the person types at URL, empty where they type none.
	UserCode() string
	// Wait blocks until the person has finished the login or the run ends. It calls verifying once
	// the engine reports the login done and is asked whether it took. Its error is display text
	// (LOGIN-7).
	Wait(verifying func()) error
}

// login is one harness's login at the place (LOGIN-1). The credential is never here: the engine's
// own login command writes it into the account's folder, which the daemon does not read (bot ADR
// 0077, ADR 0097).
type login struct {
	v1alpha1.Login
	// run is the running sign-in, nil when none runs (LOGIN-4).
	run LoginSignIn
	// stop ends the start of the session that is still waiting for its address; nil otherwise.
	stop context.CancelFunc
	// over is closed once the latest session's run has ended, which may be after the session did.
	over chan struct{}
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

// workspaceLoginMessage is what the login of an engine says of itself at a place that keeps none and
// signs Bots in.
const workspaceLoginMessage = "the place keeps no login of this engine; a Bot signs in inside its own workspace"

// ErrClaudeSignIn is the answer to a sign-in session of Claude at a place that keeps no login folders.
var ErrClaudeSignIn = fmt.Errorf("%w: this place keeps no login folder of Claude, so it runs no Claude sign-in", ErrInvalidRequest)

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
		return &login{Login: v1alpha1.Login{Harness: harness, State: v1alpha1.LoginUnknown, Message: workspaceLoginMessage}}, nil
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
	// An engine that could not run is asked again as its login is read, so that one the person just
	// installed or updated is said at once rather than at the guard's next look.
	if s.guard != nil && s.guard.unfitted(harness) != nil {
		s.guard.askTakes(harness)
	}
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

// failSessionLocked ends l's running session as failed with err, which is display text that carries none
// of the engine's output (LOGIN-7). s.mu is held.
func (s *service) failSessionLocked(l *login, err error) {
	if l.Session != nil {
		s.updateSessionLocked(l, func(session *v1alpha1.LoginSession) { session.Reason = failureReason(err) })
	}
	s.endSessionLocked(l, v1alpha1.SessionFailed, err.Error())
}

// endSessionLocked ends l's running session in state, dropping its address and its run (LOGIN-8). The
// run's end is waited for with s.mu free, since the end of a sign-in takes it: l.over is closed then.
// s.mu is held.
func (s *service) endSessionLocked(l *login, state, message string) {
	if l.stop != nil {
		l.stop()
		l.stop = nil
	}
	if l.run != nil {
		go func(run LoginSignIn, over chan struct{}) {
			defer close(over)
			run.End()
		}(l.run, l.over)
		l.run = nil
	}
	if l.Session == nil {
		return
	}
	s.updateSessionLocked(l, func(session *v1alpha1.LoginSession) {
		session.State, session.Message, session.UpdatedAt = state, message, s.clock()
		session.URL, session.UserCode, session.ExpiresAt = "", "", nil
	})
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
func (s *service) StartLogin(ctx context.Context, harness, account, method string) (v1alpha1.Login, error) {
	return s.startLogin(ctx, harness, account, method, "", "", nil)
}

// StartOwnLogin starts a session that signs in the own login of the Bot, which it runs on while it is
// unisolated (LOGIN-15, garam ADR-0451 decision 9): the account it has, else a new one. The person signs
// it in before they turn the Bot's isolation off (decision 21), so this asks nothing of that.
func (s *service) StartOwnLogin(ctx context.Context, harness, bot, method string) (v1alpha1.Login, error) {
	account, uid, err := s.ownAccountOf(harness, bot)
	if err != nil {
		return v1alpha1.Login{}, err
	}

	return s.startLogin(ctx, harness, account, method, "", uid, nil)
}

// ownAccountOf is the account a sign-in of the Bot's own login is of, and the Bot's identity.
func (s *service) ownAccountOf(harness, name string) (account, uid string, err error) {
	if _, err := s.accountsOf(harness); err != nil {
		return "", "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	bot, ok := s.botLocked(name)
	if !ok {
		return "", "", fmt.Errorf("%w: no Bot %s", ErrNotFound, name)
	}
	if harness != hostworkspace.ClaudeHarness || !s.takesOwnLoginLocked(bot) {
		return "", "", fmt.Errorf("%w: Bot %s takes no login of its own", ErrInvalidRequest, name)
	}
	if uid, err = s.identifyLocked(name, bot); err != nil {
		return "", "", err
	}
	own, err := s.opts.Accounts.Own(harness, accounts.OwnLogin(uid))
	if err != nil {
		return "", "", accountError(err)
	}
	if len(own) == 0 {
		return v1alpha1.NewAccount, uid, nil
	}

	return own[0].ID, uid, nil
}

// takesOwnLoginLocked reports whether the Bot may be given a login of its own: it is one whose isolation
// can be turned off, and it runs on a login. s.mu is held.
func (s *service) takesOwnLoginLocked(bot *declaration.Bot) bool {
	// A chat runs on the login of the Bot it works for, and takes none.
	return !isChat(bot) && bot.Spec.Agent.Harness == hostworkspace.ClaudeHarness && !sandboxRequired(bot) &&
		s.providerOfLocked(bot) == s.opts.HostProvider && s.opts.Unisolates != nil && !s.opts.IsolationRefused &&
		s.usesLoginLocked(bot)
}

// takesOwnLogin reports whether the place holds a Bot of the identity uid that may be given a login of its
// own.
func (s *service) takesOwnLogin(harness, uid string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, held := range s.botUIDs {
		if held == uid {
			bot, ok := s.botLocked(name)

			return ok && bot.Spec.Agent.Harness == harness && s.takesOwnLoginLocked(bot)
		}
	}

	return false
}

// forsakeOwnLoginLocked has the own login of a deleted Bot be run on by none, and removed at the next
// sweep. s.mu is held.
func (s *service) forsakeOwnLoginLocked(uid string) {
	if uid == "" || !s.accountEngine(hostworkspace.ClaudeHarness) {
		return
	}
	if err := s.opts.Accounts.Forsake(hostworkspace.ClaudeHarness, uid); err != nil {
		s.log.Warn("the login of a deleted bot was not marked for removal", "error", err)
		if s.forsaking == nil {
			s.forsaking = map[string]bool{}
		}
		s.forsaking[uid] = true
	}
}

// sweepOwnLogins signs out and removes the own logins of deleted Bots, and leaves what it cannot for the
// next time.
func (s *service) sweepOwnLogins() {
	harness := hostworkspace.ClaudeHarness
	s.mu.Lock()
	if !s.accountEngine(harness) {
		s.mu.Unlock()
		return
	}
	for uid := range s.forsaking {
		if s.opts.Accounts.Forsake(harness, uid) == nil {
			delete(s.forsaking, uid)
		}
	}
	s.mu.Unlock()
	gone, err := s.opts.Accounts.Gone(harness)
	if err != nil {
		s.log.Warn("the logins of deleted bots could not be read", "error", err)
		return
	}
	for _, account := range gone {
		if err := s.RemoveAccount(harness, account); err != nil {
			s.log.Warn("the login of a deleted bot was not removed", "account", account, "error", err)
		}
	}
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

	return s.startLogin(ctx, harness, "", "", bot, "", start)
}

// signInNotStarted writes why a sign-in did not start. err is display
// text, which carries no address and no part of a login (LOGIN-7).
func (s *service) signInNotStarted(harness string, err error) {
	s.log.Warn("a sign-in did not start", "harness", harness, "error", err)
}

// startLogin starts a session of the place's login of harness, of account, or of the workspace of bot.
// ownerUID is folderSignInLocked's.
func (s *service) startLogin(ctx context.Context, harness, account, method, bot, ownerUID string, prepared func(context.Context) (LoginSignIn, error)) (v1alpha1.Login, error) {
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
		signIn, err = s.folderSignInLocked(harness, account, method, ownerUID)
	}
	if err != nil {
		s.mu.Unlock()
		s.signInNotStarted(harness, err)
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
	before, over := target.over, make(chan struct{})
	// The run outlives the request that started it: a client that disconnects, or an address that
	// takes longer than the hold, leaves the session to the watch (LOGIN-4).
	// Ending the session ends its wait for the address.
	runCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	target.Session, target.run, target.stop, target.over = session, nil, stop, over
	s.changed(v1alpha1.ChangeLogin, harness)
	s.mu.Unlock()

	place, l := l, target
	updated := make(chan struct{})
	go func() {
		defer close(updated)
		if before != nil {
			// The run of a session that was ended may still be giving its login a place.
			<-before
		}
		run, err := signIn(runCtx)
		s.mu.Lock()
		defer s.mu.Unlock()
		if run == nil {
			close(over)
		}
		if !sessionIs(l, session.ID) || l.Session.State != v1alpha1.SessionStarting {
			// The session ended or was replaced while the run started: end what it made.
			if run != nil {
				go func() {
					defer close(over)
					run.End()
				}()
			}
			return
		}
		if err != nil {
			s.signInNotStarted(harness, err)
			s.failSessionLocked(l, err)
			return
		}
		address := run.URL()
		l.run = run
		if !httpsURL(address) {
			s.signInNotStarted(harness, errors.New("the harness's login printed no https address"))
			s.endSessionLocked(l, v1alpha1.SessionFailed, "the harness's login printed no https address")
			return
		}
		expires := s.clock().Add(v1alpha1.CodeWait)
		device, isDevice := run.(LoginDeviceSignIn)
		s.updateSessionLocked(l, func(next *v1alpha1.LoginSession) {
			next.State, next.URL, next.ExpiresAt = v1alpha1.SessionWaitingForCode, address, &expires
			next.UpdatedAt = s.clock()
			// A session takes a code only where the run does (LOGIN-3, LOGIN-6): a device sign-in
			// takes none, and its userCode is typed at the address, not pasted back (LOGIN-10).
			next.TakesCode = !isDevice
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

// awaitDevice follows a device sign-in to its end (LOGIN-10): the person finishes the login at the
// address, and the engine writes it into its own folder, which the daemon does not read (ADR 0097).
func (s *service) awaitDevice(l *login, id string, device LoginDeviceSignIn) {
	err := device.Wait(func() {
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
	if !sessionIs(l, id) || !active(l.Session) {
		// The session was cancelled or expired while the harness ran.
		return
	}
	if err != nil {
		s.failSessionLocked(l, err)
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
		err := run.Code(code)
		s.mu.Lock()
		defer s.mu.Unlock()
		if l.Session == nil || l.Session.State != v1alpha1.SessionVerifying {
			// The session was cancelled or expired while the harness took the code.
			return
		}
		if err != nil {
			s.failSessionLocked(l, err)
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
	view, over, err := s.cancelLogin(harness, bot)
	if err != nil || over == nil {
		return view, err
	}
	// So that what follows the answer finds the run ended, as it mostly is at once.
	select {
	case <-over:
	case <-time.After(v1alpha1.SessionHeld):
	}

	return view, nil
}

// cancelLogin is CancelLogin before the run has ended, and answers what is closed then where it ended one.
func (s *service) cancelLogin(harness, bot string) (v1alpha1.Login, <-chan struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.loginLocked(harness)
	if err != nil {
		return v1alpha1.Login{}, nil, err
	}
	var over <-chan struct{}
	if bot != "" {
		slot, ok := s.botSlots[bot]
		if !ok || slot.Session == nil {
			return v1alpha1.Login{}, nil, fmt.Errorf("%w: this Bot has no session", ErrNotFound)
		}
		if active(slot.Session) {
			over = slot.over
			s.endSessionLocked(slot, v1alpha1.SessionCancelled, "")
		}
		return s.withSessionLocked(l.Login, slot), over, nil
	}
	if l.Session == nil {
		return v1alpha1.Login{}, nil, fmt.Errorf("%w: this harness has no session", ErrNotFound)
	}
	if active(l.Session) {
		over = l.over
		s.endSessionLocked(l, v1alpha1.SessionCancelled, "")
	}
	return s.viewLocked(l), over, nil
}

// LoginOwners are the uids the place names as its login's (T-5).
func (s *service) LoginOwners() []int { return s.opts.LoginOwners }

// httpsURL says whether address is one a session may answer: an absolute https URL of at most
// MaxLoginURL bytes (LOGIN-5).
func httpsURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && len(address) <= v1alpha1.MaxLoginURL && u.Scheme == "https" && u.Host != ""
}

// authKindLocked is how a Bot reaches its model (OBJ-9): the subscription its declaration names
// (AUTH-1), and else the model gateway where the place keeps no login for the Bot's harness. Where it
// keeps one the Bot is `apiKey` only where it is known to run on a model key, and `subscription` where
// that cannot be told, since a subscription's Bot does not work by itself (ADR 0058 decision 6, ADR 0081).
// A declared `apiKey` lowers nothing. s.mu is held.
func (s *service) authKindLocked(bot *declaration.Bot) string {
	if bot.Spec.Agent.Auth == declaration.AuthSubscription {
		return v1alpha1.AuthKindSubscription
	}
	if _, ok := s.logins[bot.Spec.Agent.Harness]; ok && !s.runsOnModelKeyLocked(bot) {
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
