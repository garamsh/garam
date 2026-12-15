package account

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	"github.com/garamsh/garam/lib/platform-sdk-go/machine"
)

// HostApproval is the person's approval of this PC as the host of the
// bot a request created (ADR-0315): the identifier the PC chose, what
// the organization calls the PC, when the approval stops being
// spendable, and the SHA-256 of the bootstrap secret the PC keeps.
type HostApproval struct {
	RequestID    string
	HostName     string
	ExpiresAt    time.Time
	SecretSHA256 string
}

// HostEnrollment is what the platform answers a host approval with.
type HostEnrollment struct {
	Agent      string
	Supervisor string
	// EnrollmentURL is where the PC spends the approval.
	EnrollmentURL string
}

// HostBotRequest approves this PC as the host of the bot the accepted
// request id created. The same approval again answers the same.
func (c *Client) HostBotRequest(ctx context.Context, id string, a HostApproval) (HostEnrollment, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return HostEnrollment{}, err
	}
	resp, err := api.HostBotCreationRequestWithResponse(ctx, id, platformsdk.BotCreationHostApproval{
		RequestId: a.RequestID, HostName: a.HostName, ExpiresAt: a.ExpiresAt, SecretSha256: a.SecretSHA256,
	})
	if err != nil {
		return HostEnrollment{}, errorx.Wrap(err, "approve this PC as the bot's host", errorx.KindUnavailable)
	}
	got := resp.JSON201
	if got == nil {
		got = resp.JSON200
	}
	if got == nil {
		return HostEnrollment{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return HostEnrollment{Agent: got.AgentGrn, Supervisor: got.SupervisorGrn, EnrollmentURL: got.EnrollmentUrl}, nil
}

// UnhostBotRequest gives the bot back: the platform revokes this PC's
// supervisor of it, and the bot stays the organization's.
func (c *Client) UnhostBotRequest(ctx context.Context, id string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.UnhostBotCreationRequestWithResponse(ctx, id)
	if err != nil {
		return errorx.Wrap(err, "give the bot back", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// SetBotRequestHostIsolation tells the organization how the hosted bot
// is isolated on this PC, isolated or on_this_pc.
func (c *Client) SetBotRequestHostIsolation(ctx context.Context, id, isolation string) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.SetBotCreationRequestHostIsolationWithResponse(ctx, id,
		platformsdk.BotIsolationBody{Isolation: platformsdk.BotIsolation(isolation)})
	if err != nil {
		return errorx.Wrap(err, "tell the organization how the bot is isolated", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// standaloneContract is the enrollment contract the PC speaks
// (ADR-0100, ADR-0118).
const standaloneContract = "standalone-enrollment.v2"

// enrollmentPath is the machine route the platform answers the
// approval's enrollment URL with.
const enrollmentPath = "/agent-enrollments"

// EnrollHost spends the approval at enrollmentURL with the bootstrap
// secret, whose SHA-256 the approval holds, and answers the
// supervisor's credential. The call carries no session: the secret is
// its authentication.
func (c *Client) EnrollHost(ctx context.Context, enrollmentURL, secret, requestID string) (string, error) {
	base, ok := strings.CutSuffix(enrollmentURL, enrollmentPath)
	if u, err := url.Parse(enrollmentURL); !ok || err != nil || u.Scheme != "https" || u.Host == "" {
		return "", errorx.New(errorx.KindUnavailable, "the platform named no https address to enroll this PC at")
	}
	client, err := machine.NewClientWithResponses(base, machine.WithHTTPClient(&http.Client{Timeout: time.Minute}))
	if err != nil {
		return "", errorx.Wrap(err, "enroll this PC as the bot's host", errorx.KindInternal)
	}
	resp, err := client.EnrollStandaloneAgentWithResponse(ctx,
		&machine.EnrollStandaloneAgentParams{StandaloneContractVersion: standaloneContract},
		machine.StandaloneEnrollmentRequest{RequestId: requestID},
		func(_ context.Context, r *http.Request) error {
			r.Header.Set("Authorization", "Garam-Bootstrap "+secret)
			return nil
		})
	if err != nil {
		return "", errorx.Wrap(err, "enroll this PC as the bot's host", errorx.KindUnavailable)
	}
	got := resp.JSON201
	if got == nil {
		got = resp.JSON200
	}
	if got == nil {
		return "", refusal(resp.HTTPResponse, resp.Body)
	}
	return got.Credential, nil
}
