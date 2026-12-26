package account

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// Webhooks is the automation.Webhooks over the client, as the signed-in
// person.
type Webhooks struct{ bots RegisteredBots }

var _ automation.Webhooks = Webhooks{}

// Webhooks is the webhooks of the person's automations for the bots on
// this PC.
func (p RegisteredBots) Webhooks() Webhooks { return Webhooks{bots: p} }

// webhookRefusal reads a refusal of a webhook's route. A garam without
// the route has no webhooks.
func webhookRefusal(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	var r refused
	if errors.As(err, &r) {
		if code, _, ok := errorx.CodeOf(r.err); ok && code == codeUnsupported {
			return automation.ErrUnserved
		}
	}
	return err
}

// SignedIn implements automation.Webhooks.
func (w Webhooks) SignedIn(ctx context.Context) error {
	ctx, cancel := w.bots.Client.bounded(ctx)
	defer cancel()
	_, err := w.bots.Client.session.SignedIn(ctx)
	return err
}

// Hooks implements automation.Webhooks.
func (w Webhooks) Hooks(ctx context.Context) (map[string]automation.Hook, error) {
	ctx, cancel := w.bots.Client.bounded(ctx)
	defer cancel()
	api, err := w.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListMyWebhooksWithResponse(ctx, &platformsdk.ListMyWebhooksParams{Pc: w.bots.PC})
	if err != nil {
		return nil, errorx.Wrap(err, "list the webhooks", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, webhookRefusal(resp.HTTPResponse, resp.Body)
	}
	out := make(map[string]automation.Hook, len(resp.JSON200.Items))
	for _, hook := range resp.JSON200.Items {
		out[hook.Automation] = automation.Hook{Address: hook.Address, Bot: hook.Bot}
	}
	return out, nil
}

// Put implements automation.Webhooks.
func (w Webhooks) Put(ctx context.Context, id, bot string) (string, string, error) {
	ctx, cancel := w.bots.Client.bounded(ctx)
	defer cancel()
	api, err := w.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return "", "", err
	}
	resp, err := api.PutMyWebhookWithResponse(ctx, id, platformsdk.WebhookPut{Bot: bot})
	if err != nil {
		return "", "", errorx.Wrap(err, "make the webhook", errorx.KindUnavailable)
	}
	switch {
	case resp.JSON201 != nil:
		return resp.JSON201.Webhook.Address, resp.JSON201.Secret, nil
	case resp.JSON200 != nil:
		return resp.JSON200.Webhook.Address, "", nil
	}
	return "", "", webhookRefusal(resp.HTTPResponse, resp.Body)
}

// ReplaceSecret implements automation.Webhooks.
func (w Webhooks) ReplaceSecret(ctx context.Context, id string) (string, error) {
	ctx, cancel := w.bots.Client.bounded(ctx)
	defer cancel()
	api, err := w.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	resp, err := api.ReplaceMyWebhookSecretWithResponse(ctx, id)
	if err != nil {
		return "", errorx.Wrap(err, "replace the webhook's secret", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return "", webhookRefusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON200.Secret, nil
}

// Delete implements automation.Webhooks.
func (w Webhooks) Delete(ctx context.Context, id string) error {
	ctx, cancel := w.bots.Client.bounded(ctx)
	defer cancel()
	api, err := w.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeleteMyWebhookWithResponse(ctx, id)
	if err != nil {
		return errorx.Wrap(err, "delete the webhook", errorx.KindUnavailable)
	}
	if resp.HTTPResponse.StatusCode != http.StatusNoContent {
		return webhookRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// Requests implements automation.Webhooks.
func (w Webhooks) Requests(ctx context.Context) ([]automation.Request, error) {
	ctx, cancel := w.bots.Client.bounded(ctx)
	defer cancel()
	api, err := w.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListMyWebhookRequestsWithResponse(ctx, &platformsdk.ListMyWebhookRequestsParams{Pc: w.bots.PC})
	if err != nil {
		return nil, errorx.Wrap(err, "list the requests from outside", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, webhookRefusal(resp.HTTPResponse, resp.Body)
	}
	ahead := clockAhead(resp.HTTPResponse, time.Now())
	out := make([]automation.Request, 0, len(resp.JSON200.Items))
	for _, r := range resp.JSON200.Items {
		request := automation.Request{
			ID: r.Id.String(), Automation: r.Automation, ReceivedAt: r.ReceivedAt.Add(ahead), Body: r.Body, Cut: r.Cut,
		}
		if r.Event != nil {
			request.Event = *r.Event
		}
		out = append(out, request)
	}
	return out, nil
}

// clockAhead is how far this PC's clock is ahead of garam's, read off
// the date of an answer that came at now; zero where it names none. The
// date is in whole seconds, so it errs toward a PC further ahead, and a
// request received just before an automation was turned on may be taken.
func clockAhead(resp *http.Response, now time.Time) time.Duration {
	sent, err := http.ParseTime(resp.Header.Get("Date"))
	if err != nil {
		return 0
	}
	return now.Sub(sent)
}

// Take implements automation.Webhooks.
func (w Webhooks) Take(ctx context.Context, id string) error {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return errorx.Wrap(err, "read the request's id", errorx.KindInvalidArgument)
	}
	ctx, cancel := w.bots.Client.bounded(ctx)
	defer cancel()
	api, err := w.bots.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.TakeMyWebhookRequestWithResponse(ctx, parsed)
	if err != nil {
		return errorx.Wrap(err, "take the request from outside", errorx.KindUnavailable)
	}
	if resp.HTTPResponse.StatusCode != http.StatusNoContent {
		return webhookRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}
