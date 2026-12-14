package account

import (
	"context"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// OrgMail is one mail an organization's administrator sent to every
// member, as the member who was sent it reads it (ADR-0282).
type OrgMail struct {
	ID string `json:"id"`
	// Organization is the organization's slug.
	Organization     string `json:"organization"`
	OrganizationName string `json:"organizationName"`
	// SenderName is the name of the administrator who sent it.
	SenderName string    `json:"senderName"`
	Subject    string    `json:"subject"`
	Body       string    `json:"body"`
	SentAt     time.Time `json:"sentAt"`
}

// OrgMailLimit is how many mails one read answers, the platform's most.
const OrgMailLimit = 100

// MyOrgMail lists the mail every member of an organization was sent that
// reached the signed-in person, from every organization, newest first,
// OrgMailLimit at most. Given the time and id of the oldest mail held it
// lists what is older than that mail, so mails of one instant are
// neither skipped nor repeated between pages; a zero time lists the
// newest.
func (c *Client) MyOrgMail(ctx context.Context, before time.Time, beforeID string) ([]OrgMail, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	limit := OrgMailLimit
	params := &platformsdk.ListMyOrgMailParams{Limit: &limit}
	if !before.IsZero() {
		params.Before = &before
		params.BeforeId = &beforeID
	}
	resp, err := api.ListMyOrgMailWithResponse(ctx, params)
	if err != nil {
		return nil, errorx.Wrap(err, "read the organizations' mail", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]OrgMail, 0, len(resp.JSON200.Mail))
	for _, m := range resp.JSON200.Mail {
		out = append(out, OrgMail{
			ID: m.Id, Organization: lastSegment(m.Org), OrganizationName: m.OrgName, SenderName: m.SenderName,
			Subject: m.Subject, Body: m.Body, SentAt: m.SentAt,
		})
	}
	return out, nil
}
