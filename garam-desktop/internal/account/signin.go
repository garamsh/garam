package account

import (
	"context"
	"sync"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// SignIn is what the person is shown to approve a sign-in: the page to
// open and the code that page asks for. The device code the core polls
// with never leaves it.
type SignIn struct {
	URL      string `json:"url"`
	UserCode string `json:"userCode"`
	// ExpiresIn is the seconds the code lives.
	ExpiresIn int `json:"expiresIn"`
}

// Flow is the device-grant sign-in in progress, if one is.
type Flow struct {
	mu   sync.Mutex
	code *platformsdk.DeviceCode
}

// SignedIn reports whether the app holds a live session.
func (c *Client) SignedIn(ctx context.Context) bool {
	_, err := c.session.Bearer(ctx)
	return err == nil
}

// StartSignIn begins a device sign-in, replacing one not yet finished.
func (c *Client) StartSignIn(ctx context.Context) (SignIn, error) {
	code, err := c.session.Start(ctx)
	if err != nil {
		return SignIn{}, err
	}
	c.flow.mu.Lock()
	c.flow.code = code
	c.flow.mu.Unlock()
	return SignIn{URL: c.session.VerificationURL(code), UserCode: code.UserCode, ExpiresIn: code.ExpiresIn}, nil
}

// FinishSignIn waits until the person approves the sign-in StartSignIn
// began, or it is denied, lapses or ctx ends, and keeps the session.
func (c *Client) FinishSignIn(ctx context.Context) error {
	c.flow.mu.Lock()
	code := c.flow.code
	c.flow.mu.Unlock()
	if code == nil {
		return errorx.NewWithCode(errorx.KindFailedPrecondition, "sign_in.not_started", "no sign-in has been started", nil)
	}
	if err := c.session.Wait(ctx, code); err != nil {
		return err
	}
	c.flow.mu.Lock()
	if c.flow.code == code {
		c.flow.code = nil
	}
	c.flow.mu.Unlock()
	return nil
}

// SignOut revokes the session and forgets it.
func (c *Client) SignOut(ctx context.Context) error {
	_, err := c.session.Logout(ctx)
	return err
}
