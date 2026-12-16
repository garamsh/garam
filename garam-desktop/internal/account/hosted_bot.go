package account

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/hostedbot"
)

// HostedBots is the hostedbot.Platform over the client: the requests,
// the approval and giving the bot back as the signed-in person, and the
// enrollment with the bootstrap secret alone (ADR-0315).
type HostedBots struct {
	Client *Client
}

var _ hostedbot.Platform = HostedBots{}

// Requests implements hostedbot.Platform.
func (p HostedBots) Requests(ctx context.Context) ([]hostedbot.Request, error) {
	all, err := p.Client.MyBotRequests(ctx)
	if err != nil {
		return nil, err
	}
	requests := make([]hostedbot.Request, len(all))
	for i, r := range all {
		requests[i] = hostedbot.Request{
			ID: r.ID, Organization: r.Organization, Name: r.Name, SOUL: r.Soul, State: r.State, Bot: r.Bot,
		}
	}
	return requests, nil
}

// Approve implements hostedbot.Platform.
func (p HostedBots) Approve(ctx context.Context, request string, a hostedbot.Approval) (hostedbot.Approved, error) {
	e, err := p.Client.HostBotRequest(ctx, request, HostApproval{
		RequestID: a.Enrollment, HostName: a.HostName, ExpiresAt: a.Expires, SecretSHA256: a.SecretSHA256,
	})
	if err != nil {
		return hostedbot.Approved{}, err
	}
	return hostedbot.Approved{Record: e.Record, Supervisor: e.Supervisor, EnrollmentURL: e.EnrollmentURL}, nil
}

// Enroll implements hostedbot.Platform.
func (p HostedBots) Enroll(ctx context.Context, url, secret, enrollment string) (string, error) {
	return p.Client.EnrollHost(ctx, url, secret, enrollment)
}

// SetIsolation implements hostedbot.Platform.
func (p HostedBots) SetIsolation(ctx context.Context, request, isolation string) error {
	return p.Client.SetBotRequestHostIsolation(ctx, request, isolation)
}

// GiveBack implements hostedbot.Platform.
func (p HostedBots) GiveBack(ctx context.Context, request string) error {
	return p.Client.UnhostBotRequest(ctx, request)
}
