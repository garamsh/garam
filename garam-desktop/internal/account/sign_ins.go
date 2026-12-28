package account

import (
	"context"
	"net/http"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// SignInWay is one way the person signs in (ADR-0462).
type SignInWay struct {
	// Kind is google, apple, email or username, or one added since.
	Kind    string    `json:"kind"`
	AddedAt time.Time `json:"addedAt"`
}

// SignInWays is how the person signs in.
type SignInWays struct {
	// Ways is the oldest first.
	Ways []SignInWay `json:"ways"`
	// Password says the account signs in with a password garam
	// verifies.
	Password bool `json:"password"`
	// Providers are the ways this garam can add.
	Providers []string `json:"providers"`
}

// Session is one of the person's sign-ins.
type Session struct {
	ID string `json:"id"`
	// Browser says it is a browser's, and not an app's or a
	// terminal's.
	Browser bool `json:"browser"`
	// Name is what a device said it is, empty where it said nothing.
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	// UsedAt is when an app's session was last renewed, absent for
	// others.
	UsedAt *time.Time `json:"usedAt,omitempty"`
	// Current says it is this app's.
	Current bool `json:"current"`
}

// SignInWays reads how the person signs in. Where garam does not say
// what it can add, none is offered.
func (c *Client) SignInWays(ctx context.Context) (SignInWays, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return SignInWays{}, err
	}
	listed, err := api.ListMySignInsWithResponse(ctx)
	if err != nil {
		return SignInWays{}, errorx.Wrap(err, "read the ways to sign in", errorx.KindUnavailable)
	}
	if listed.JSON200 == nil {
		return SignInWays{}, refusal(listed.HTTPResponse, listed.Body)
	}
	me, err := api.MeWithResponse(ctx)
	if err != nil {
		return SignInWays{}, errorx.Wrap(err, "read who is signed in", errorx.KindUnavailable)
	}
	if me.JSON200 == nil {
		return SignInWays{}, refusal(me.HTTPResponse, me.Body)
	}
	ways := SignInWays{
		Ways:      make([]SignInWay, 0, len(listed.JSON200.Ways)),
		Password:  me.JSON200.HasPassword != nil && *me.JSON200.HasPassword,
		Providers: []string{},
	}
	for _, way := range listed.JSON200.Ways {
		ways.Ways = append(ways.Ways, SignInWay{Kind: string(way.Kind), AddedAt: way.AddedAt})
	}
	// One that cannot be confirmed is not offered.
	if providers, err := api.ListProvidersWithResponse(ctx); err == nil && providers.JSON200 != nil {
		ways.Providers = *providers.JSON200
	}
	return ways, nil
}

// Sessions lists the person's sign-ins, the newest first.
func (c *Client) Sessions(ctx context.Context) ([]Session, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListMySessionsWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "list the devices", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	sessions := make([]Session, 0, len(*resp.JSON200))
	for _, s := range *resp.JSON200 {
		one := Session{
			ID: s.Id, Browser: s.Kind == "browser", CreatedAt: s.CreatedAt,
			UsedAt: s.LastUsedAt, Current: s.Current,
		}
		if s.Name != nil {
			one.Name = *s.Name
		}
		sessions = append(sessions, one)
	}
	return sessions, nil
}

// RevokeSession signs one of the person's sessions out. One already
// gone is what was asked for.
func (c *Client) RevokeSession(ctx context.Context, id string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.RevokeMySessionWithResponse(ctx, id)
	if err != nil {
		return errorx.Wrap(err, "sign the device out", errorx.KindUnavailable)
	}
	switch resp.StatusCode() {
	case http.StatusNoContent, http.StatusNotFound:
		return nil
	}
	return refusal(resp.HTTPResponse, resp.Body)
}
