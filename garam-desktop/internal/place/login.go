package place

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// loginsSince is the release that added the place owner's logins
// (LOGIN-1 to LOGIN-9).
const loginsSince = "0.4.0"

// accountLoginsSince is the release whose sessions sign a further
// account in, or an expired one again (ACCT-5).
const accountLoginsSince = "0.11.0"

// botLoginsSince is the release whose sessions sign in a Bot's own
// workspace (LOGIN-11).
const botLoginsSince = "0.15.0"

// ownLoginsSince is the release whose sessions sign in a Bot's own login
// (LOGIN-15).
const ownLoginsSince = "0.58.0"

// botSessionsSince is the release whose cancel takes the Bot whose
// session it ends (LOGIN-12).
const botSessionsSince = "0.16.0"

// consoleLoginsSince is the release whose sessions sign Claude Code in to
// a Claude Console account (LOGIN-13).
const consoleLoginsSince = "0.45.0"

// browserLoginsSince is the release whose sessions may have the
// person's browser sent back to this PC (LOGIN-14).
const browserLoginsSince = "0.47.0"

// MethodCode asks for a Codex sign-in by a code, which is the engine's
// usual one and is not on the wire.
const MethodCode = "code"

// ClaudeCode is the harness whose login the owner signs in to Claude.
const ClaudeCode = "claude-code"

// The refusals of a login a caller acts on (LOGIN-1 to LOGIN-8, T-5).
var (
	// ErrNoLogin is a place that keeps no login for the harness: a
	// daemon that runs no sign-in of it (LOGIN-1).
	ErrNoLogin = errorx.New(errorx.KindNotFound,
		"the place keeps no login for the harness")
	// ErrLoginForbidden is a login the daemon serves to another account
	// than this one, or to none (T-5).
	ErrLoginForbidden = errorx.New(errorx.KindPermissionDenied,
		"the place's login is not this account's")
	// ErrLoginInProgress is a start while a session of the harness is
	// running (LOGIN-4).
	ErrLoginInProgress = errorx.New(errorx.KindAborted,
		"a sign-in of the harness is running")
	// ErrLoginNotWaiting is a code for a session that waits for none
	// (LOGIN-6).
	ErrLoginNotWaiting = errorx.New(errorx.KindFailedPrecondition,
		"the sign-in waits for no code")
)

// Login is the harness's login at the place, read through
// v1alpha1.Login, which holds no credential (LOGIN-7).
type Login = v1alpha1.Login

// Login reads the place's login of harness. A daemon older than
// loginsSince is ErrUnsupported, and a place that keeps no login for
// harness is ErrNoLogin.
func (c *Client) Login(ctx context.Context, harness string) (Login, error) {
	return c.login(ctx, loginsSince, http.MethodGet, loginPath(harness), http.StatusOK, nil)
}

// NamesWaiting reports whether the daemon names, on each account, the
// Bots that wait for a sign-in to it (ACCT-6), as one of loginFoldersSince
// does.
func (c *Client) NamesWaiting(ctx context.Context) (bool, error) {
	err := c.requires(ctx, loginFoldersSince)
	if errors.Is(err, ErrUnsupported) {
		return false, nil
	}
	return err == nil, err
}

// StartLogin starts a session of harness's login and answers the login
// as the daemon then holds it: its session waiting for a code, with
// the address to open, or still starting, which the watch then
// follows (LOGIN-4).
func (c *Client) StartLogin(ctx context.Context, harness string) (Login, error) {
	return c.login(ctx, loginsSince, http.MethodPost, loginPath(harness)+"/session", http.StatusCreated, nil)
}

// StartAccountLogin starts a session that signs in account: v1alpha1.NewAccount
// adds a further account of harness, and the id of a held account signs
// that account in again (ACCT-5). A daemon older than accountLoginsSince
// is ErrUnsupported, an id the place does not hold, or a harness it
// keeps no accounts of, is ErrNoLogin, and a harness whose sign-in
// cannot add one is ErrInvalid. method is v1alpha1.MethodConsole for a
// Claude Console account, and empty for the engine's usual sign-in; a
// daemon older than consoleLoginsSince is ErrUnsupported for the first,
// since it would start the second instead. Codex's sign-in is asked
// to come back from the person's browser (LOGIN-14) where the daemon
// has that, unless method is MethodCode.
func (c *Client) StartAccountLogin(ctx context.Context, harness, account, method string) (Login, error) {
	since := accountLoginsSince
	switch {
	case method == MethodCode:
		method = ""
	case method != "":
		since = consoleLoginsSince
	case harness == "codex":
		switch err := c.requires(ctx, browserLoginsSince); {
		case err == nil:
			method = v1alpha1.MethodBrowser
		case !errors.Is(err, ErrUnsupported):
			return Login{}, err
		}
	}
	body, err := json.Marshal(v1alpha1.LoginSessionStart{Account: account, Method: method})
	if err != nil {
		return Login{}, errorx.Wrap(err, "write the sign-in's request", errorx.KindInternal)
	}
	return c.login(ctx, since, http.MethodPost, loginPath(harness)+"/session", http.StatusCreated, body)
}

