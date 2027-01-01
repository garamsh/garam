package app

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// LoginService signs the place's Bots in to Claude: it reads and drives
// the place's claude-code login over interface 12 (LOGIN-1 to LOGIN-8).
// The code the person pastes passes through it to the daemon once and
// is kept nowhere; the login the sign-in makes reaches neither the app
// nor the daemon, since Claude Code writes it into its own folder and
// nothing of garam reads it (LOGIN-7, bot ADR 0077 and 0097).
type LoginService struct {
	client *place.Client
}

// NewLoginService returns the service over client.
func NewLoginService(client *place.Client) *LoginService {
	return &LoginService{client: client}
}

// loginWait bounds a login call: the daemon holds a start's or a code's
// answer up to a minute (LOGIN-4, LOGIN-6).
const loginWait = 70 * time.Second

// LoginState says what reading or driving the login came to.
type LoginState string

// The states of a LoginAnswer.
const (
	// LoginRead carries the login as the daemon answered it.
	LoginRead LoginState = "read"
	// LoginDaemonOlder is a daemon older than the logins' release.
	LoginDaemonOlder LoginState = "daemonOlder"
	// LoginNone is a place that keeps no login: a daemon that runs no
	// Claude sign-in.
	LoginNone LoginState = "none"
	// LoginForbidden is a login the daemon serves to another account,
	// or to none.
	LoginForbidden LoginState = "forbidden"
	// LoginBusy is a start while another sign-in runs.
	LoginBusy LoginState = "busy"
	// LoginNotWaiting is a code for a sign-in that waits for none.
	LoginNotWaiting LoginState = "notWaiting"
	// LoginNotReady is a Bot whose workspace does not run yet, so there
	// is nothing to sign in.
	LoginNotReady LoginState = "notReady"
	// LoginInvalid is a request the daemon will never admit, such as a
	// code on two lines.
	LoginInvalid LoginState = "invalid"
)

// LoginAnswer is the place's Claude login, or why the step cannot run.
type LoginAnswer struct {
	State LoginState `json:"state"`
	// Login is set where State is read.
	Login *place.Login `json:"login,omitempty"`
	// WaitingNamed says the daemon names each Bot that waits for a
	// sign-in with its account, set by LoginService.Login.
	WaitingNamed bool `json:"waitingNamed,omitempty"`
	// Detail is the core's error, where State is not read.
	Detail string `json:"detail"`
}

// Login reads the place's Claude login.
func (s *LoginService) Login(ctx context.Context) (LoginAnswer, error) {
	var named bool
	answer, err := s.answer(ctx, func(ctx context.Context) (login place.Login, err error) {
		if named, err = s.client.NamesWaiting(ctx); err != nil {
			return place.Login{}, err
		}
		return s.client.Login(ctx, place.ClaudeCode)
	})
	answer.WaitingNamed = named
	return answer, err
}

// Start starts a sign-in and answers the address to open.
func (s *LoginService) Start(ctx context.Context) (LoginAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) (place.Login, error) {
		return s.client.StartLogin(ctx, place.ClaudeCode)
	})
}

// Answer hands the sign-in id the code the person pasted, and answers
// the login once Claude Code reports itself signed in.
func (s *LoginService) Answer(ctx context.Context, id, code string) (LoginAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) (place.Login, error) {
		return s.client.AnswerLogin(ctx, place.ClaudeCode, id, code)
	})
}

// Cancel ends the running sign-in.
func (s *LoginService) Cancel(ctx context.Context) (LoginAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) (place.Login, error) {
		return s.client.CancelLogin(ctx, place.ClaudeCode)
	})
}

// CancelBot ends the running sign-in of bot's workspace, and no other
// Bot's (LOGIN-12).
func (s *LoginService) CancelBot(ctx context.Context, bot string) (LoginAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) (place.Login, error) {
		return s.client.CancelBotLogin(ctx, place.ClaudeCode, bot)
	})
}

// StartBot starts a sign-in of the workspace of bot, which Claude Code
// runs in, and answers the address to open (LOGIN-11). The code goes
// through Answer, as the place's own sign-in's does.
func (s *LoginService) StartBot(ctx context.Context, bot string) (LoginAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) (place.Login, error) {
		return s.client.StartBotLogin(ctx, place.ClaudeCode, bot)
	})
}

// StartOwn starts a sign-in of the login that is bot's alone, which it
// runs on without isolation (ADR-0451 decision 9). The code goes through
// AnswerAccountLogin of claude-code.
func (s *LoginService) StartOwn(ctx context.Context, bot string) (LoginAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) (place.Login, error) {
		return s.client.StartOwnLogin(ctx, place.ClaudeCode, bot)
	})
}

// AccountLogin reads harness's login, which a further account or an
// expired one is signed in through (ACCT-5).
func (s *LoginService) AccountLogin(ctx context.Context, harness string) (LoginAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) (place.Login, error) {
		return s.client.Login(ctx, harness)
	})
}

// StartAccountLogin starts a sign-in of harness that adds a further
// account (account is "new") or signs the account of that id in again.
// method is "console" for a Claude Console account (LOGIN-13), "code" for
// Codex's sign-in by a code, and empty for the engine's usual sign-in,
// which for Codex comes back from the browser (LOGIN-14).
func (s *LoginService) StartAccountLogin(ctx context.Context, harness, account, method string) (LoginAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) (place.Login, error) {
		return s.client.StartAccountLogin(ctx, harness, account, method)
	})
}

// AnswerAccountLogin hands harness's sign-in id the code the person
// pasted, which is kept nowhere.
func (s *LoginService) AnswerAccountLogin(ctx context.Context, harness, id, code string) (LoginAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) (place.Login, error) {
		return s.client.AnswerLogin(ctx, harness, id, code)
	})
}

// CancelAccountLogin ends harness's running sign-in.
func (s *LoginService) CancelAccountLogin(ctx context.Context, harness string) (LoginAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) (place.Login, error) {
		return s.client.CancelLogin(ctx, harness)
	})
}

// answer makes call and reads a refusal the page acts on as an answer;
// any other failure is an error.
func (s *LoginService) answer(ctx context.Context,
	call func(context.Context) (place.Login, error)) (LoginAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, loginWait)
	defer cancel()
	login, err := call(ctx)
	if err == nil {
		return LoginAnswer{State: LoginRead, Login: &login}, nil
	}
	answer := LoginAnswer{Detail: err.Error()}
	switch {
	case errors.Is(err, place.ErrUnsupported):
		answer.State = LoginDaemonOlder
	case errors.Is(err, place.ErrNoLogin):
		answer.State = LoginNone
	case errors.Is(err, place.ErrLoginForbidden):
		answer.State = LoginForbidden
	case errors.Is(err, place.ErrLoginInProgress):
		answer.State = LoginBusy
	case errors.Is(err, place.ErrLoginNotWaiting):
		answer.State = LoginNotWaiting
	case errors.Is(err, place.ErrNoHome), errors.Is(err, place.ErrWorkspaceStopped):
		answer.State = LoginNotReady
	case errors.Is(err, place.ErrInvalid):
		answer.State = LoginInvalid
	default:
		return LoginAnswer{}, err
	}
	return answer, nil
}
