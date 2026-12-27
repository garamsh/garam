package account

import (
	"context"
	"net/http"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// Status is whether a bot can take a message, as garam judges it from
// what its place reported and by garam's own clock (ADR-0197).
type Status string

// The statuses the route answers; any other the route may answer
// later reads as Unknown.
const (
	StatusTrue    Status = "True"
	StatusFalse   Status = "False"
	StatusUnknown Status = "Unknown"
)

// longPoll is how long one availability request is held for a change:
// the route's most (ADR-0197 decision 5).
const longPoll = 50

// Availability is one answer of the availability route.
type Availability struct {
	Status Status `json:"status"`
	// Reason is why, for a person to read; act on Status.
	Reason string `json:"reason"`
	// Version is what the next call names as After.
	Version int64 `json:"version"`
	// Since is garam's time of the last change of status or reason.
	Since time.Time `json:"since"`
	// LastContactAt is garam's time of the place's last request, where
	// it has made one.
	LastContactAt *time.Time `json:"lastContactAt"`
}

// Availability reads whether b can take a message. A nil after reads
// the current answer at once; one that names the version the caller
// holds is held until the version moves or the poll's wait ends, and
// then answers the version it holds, so the caller asks again. Where b's
// place is named, the answer is what garam judges with what the place
// made of the bot's setup (standings).
func (c *Client) Availability(ctx context.Context, b Bot, after *int64) (Availability, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return Availability{}, err
	}
	params := platformsdk.GetBotAvailabilityParams{}
	if after != nil {
		wait := longPoll
		params.After, params.Wait = after, &wait
	}
	resp, err := api.GetBotAvailabilityWithResponse(ctx, b.Place.Org, b.ID, &params)
	if err != nil {
		return Availability{}, errorx.Wrap(err, "read availability", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return Availability{}, refusal(resp.HTTPResponse, resp.Body)
	}
	a := resp.JSON200
	status := Status(a.Status)
	if status != StatusTrue && status != StatusFalse {
		status = StatusUnknown
	}
	reason := a.Reason
	if b.Place.GRN != "" {
		status, reason = newStandings(api, b.Place.Org).of(ctx, b.Place.GRN, b.ID, status, reason)
	}
	return Availability{Status: status, Reason: reason, Version: a.Version, Since: a.Since, LastContactAt: a.LastContactAt}, nil
}

// StartWorkspace asks garam to start again the workspace that the place
// of org's declared bot id stopped on its own (bot ADR 0093). garam
// writes the word into the bot's declaration, and the place starts the
// workspace once on it. Only one who may place the bot is answered.
func (c *Client) StartWorkspace(ctx context.Context, org, id string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.StartBotWorkspaceWithResponse(ctx, org, id)
	if err != nil {
		return errorx.Wrap(err, "start a bot's workspace", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}