// StartBotLogin starts a session that signs in the workspace of bot, a
// Bot of harness (LOGIN-11), and answers the login with its session
// waiting for a code, with the address to open. A daemon older than
// botLoginsSince is ErrUnsupported, which matters since an older one
// would start the place's own sign-in instead. A Bot with no workspace
// yet is ErrNoHome, and one whose workspace does not run is
// ErrWorkspaceStopped.
func (c *Client) StartBotLogin(ctx context.Context, harness, bot string) (Login, error) {
	body, err := json.Marshal(v1alpha1.LoginSessionStart{Bot: bot})
	if err != nil {
		return Login{}, errorx.Wrap(err, "write the sign-in's request", errorx.KindInternal)
	}
	return c.login(ctx, botLoginsSince, http.MethodPost, loginPath(harness)+"/session", http.StatusCreated, body)
}

// StartOwnLogin starts a session that signs in the own login of bot, a
// Bot of harness, which it runs on while it is not isolated (LOGIN-15). A
// daemon older than ownLoginsSince is ErrUnsupported.
func (c *Client) StartOwnLogin(ctx context.Context, harness, bot string) (Login, error) {
	body, err := json.Marshal(v1alpha1.LoginSessionStart{Account: v1alpha1.OwnAccount, OfBot: bot})
	if err != nil {
		return Login{}, errorx.Wrap(err, "write the sign-in's request", errorx.KindInternal)
	}
	return c.login(ctx, ownLoginsSince, http.MethodPost, loginPath(harness)+"/session", http.StatusCreated, body)
}

// AnswerLogin hands the session id the code the person pasted and
// answers the login once the sign-in has taken it (LOGIN-6). The code
// is sent once and held nowhere: it is in no error this returns.
func (c *Client) AnswerLogin(ctx context.Context, harness, id, code string) (Login, error) {
	body, err := json.Marshal(v1alpha1.LoginCode{ID: id, Code: code})
	if err != nil {
		return Login{}, errorx.Wrap(err, "write the code's request", errorx.KindInternal)
	}
	return c.login(ctx, loginsSince, http.MethodPost, loginPath(harness)+"/session/code", http.StatusOK, body)
}

// CancelLogin ends harness's running session as cancelled and answers
// the login; a session that has ended is left as it is (LOGIN-8).
func (c *Client) CancelLogin(ctx context.Context, harness string) (Login, error) {
	return c.login(ctx, loginsSince, http.MethodDelete, loginPath(harness)+"/session", http.StatusOK, nil)
}

// CancelBotLogin ends the running session of bot's workspace sign-in as
// cancelled, and no other Bot's nor the place's own (LOGIN-8, LOGIN-12).
// A daemon older than botSessionsSince would end the place's session
// instead, which makes it ErrUnsupported.
func (c *Client) CancelBotLogin(ctx context.Context, harness, bot string) (Login, error) {
	return c.login(ctx, botSessionsSince, http.MethodDelete, loginPath(harness)+"/session?bot="+url.QueryEscape(bot), http.StatusOK, nil)
}

func loginPath(harness string) string {
	return v1alpha1.Prefix + "/logins/" + url.PathEscape(harness)
}

// login makes one call of a login route and reads the login it answers.
func (c *Client) login(ctx context.Context, since, method, path string, want int, body []byte) (Login, error) {
	if err := c.requires(ctx, since); err != nil {
		return Login{}, err
	}
	a, err := sendBody(ctx, method, path, nil, nil, body)
	if err != nil {
		return Login{}, err
	}
	if a.status != want {
		return Login{}, loginFailure(a, method, path)
	}
	var login Login
	if err := json.Unmarshal(a.body, &login); err != nil {
		return Login{}, fmt.Errorf("read the login's answer: %w", err)
	}
	return login, nil
}

// loginFailure is the error of a login route's refusal. A 404 of the
// login itself is a place that keeps none; one of a session alone is
// a harness with no session, which only a cancel meets (LOGIN-8).
func loginFailure(a answer, method, path string) error {
	var body v1alpha1.Error
	_ = json.Unmarshal(a.body, &body)
	err := a.failure(method, path)
	switch body.Error {
	case v1alpha1.ErrLoginForbidden:
		return fmt.Errorf("%w: %w", ErrLoginForbidden, err)
	case v1alpha1.ErrLoginInProgress:
		return fmt.Errorf("%w: %w", ErrLoginInProgress, err)
	case v1alpha1.ErrLoginNotWaiting:
		return fmt.Errorf("%w: %w", ErrLoginNotWaiting, err)
	case v1alpha1.ErrNotFound:
		if method != http.MethodDelete {
			return fmt.Errorf("%w: %w", ErrNoLogin, err)
		}
	}
	return err
}
