package account

import (
	"context"
	"mime"
	"net/http"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// Sharing, publishing and exporting Cowork pages are the platform's
// (platform ADR-0299): the signed-in account shares an organization's
// page as the person, and keeps the copy of each personal page the
// person shares, in the desktop's own types, whose JSON is the API's.

// publicLink is where the page published at token is read.
func (c *Client) publicLink(token string) string {
	return c.session.Endpoint + "/p/" + token
}

func sharesOf(drafts []document.ShareDraft) platformsdk.CoworkShareList {
	out := platformsdk.CoworkShareList{Shares: make([]platformsdk.CoworkShareDraft, 0, len(drafts))}
	for _, d := range drafts {
		role := platformsdk.CoworkShareRole(d.Role)
		if role == "" {
			role = platformsdk.CoworkShareComment
		}
		out.Shares = append(out.Shares, platformsdk.CoworkShareDraft{Recipient: d.Recipient, Role: &role})
	}
	return out
}

// orgSharing reads an organization's page's sharing and its comments
// into what the page shows.
func (c *Client) orgSharing(ctx context.Context, api *platformsdk.ClientWithResponses, org, id string, s platformsdk.CoworkSharing) (document.PageSharing, error) {
	var out document.PageSharing
	if err := convert(s, &out); err != nil {
		return document.PageSharing{}, err
	}
	if s.Publication != nil {
		out.PublicLink = c.publicLink(s.Publication.Token)
	}
	resp, err := api.ListCoworkCommentsWithResponse(ctx, org, id, nil)
	if err != nil {
		return document.PageSharing{}, errorx.Wrap(err, "read the comments", errorx.KindUnavailable)
	}
	var comments struct {
		Comments []document.Comment `json:"comments"`
	}
	if err := decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &comments); err != nil {
		return document.PageSharing{}, err
	}
	out.Comments = comments.Comments
	return out, nil
}

