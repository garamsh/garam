package app

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/lib/errorx"
)

// AccountService is the person's whole account, reached through
// garam's public API as the person.
type AccountService struct {
	keyringAsker
	client *account.Client
	gate   *NotifyGate
	speech *Speech
	// decisions are what organizations decided about this PC's bots,
	// which belong to the account that fetched them.
	decisions orgpolicy.Service
	hooks     AccountHooks
	// unfinished is what a sign-out has yet to delete.
	unfinished *UnfinishedSignOut
	// locked reads whether the keyring is locked, showing no prompt.
	locked func() (bool, error)
	// list is the organizations kept on this PC, nil where there is none.
	list OrganizationList
	// over says that the end of the sign-in was acted on.
	over atomic.Bool
	// signOuts counts the sign-outs asked for here, and held is that
	// count, from one, when a session was last found: a session gone with
	// no sign-out since was lost.
	signOuts, held atomic.Int64
}

// OrganizationList is the kept organizations, as far as a change of the
// account touches them.
type OrganizationList interface {
	// Unconfirm says the account may have changed.
	Unconfirm(ctx context.Context) error
}

// WithOrganizationList has s say that the account may have changed to
// list, at each sign-in and sign-out (ADR-0434).
func WithOrganizationList(s *AccountService, list OrganizationList) *AccountService {
	s.list = list
	return s
}

// AccountHooks are what the PC does besides the account's own when the
// person signs in or out. Either may be nil.
type AccountHooks struct {
	// SignedIn runs after each sign-in.
	SignedIn func(context.Context)
	// Unbind drops what the PC holds for the bots from the account, once
	// the person signed out.
	Unbind func(context.Context) error
	// Left deletes what the PC keeps for the account alone, once the
	// person signed out. A sign-in that ends by itself leaves it kept.
	Left func(context.Context) error
	// Known is told who is signed in each time it is read.
	Known func(account string) error
	// Unfinished remembers that a sign-out could not delete all of what
	// Unbind and Left delete. Nil remembers it until the app ends.
	Unfinished *UnfinishedSignOut
	// SignedOut runs when the session ends or another account signs in,
	// with the decisions of the last one's organizations dropped.
	SignedOut func()
	// Another runs where who is signed in may now be another: at each
	// sign-out and sign-in, but not one that the same person alone could
	// have made (FinishSignInAs).
	Another func()
}

// NewAccountService returns the service over client, which keeps the
// person's notification settings through gate and the language the
// core words them in through speech.
func NewAccountService(
	client *account.Client, gate *NotifyGate, speech *Speech, decisions orgpolicy.Service,
) *AccountService {
	return NewAccountServiceWith(client, gate, speech, decisions, AccountHooks{})
}

// NewAccountServiceWith returns NewAccountService's service, which also
// runs hooks.
func NewAccountServiceWith(
	client *account.Client, gate *NotifyGate, speech *Speech, decisions orgpolicy.Service, hooks AccountHooks,
) *AccountService {
	unfinished := hooks.Unfinished
	if unfinished == nil {
		unfinished = &UnfinishedSignOut{}
	}
	return &AccountService{
		client: client, gate: gate, speech: speech, decisions: decisions, hooks: hooks, unfinished: unfinished,
	}
}

// Notifications reads which desktop notifications the person wants
// raised, as their account keeps it.
func (s *AccountService) Notifications(ctx context.Context) (account.Notifications, error) {
	return s.gate.Get(ctx)
}

// SetNotification turns one kind of desktop notification on or off with
// the person's account and answers all three as it kept them.
func (s *AccountService) SetNotification(ctx context.Context, kind account.NotificationKind, on bool) (account.Notifications, error) {
	return s.gate.Set(ctx, kind, on)
}

// WithKeyringRead has s read whether the keyring is locked with
// locked. It is a function rather than a method so the page's bindings
// do not carry it.
func WithKeyringRead(s *AccountService, locked func() (bool, error)) *AccountService {
	s.locked = locked
	return s
}

// KeyringLocked reports whether the keyring is locked now, which shows
// no prompt. A keyring that cannot be read is not said locked.
func (s *AccountService) KeyringLocked() bool {
	if s.locked == nil {
		return false
	}
	locked, err := s.locked()
	return err == nil && locked
}

// UnlockKeyring has the person unlock a locked keyring, and fails where
// it stays locked.
func (s *AccountService) UnlockKeyring(ctx context.Context) error {
	return s.askKeyring(ctx)
}

// SignedIn reports whether the app holds a live session. It fails
// where a locked keyring holds the answer.
func (s *AccountService) SignedIn(ctx context.Context) (bool, error) {
	return s.client.ReadSignedIn(ctx)
}

