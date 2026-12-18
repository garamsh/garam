package account

import (
	"context"
	"sync"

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

// StartSignIn begins a sign-in by the authorization code with PKCE
// (ADR-0340), replacing one not yet finished: it listens on 127.0.0.1
// for the browser's return and answers the page to open.
func (c *Client) StartSignIn(ctx context.Context) (SignIn, error) {
	a, err := c.session.Authorize(ctx)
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
	c.flow.mu.Lock()
	a := c.flow.authorize
	c.flow.mu.Unlock()
	if a == nil {
		return errorx.NewWithCode(errorx.KindFailedPrecondition, "sign_in.not_started", "no sign-in has been started", nil)
	}
	err := c.session.Complete(ctx, a)
	c.flow.mu.Lock()
	if c.flow.authorize == a {
		c.flow.authorize = nil
	}
	c.flow.mu.Unlock()
	return err
}

// SignOut revokes the session and forgets it.
func (c *Client) SignOut(ctx context.Context) error {
	_, err := c.session.Logout(ctx)
	return err
}
