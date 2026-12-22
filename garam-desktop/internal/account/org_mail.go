package account

import (
	"context"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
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

// OrgMailPage is one page of the organizations' mail, newest first.
// NextPageToken reads the older page after it, and is empty at the
// oldest.
type OrgMailPage struct {
	Mail          []OrgMail `json:"mail"`
	NextPageToken string    `json:"nextPageToken,omitempty"`
	// Orgs is how each organization went, where garam says.
	Orgs []document.OrgRead `json:"orgs,omitempty"`
}

// MyOrgMail reads a page of the mail every member of an organization
// was sent that reached the signed-in person, from every organization,
// or from only alone where it names one, newest first, as many as the
// platform answers a page: the newest page, or with the token a page
// answered, the page after it. Mail is never nil.
func (c *Client) MyOrgMail(ctx context.Context, only, pageToken string) (OrgMailPage, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return OrgMailPage{}, err
	}
	params := &platformsdk.ListMyOrgMailParams{OnlyOrg: optionalText(only)}
	if pageToken != "" {
		params.PageToken = &pageToken
	}
	resp, err := api.ListMyOrgMailWithResponse(ctx, params)
	if err != nil {
		return OrgMailPage{}, errorx.Wrap(err, "read the organizations' mail", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return OrgMailPage{}, refusal(resp.HTTPResponse, resp.Body)
	}
	out := OrgMailPage{Mail: make([]OrgMail, 0, len(resp.JSON200.Mail))}
	for _, m := range resp.JSON200.Mail {
		out.Mail = append(out.Mail, OrgMail{
			ID: m.Id, Organization: lastSegment(m.Org), OrganizationName: m.OrgName, SenderName: m.SenderName,
			Subject: m.Subject, Body: m.Body, SentAt: m.SentAt,
		})
	}
	out.Orgs = orgReads(resp.JSON200.Orgs)
	if resp.JSON200.NextPageToken != nil {
		out.NextPageToken = *resp.JSON200.NextPageToken
	}
	return out, nil
}

// orgReads is how each organization of an answer went.
func orgReads(reads *platformsdk.OrgReads) []document.OrgRead {
	if reads == nil {
		return nil
	}
	out := make([]document.OrgRead, 0, len(*reads))
	for _, r := range *reads {
		out = append(out, document.OrgRead{Org: r.Org, Name: r.Name, State: string(r.State)})
	}
	return out
}