// SignInEnded reports whether the sign-in of this PC is over with no
// sign-out here: garam ended it, which is not the same as garam being out
// of reach, or what kept it is gone while the app ran. Asking renews a
// token that garam refused, which is how the first is found out. Nothing
// kept on this PC is deleted for it.
func (s *AccountService) SignInEnded(ctx context.Context) (bool, error) {
	since := s.signOuts.Load() + 1
	live := s.client.HasSession(ctx)
	if live {
		s.held.Store(since)
	}
	ended, err := s.client.Ended()
	if err != nil {
		return false, err
	}
	// A sign-out asked for meanwhile is no loss.
	lost := !live && s.held.Load() == since && s.ended(ctx) && s.signOuts.Load()+1 == since
	if !ended && !lost {
		s.over.Store(false)
		return false, nil
	}
	// What a sign-out stops is stopped once.
	if s.over.CompareAndSwap(false, true) {
		s.signedOut(true)
		s.another()
		s.gate.Reset()
		s.speech.Reset()
	}
	return true, nil
}

// StartSignIn begins the browser sign-in and answers the page to open.
func (s *AccountService) StartSignIn(ctx context.Context) (account.SignIn, error) {
	if err := s.askKeyring(ctx); err != nil {
		return account.SignIn{}, err
	}
	if err := s.beforeSignIn(ctx); err != nil {
		return account.SignIn{}, err
	}
	return s.client.StartSignIn(ctx)
}

// FinishSignIn waits for the browser to come back from the sign-in.
func (s *AccountService) FinishSignIn(ctx context.Context) error {
	return s.finishSignIn(ctx, s.client.FinishSignIn, false)
}

// FinishSignInAs is s's FinishSignIn for a person alone: another's
// changes nothing. It is a function rather than a method so the page's
// bindings do not carry it.
func FinishSignInAs(ctx context.Context, s *AccountService, person string) error {
	return s.finishSignIn(ctx, func(ctx context.Context) error { return s.client.FinishSignInAs(ctx, person) }, true)
}

// finishSignIn does what a sign-in does. same says that finish lets the
// person signed in before through and nobody else.
func (s *AccountService) finishSignIn(ctx context.Context, finish func(context.Context) error, same bool) error {
	if err := s.beforeSignIn(ctx); err != nil {
		return err
	}
	if err := finish(ctx); err != nil {
		return err
	}
	// Whatever an earlier sign-out still owed, what is kept now is this
	// person's.
	if err := s.unfinished.set(false); err != nil {
		slog.WarnContext(ctx, "an unfinished sign-out stays remembered", "err", err)
	}
	// Whoever signed in before, their settings are not this person's, nor
	// are the decisions of the organizations they were in, which a hook
	// asks for again.
	forgotten := s.decisions.Forget(ctx, "")
	s.signedOut(true)
	s.gate.Reset()
	s.speech.Reset()
	_ = s.gate.Refresh(ctx)
	if s.hooks.SignedIn != nil {
		// The bots made or deleted while signed out are put right now.
		s.hooks.SignedIn(context.WithoutCancel(ctx))
	}
	if !same {
		s.another()
	}
	return forgotten
}

// SignedOut is what signing out came to.
type SignedOut struct {
	// Revoked says garam ended the session. False says garam was not
	// reached: the PC is signed out all the same, and garam ends the
	// session when it lapses.
	Revoked bool `json:"revoked"`
}

// SignOut ends the session and deletes it and the device key from the
// keychain. It fails only where the session is still held, or where the
// keyring cannot be read and so cannot be said to hold nothing. What
// else is left to delete does not keep the person signed in: it is done
// again at the app's start and before the next sign-in.
func (s *AccountService) SignOut(ctx context.Context) (SignedOut, error) {
	if err := s.askKeyring(ctx); err != nil {
		return SignedOut{}, err
	}
	s.signOuts.Add(1)
	revoked, err := s.client.SignOut(ctx)
	forgotten := s.decisions.Forget(ctx, "")
	gone := err == nil || s.ended(ctx)
	s.signedOut(gone)
	s.another()
	// The session is gone or going; the settings are not the next
	// person's.
	s.gate.Reset()
	s.speech.Reset()
	if !gone {
		return SignedOut{}, errors.Join(err, forgotten)
	}
	if forgotten != nil {
		slog.WarnContext(ctx, "the decisions of the account that signed out are not dropped", "err", forgotten)
	}
	if cleared := s.clear(context.WithoutCancel(ctx)); cleared != nil {
		slog.WarnContext(ctx, "what a sign-out left is not deleted yet", "err", cleared)
	}
	// Not reaching garam signs the PC out all the same: the answer says
	// so, and no error.
	return SignedOut{Revoked: revoked || err == nil}, nil
}

