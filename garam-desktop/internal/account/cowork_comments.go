package account

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// The comments of a page on the platform (ADR-0379): an organization's
// page where on names a Space, one shared with the person where it
// names a Share, and otherwise the copy of the person's own page.

// commentRefusal is refusal with the problem's code kept, which says
// which refusal of a comment it was.
func commentRefusal(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	var e platformsdk.Error
	if json.Unmarshal(body, &e) != nil || e.Reason == nil || e.Detail == nil || !strings.HasPrefix(*e.Reason, "cowork.") {
		return err
	}
	return errorx.NewWithCode(errorx.KindOf(err), *e.Reason, *e.Detail, nil)
}

// ListComments reads one page of the conversations q picks.
func (c *Client) ListComments(ctx context.Context, on document.CommentedPage, q document.CommentQuery) (document.CommentList, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CommentList{}, err
	}
	var thread, after *string
	var resolved *bool
	if q.Thread != "" {
		thread = &q.Thread
	}
	if q.After != "" {
		after = &q.After
	}
	if q.Resolved {
		resolved = &q.Resolved
	}
	var (
		resp     *http.Response
		body     []byte
		answered *platformsdk.CoworkCommentList
	)
	switch {
	case on.Share != "":
		r, rerr := api.ListCoworkSharedPageCommentsWithResponse(ctx, on.Share,
			&platformsdk.ListCoworkSharedPageCommentsParams{Thread: thread, Resolved: resolved, PageToken: after})
		if err = rerr; err == nil {
			resp, body, answered = r.HTTPResponse, r.Body, r.JSON200
		}
	case on.Space != "":
		r, rerr := api.ListCoworkCommentsWithResponse(ctx, on.Space, on.Page,
			&platformsdk.ListCoworkCommentsParams{Thread: thread, Resolved: resolved, PageToken: after})
		if err = rerr; err == nil {
			resp, body, answered = r.HTTPResponse, r.Body, r.JSON200
		}
	default:
		r, rerr := api.ListCoworkCopyCommentsWithResponse(ctx, on.Page,
			&platformsdk.ListCoworkCopyCommentsParams{Thread: thread, Resolved: resolved, PageToken: after})
		if err = rerr; err == nil {
			resp, body, answered = r.HTTPResponse, r.Body, r.JSON200
		}
	}
	if err != nil {
		return document.CommentList{}, errorx.Wrap(err, "read the comments", errorx.KindUnavailable)
	}
	if answered == nil {
		return document.CommentList{}, commentRefusal(resp, body)
	}
	var out document.CommentList
	return out, convert(*answered, &out)
}

// AddComment comments on the page as the person.
func (c *Client) AddComment(ctx context.Context, on document.CommentedPage, draft document.CommentDraft) (document.Comment, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Comment{}, err
	}
	var sent platformsdk.CoworkCommentDraft
	if err := convert(draft, &sent); err != nil {
		return document.Comment{}, err
	}
	var (
		resp     *http.Response
		body     []byte
		answered *platformsdk.CoworkComment
	)
	switch {
	case on.Share != "":
		r, rerr := api.CommentCoworkSharedPageWithResponse(ctx, on.Share, sent)
		if err = rerr; err == nil {
			resp, body, answered = r.HTTPResponse, r.Body, r.JSON201
		}
	case on.Space != "":
		r, rerr := api.CommentCoworkNodeWithResponse(ctx, on.Space, on.Page, sent)
		if err = rerr; err == nil {
			resp, body, answered = r.HTTPResponse, r.Body, r.JSON201
		}
	default:
		r, rerr := api.CommentCoworkCopyWithResponse(ctx, on.Page, sent)
		if err = rerr; err == nil {
			resp, body, answered = r.HTTPResponse, r.Body, r.JSON201
		}
	}
	if err != nil {
		return document.Comment{}, errorx.Wrap(err, "comment", errorx.KindUnavailable)
	}
	if answered == nil {
		return document.Comment{}, commentRefusal(resp, body)
	}
	var out document.Comment
	return out, convert(*answered, &out)
}

// ChangeComment changes a comment's words, or resolves or reopens its
// conversation.
func (c *Client) ChangeComment(ctx context.Context, on document.CommentedPage, id string, change document.CommentChange) (document.Comment, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.Comment{}, err
	}
	sent := platformsdk.CoworkCommentChange{Body: change.Body, Resolved: change.Resolved}
	var (
		resp     *http.Response
		body     []byte
		answered *platformsdk.CoworkComment
	)
	switch {
	case on.Share != "":
		r, rerr := api.ChangeCoworkSharedPageCommentWithResponse(ctx, on.Share, id, sent)
		if err = rerr; err == nil {
			resp, body, answered = r.HTTPResponse, r.Body, r.JSON200
		}
	case on.Space != "":
		r, rerr := api.ChangeCoworkCommentWithResponse(ctx, on.Space, on.Page, id, sent)
		if err = rerr; err == nil {
			resp, body, answered = r.HTTPResponse, r.Body, r.JSON200
		}
	default:
		r, rerr := api.ChangeCoworkCopyCommentWithResponse(ctx, on.Page, id, sent)
		if err = rerr; err == nil {
			resp, body, answered = r.HTTPResponse, r.Body, r.JSON200
		}
	}
	if err != nil {
		return document.Comment{}, errorx.Wrap(err, "change the comment", errorx.KindUnavailable)
	}
	if answered == nil {
		return document.Comment{}, commentRefusal(resp, body)
	}
	var out document.Comment
	return out, convert(*answered, &out)
}

// DeleteComment deletes a comment.
func (c *Client) DeleteComment(ctx context.Context, on document.CommentedPage, id string) error {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	var (
		resp *http.Response
		body []byte
	)
	switch {
	case on.Share != "":
		r, rerr := api.DeleteCoworkSharedPageCommentWithResponse(ctx, on.Share, id)
		if err = rerr; err == nil {
			resp, body = r.HTTPResponse, r.Body
		}
	case on.Space != "":
		r, rerr := api.DeleteCoworkCommentWithResponse(ctx, on.Space, on.Page, id)
		if err = rerr; err == nil {
			resp, body = r.HTTPResponse, r.Body
		}
	default:
		r, rerr := api.DeleteCoworkCopyCommentWithResponse(ctx, on.Page, id)
		if err = rerr; err == nil {
			resp, body = r.HTTPResponse, r.Body
		}
	}
	if err != nil {
		return errorx.Wrap(err, "delete the comment", errorx.KindUnavailable)
	}
	if resp.StatusCode != http.StatusNoContent {
		return commentRefusal(resp, body)
	}
	return nil
}
