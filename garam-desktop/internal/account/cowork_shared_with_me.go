package account

import (
	"context"
	"mime"
	"net/http"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// SharedWithMe reads the pages others shared with the account, without
// their bodies.
func (c *Client) SharedWithMe(ctx context.Context) ([]document.SharedPage, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListCoworkSharedWithMeWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "list the pages shared with you", errorx.KindUnavailable)
	}
	var out struct {
		Pages []document.SharedPage `json:"pages"`
	}
	return out.Pages, decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out)
}

// SharedPage reads one page shared with the account, with its body.
func (c *Client) SharedPage(ctx context.Context, share string) (document.SharedPage, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.SharedPage{}, err
	}
	resp, err := api.GetCoworkSharedPageWithResponse(ctx, share)
	if err != nil {
		return document.SharedPage{}, errorx.Wrap(err, "read the shared page", errorx.KindUnavailable)
	}
	var out document.SharedPage
	return out, decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out)
}

// ChangeSharedPage writes the body of a page shared with the account to
// edit, over version: a personal page's copy that changed since refuses
// it.
func (c *Client) ChangeSharedPage(ctx context.Context, share, body string, version int) (document.SharedPage, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.SharedPage{}, err
	}
	resp, err := api.ChangeCoworkSharedPageWithResponse(ctx, share,
		platformsdk.CoworkSharedChange{Body: body, Version: version})
	if err != nil {
		return document.SharedPage{}, errorx.Wrap(err, "change the shared page", errorx.KindUnavailable)
	}
	var out document.SharedPage
	return out, decoded(resp.HTTPResponse, resp.Body, resp.JSON200, &out)
}

// ExportSharedPage reads a page shared with the account as a file.
func (c *Client) ExportSharedPage(ctx context.Context, share string, format document.ExportFormat) (document.ExportFile, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.ExportFile{}, err
	}
	resp, err := api.ExportCoworkSharedPageWithResponse(ctx, share,
		&platformsdk.ExportCoworkSharedPageParams{Format: platformsdk.CoworkExportFormat(format)})
	if err != nil {
		return document.ExportFile{}, errorx.Wrap(err, "export the page", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusOK {
		return document.ExportFile{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return exported(resp.HTTPResponse, resp.Body, format), nil
}

// exported is the file an export answered.
func exported(resp *http.Response, body []byte, format document.ExportFormat) document.ExportFile {
	out := document.ExportFile{Name: "page." + exportExtension(format), MediaType: "text/markdown", Content: string(body)}
	if format == document.ExportHTML {
		out.MediaType = "text/html"
	}
	if _, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		out.Name = params["filename"]
	}
	return out
}