// ended says whether the session is known to be over, which one in a
// locked or unreadable keyring is not. What a person leaves behind is
// deleted only then: it does not come back.
func (s *AccountService) ended(ctx context.Context) bool {
	if s.client.KeyringReadable() != nil {
		return false
	}
	_, err := s.client.ReadSignedIn(ctx)
	return err == nil && !s.client.HasSession(ctx)
}

func (s *AccountService) left(ctx context.Context) error {
	if s.hooks.Left == nil {
		return nil
	}
	return s.hooks.Left(ctx)
}

func (s *AccountService) signedOut(changed bool) {
	if changed && s.list != nil {
		// A sign-in or sign-out is not undone by a list that cannot be
		// marked.
		if err := s.list.Unconfirm(context.Background()); err != nil {
			slog.Warn("the organization list could not be marked for reading again", "error", err)
		}
	}
	if s.hooks.SignedOut != nil {
		s.hooks.SignedOut()
	}
}

func (s *AccountService) another() {
	if s.hooks.Another != nil {
		s.hooks.Another()
	}
}

// Me reads who is signed in.
func (s *AccountService) Me(ctx context.Context) (account.Person, error) {
	person, err := s.client.Me(ctx)
	if err != nil || s.hooks.Known == nil {
		return person, err
	}
	// Answered only once it is done: the page reads what is kept of an
	// organization after it knows who is signed in.
	// What the PC could not put right does not keep the person from being
	// known: the page would only ask again.
	if err := s.hooks.Known(person.ID); err != nil {
		slog.ErrorContext(ctx, "what is kept for the account was not put right", "error", err)
	}
	return person, nil
}

// Rename changes the signed-in person's nickname and answers the one
// kept.
func (s *AccountService) Rename(ctx context.Context, name string) (string, error) {
	return s.client.Rename(ctx, name)
}

// errAccountSignedOut is a question about the account on a PC that holds
// no sign-in any more.
var errAccountSignedOut = errorx.NewWithCode(errorx.KindUnauthenticated, "account.signed_out",
	"the PC is signed out of garam", nil)

// signedOutOr is err, or that the PC is signed out where that is why.
func (s *AccountService) signedOutOr(ctx context.Context, err error) error {
	if errorx.IsKind(err, errorx.KindUnauthenticated) && s.ended(ctx) {
		return errAccountSignedOut
	}
	return err
}

// SignInWays reads how the person signs in.
func (s *AccountService) SignInWays(ctx context.Context) (account.SignInWays, error) {
	ways, err := s.client.SignInWays(ctx)
	return ways, s.signedOutOr(ctx, err)
}

// Sessions lists the person's sign-ins.
func (s *AccountService) Sessions(ctx context.Context) ([]account.Session, error) {
	sessions, err := s.client.Sessions(ctx)
	return sessions, s.signedOutOr(ctx, err)
}

// RevokeSession signs one of the person's other sessions out.
func (s *AccountService) RevokeSession(ctx context.Context, id string) error {
	return s.client.RevokeSession(ctx, id)
}

// Language reads the language the person chose, as their account keeps
// it.
func (s *AccountService) Language(ctx context.Context) (account.Language, error) {
	return s.client.Language(ctx)
}

// SetLanguage keeps the language the person chose with their account
// and answers what it kept.
func (s *AccountService) SetLanguage(ctx context.Context, language account.Language) (account.Language, error) {
	s.speech.Reset()
	return s.client.SetLanguage(ctx, language)
}

// Web is the address of garam in a browser.
func (s *AccountService) Web() string { return s.client.Web() }

// Places lists the account's places.
func (s *AccountService) Places(ctx context.Context) ([]account.Place, error) {
	return s.client.Places(ctx)
}

// Bots lists the Bots declared at place.
func (s *AccountService) Bots(ctx context.Context, place account.Place) ([]account.Bot, error) {
	return s.client.Bots(ctx, place)
}

// Availability reads whether bot can take a message. A nil after reads
// at once; the version a caller holds waits for a change.
func (s *AccountService) Availability(ctx context.Context, bot account.Bot, after *int64) (account.Availability, error) {
	return s.client.Availability(ctx, bot, after)
}

// StartWorkspace asks garam to start again the workspace that the place
// of org's declared bot id stopped on its own (bot ADR 0093).
func (s *AccountService) StartWorkspace(ctx context.Context, org, id string) error {
	return s.client.StartWorkspace(ctx, org, id)
}
