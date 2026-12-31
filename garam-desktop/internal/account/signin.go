package account

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
)

// SignIn is what the person is shown while they sign in: the page the
// system browser opened, to open again. The verifier and the state the
// core checks the answer by never leave it.
type SignIn struct {
	URL string `json:"url"`
}

// Flow is the browser sign-in in progress, if one is.
type Flow struct {
	mu        sync.Mutex
	authorize *session.Authorization
}

// SignedIn reports whether the app holds a live session.
func (c *Client) SignedIn(ctx context.Context) bool {
	_, err := c.session.Bearer(ctx)
	return err == nil
}

// HasSession reports whether the app holds a session, one that cannot be
// renewed now, as with garam out of reach, included.
func (c *Client) HasSession(ctx context.Context) bool {
	_, err := c.session.Bearer(ctx)
	return err == nil ||
		(!errorx.IsKind(err, errorx.KindUnauthenticated) && !errors.Is(err, secret.ErrKeyringLocked))
}

// Ended reports whether garam ended the session, which nobody did here.
func (c *Client) Ended() (bool, error) { return c.session.Ended() }

// Person is the GRN of who is signed in, read without reaching garam:
// empty where nobody is known to be.
func (c *Client) Person() (string, error) {
	return c.session.Person()
}

// ReadSignedIn is SignedIn, except that a session in a locked keyring
// is an error and not an account signed out of.
func (c *Client) ReadSignedIn(ctx context.Context) (bool, error) {
	_, err := c.session.Bearer(ctx)
	if errors.Is(err, secret.ErrKeyringLocked) {
		return false, err
	}
	return err == nil, nil
}

// StartSignIn begins a sign-in by the authorization code with PKCE
// (ADR-0340), replacing one not yet finished: it listens on 127.0.0.1
// for the browser's return and answers the page to open.
func (c *Client) StartSignIn(ctx context.Context) (SignIn, error) {
	return c.startSignIn(ctx, c.session.Authorize)
}

// StartSignInAgain is StartSignIn that has the person sign in also where
// the browser is signed in already.
func (c *Client) StartSignInAgain(ctx context.Context) (SignIn, error) {
	return c.startSignIn(ctx, c.session.AuthorizeAgain)
}

func (c *Client) startSignIn(ctx context.Context, authorize func(context.Context) (*session.Authorization, error)) (SignIn, error) {
	a, err := authorize(ctx)
	if err != nil {
		return SignIn{}, err
	}
	c.flow.mu.Lock()
	if c.flow.authorize != nil {
		c.flow.authorize.Close()
	}
	c.flow.authorize = a
	c.flow.mu.Unlock()
	return SignIn{URL: a.URL}, nil
}

// FinishSignIn waits until the browser comes back from the sign-in
// StartSignIn began, or it lapses or ctx ends, and keeps the session.
func (c *Client) FinishSignIn(ctx context.Context) error {
	return c.finishSignIn(ctx, c.session.Complete)
}

// FinishSignInAs is FinishSignIn for a person alone. Another's sign-in
// is session.ErrOtherPerson and leaves the session as it is.
func (c *Client) FinishSignInAs(ctx context.Context, person string) error {
	return c.finishSignIn(ctx, func(ctx context.Context, a *session.Authorization) error {
		return c.session.CompleteAs(ctx, a, person)
	})
}

func (c *Client) finishSignIn(ctx context.Context, complete func(context.Context, *session.Authorization) error) error {
	c.flow.mu.Lock()
	a := c.flow.authorize
	c.flow.mu.Unlock()
	if a == nil {
		return errorx.NewWithCode(errorx.KindFailedPrecondition, "sign_in.not_started", "no sign-in has been started", nil)
	}
	err := complete(ctx, a)
	c.flow.mu.Lock()
	if c.flow.authorize == a {
		c.flow.authorize = nil
	}
	c.flow.mu.Unlock()
	return err
}

// signOutLimit is how long a sign-out waits for garam before it deletes
// the PC's session without it.
const signOutLimit = 10 * time.Second

// SignOut ends this PC's session at garam and deletes the session and
// its device key from the keychain, whether or not garam could be
// reached within signOutLimit. revoked says garam ended the session.
// Where the keyring cannot be read, nothing is done and it fails.
func (c *Client) SignOut(ctx context.Context) (revoked bool, err error) {
	if err := c.KeyringReadable(); err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(c.signOutLimit, signOutLimit))
	defer cancel()
	return c.session.Disconnect(ctx)
}

// KeyringReadable fails where the keyring that keeps the session cannot
// be read. A session in such a keyring reads as none, which is not to be
// taken for one that is gone.
func (c *Client) KeyringReadable() error {
	if v, ok := c.session.Store.Vault.(interface{ Reachable() error }); ok {
		return errorx.Wrap(v.Reachable(), "read the keyring")
	}
	return nil
}