// OrgCoworkSharing reads who a page of the organization is shared with,
// its public link and its comments.
func (c *Client) OrgCoworkSharing(ctx context.Context, org, id string) (document.PageSharing, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.PageSharing{}, err
	}
	resp, err := api.GetCoworkSharingWithResponse(ctx, org, id)
	if err != nil {
		return document.PageSharing{}, errorx.Wrap(err, "read who the page is shared with", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return document.PageSharing{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return c.orgSharing(ctx, api, org, id, *resp.JSON200)
}

// SetOrgCoworkShares sets who an organization's page is shared with.
func (c *Client) SetOrgCoworkShares(ctx context.Context, org, id string, shares []document.ShareDraft) (document.PageSharing, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.PageSharing{}, err
	}
	resp, err := api.SetCoworkSharesWithResponse(ctx, org, id, sharesOf(shares))
	if err != nil {
		return document.PageSharing{}, errorx.Wrap(err, "share the page", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return document.PageSharing{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return c.orgSharing(ctx, api, org, id, *resp.JSON200)
}

// PublishOrgCoworkNode publishes a page of the organization at a public
// link, and answers its sharing.
func (c *Client) PublishOrgCoworkNode(ctx context.Context, org, id string) (document.PageSharing, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.PageSharing{}, err
	}
	resp, err := api.PublishCoworkNodeWithResponse(ctx, org, id)
	if err != nil {
		return document.PageSharing{}, errorx.Wrap(err, "publish the page", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return document.PageSharing{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return c.OrgCoworkSharing(ctx, org, id)
}

// UnpublishOrgCoworkNode takes a page of the organization off its
// public link, and answers its sharing.
func (c *Client) UnpublishOrgCoworkNode(ctx context.Context, org, id string) (document.PageSharing, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.PageSharing{}, err
	}
	resp, err := api.UnpublishCoworkNodeWithResponse(ctx, org, id)
	if err != nil {
		return document.PageSharing{}, errorx.Wrap(err, "unpublish the page", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return document.PageSharing{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return c.OrgCoworkSharing(ctx, org, id)
}

// CommentOrgCoworkNode comments on a page of the organization as the
// person, and answers its sharing.
func (c *Client) CommentOrgCoworkNode(ctx context.Context, org, id, body string) (document.PageSharing, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.PageSharing{}, err
	}
	resp, err := api.CommentCoworkNodeWithResponse(ctx, org, id, platformsdk.CoworkCommentDraft{Body: body})
	if err != nil {
		return document.PageSharing{}, errorx.Wrap(err, "comment", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return document.PageSharing{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return c.OrgCoworkSharing(ctx, org, id)
}

// ExportOrgCoworkNode reads a page of the organization as a file.
func (c *Client) ExportOrgCoworkNode(ctx context.Context, org, id string, format document.ExportFormat) (document.ExportFile, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.ExportFile{}, err
	}
	resp, err := api.ExportCoworkNodeWithResponse(ctx, org, id,
		&platformsdk.ExportCoworkNodeParams{Format: platformsdk.CoworkExportFormat(format)})
	if err != nil {
		return document.ExportFile{}, errorx.Wrap(err, "export the page", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusOK {
		return document.ExportFile{}, refusal(resp.HTTPResponse, resp.Body)
	}
	out := document.ExportFile{Name: "page." + exportExtension(format), MediaType: "text/markdown", Content: string(resp.Body)}
	if format == document.ExportHTML {
		out.MediaType = "text/html"
	}
	if _, params, err := mime.ParseMediaType(resp.HTTPResponse.Header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		out.Name = params["filename"]
	}
	return out, nil
}

// exportExtension is the extension of a file of format.
func exportExtension(format document.ExportFormat) string {
	if format == document.ExportHTML {
		return "html"
	}
	return "md"
}

// SharedCopies reads the person's shared personal pages, without their
// bodies.
func (c *Client) SharedCopies(ctx context.Context) (document.SharedCopies, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.SharedCopies{}, err
	}
	resp, err := api.ListCoworkCopiesWithResponse(ctx)
	if err != nil {
		return document.SharedCopies{}, errorx.Wrap(err, "list the shared pages", errorx.KindUnavailable)
	}
	var out document.SharedCopies
	return out, decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out)
}

// SharedCopy reads the copy of the personal page source with its body,
// who it is shared with and its comments.
func (c *Client) SharedCopy(ctx context.Context, source string) (document.SharedCopy, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.SharedCopy{}, err
	}
	resp, err := api.GetCoworkCopyWithResponse(ctx, source)
	if err != nil {
		return document.SharedCopy{}, errorx.Wrap(err, "read the shared page", errorx.KindUnavailable)
	}
	var out document.SharedCopy
	return out, decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out)
}

// PutSharedCopy makes the copy of the personal page source, over
// version 0, or brings it in step over the version this PC last read.
// A write over any other version answers document.ErrCopyVersion.
func (c *Client) PutSharedCopy(ctx context.Context, source, name, body string, version int) (document.SharedCopy, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.SharedCopy{}, err
	}
	resp, err := api.PutCoworkCopyWithResponse(ctx, source, platformsdk.CoworkCopyWrite{Name: name, Body: body, Version: version})
	if err != nil {
		return document.SharedCopy{}, errorx.Wrap(err, "keep the shared page", errorx.KindUnavailable)
	}
	if resp.StatusCode() == http.StatusConflict {
		return document.SharedCopy{}, document.ErrCopyVersion
	}
	var out document.SharedCopy
	return out, decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out)
}

// DeleteSharedCopy deletes the copy of the personal page source, which
// stops sharing it. With the revision of its comments that this PC has
// kept, a copy something was said on since is left, and answers
// document.ErrCopyComments; nil deletes it whatever was said.
func (c *Client) DeleteSharedCopy(ctx context.Context, source string, commentsRevision *int64) error {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeleteCoworkCopyWithResponse(ctx, source,
		&platformsdk.DeleteCoworkCopyParams{CommentsRevision: commentsRevision})
	if err != nil {
		return errorx.Wrap(err, "stop sharing the page", errorx.KindUnavailable)
	}
	if resp.StatusCode() == http.StatusNoContent || resp.StatusCode() == http.StatusNotFound {
		return nil
	}
	err = commentRefusal(resp.HTTPResponse, resp.Body)
	if document.Coded(err, document.CodeCopyComments) {
		return document.ErrCopyComments
	}
	return err
}

// SetSharedCopyShares sets who the copy of the personal page source is
// shared with.
func (c *Client) SetSharedCopyShares(ctx context.Context, source string, shares []document.ShareDraft) (document.SharedCopy, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.SharedCopy{}, err
	}
	resp, err := api.SetCoworkCopySharesWithResponse(ctx, source, sharesOf(shares))
	if err != nil {
		return document.SharedCopy{}, errorx.Wrap(err, "share the page", errorx.KindUnavailable)
	}
	var out document.SharedCopy
	return out, decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out)
}

// CommentSharedCopy comments on the copy of the personal page source as
// its owner.
func (c *Client) CommentSharedCopy(ctx context.Context, source, body string) error {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.CommentCoworkCopyWithResponse(ctx, source, platformsdk.CoworkCommentDraft{Body: body})
	if err != nil {
		return errorx.Wrap(err, "comment", errorx.KindUnavailable)
	}
	if resp.JSON201 == nil {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// CoworkRecipients reads who the person may share a personal page with:
// the people and active bots of the organizations they are in.
func (c *Client) CoworkRecipients(ctx context.Context) ([]document.Recipient, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListCoworkRecipientsWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "read who the page may be shared with", errorx.KindUnavailable)
	}
	var out struct {
		Recipients []document.Recipient `json:"recipients"`
	}
	return out.Recipients, decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out)
}
