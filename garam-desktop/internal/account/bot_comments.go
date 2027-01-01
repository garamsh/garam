package account

import (
	"context"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// BotComments is the bottool.Comments of an organization over the
// platform: each call presents the registered bot's delegated token for
// what its route needs, so the platform decides what the bot may read
// and say (ADR-0379 decision 9).
type BotComments struct {
	Client *Client
	Acting Acting
}

var _ bottool.Comments = BotComments{}

// Comments is the bottool.Comments of the bots that act through p's
// client, each as itself.
func (p RegisteredBots) Comments(acting Acting) bottool.Comments {
	return BotComments{Client: p.Client, Acting: acting}
}

func (b BotComments) as(ctx context.Context, bot string, scope ...string) (*platformsdk.ClientWithResponses, registeredbot.Acting, error) {
	return BotTasks(b).as(ctx, bot, scope...)
}

// Title implements bottool.Comments.
func (b BotComments) Title(ctx context.Context, bot, page string) (string, error) {
	api, a, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return "", err
	}
	resp, err := api.GetCoworkNodeWithResponse(ctx, a.Organization, page)
	if err != nil {
		return "", errorx.Wrap(err, "read the page", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return "", taskRefusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON200.Name, nil
}

// List implements bottool.Comments.
func (b BotComments) List(
	ctx context.Context, bot string, on document.CommentedPage, q document.CommentQuery,
) (document.CommentList, error) {
	api, a, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return document.CommentList{}, err
	}
	params := &platformsdk.ListCoworkCommentsParams{Thread: optional(q.Thread), PageToken: optional(q.After)}
	if q.Resolved {
		params.Resolved = &q.Resolved
	}
	resp, err := api.ListCoworkCommentsWithResponse(ctx, a.Organization, on.Page, params)
	if err != nil {
		return document.CommentList{}, errorx.Wrap(err, "read the comments", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return document.CommentList{}, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	if resp.JSON200.Threads == nil {
		return document.CommentList{}, document.ErrUnsupported
	}
	var out document.CommentList
	err = convert(*resp.JSON200, &out)
	return out, err
}

// Blocks implements bottool.Comments.
func (b BotComments) Blocks(ctx context.Context, bot, page string) ([]document.CommentBlock, error) {
	api, a, err := b.as(ctx, bot, actionDocumentRead)
	if err != nil {
		return nil, err
	}
	resp, err := api.ListCoworkPageBlocksWithResponse(ctx, a.Organization, page)
	if err != nil {
		return nil, errorx.Wrap(err, "read the page's lines", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]document.CommentBlock, 0, len(resp.JSON200.Blocks))
	for _, one := range resp.JSON200.Blocks {
		out = append(out, document.CommentBlock{ID: one.Id, Text: one.Text})
	}
	return out, nil
}

// Add implements bottool.Comments. A comment on words of the page asks
// to read it too, since the answer tells whether the page holds them.
// One that mentions anyone but the bot reaches them as a message does,
// and so asks to send; any other does not, which a bot refused messages
// has.
func (b BotComments) Add(
	ctx context.Context, bot string, on document.CommentedPage, d document.CommentDraft,
) (document.Comment, error) {
	self, err := BotCowork(b).Self(ctx, bot)
	if err != nil {
		return document.Comment{}, err
	}
	scope := []string{actionDocumentComment}
	if d.Place != nil {
		scope = append(scope, actionDocumentRead)
	}
	if slices.ContainsFunc(document.Mentions(d.Body), func(who string) bool { return who != self }) {
		scope = append(scope, actionMessageSend)
	}
	api, a, err := b.as(ctx, bot, scope...)
	if err != nil {
		return document.Comment{}, err
	}
	var sent platformsdk.CoworkCommentDraft
	if err := convert(d, &sent); err != nil {
		return document.Comment{}, err
	}
	resp, err := api.CommentCoworkNodeWithResponse(ctx, a.Organization, on.Page, sent)
	if err != nil {
		return document.Comment{}, lost(errorx.Wrap(err, "comment", errorx.KindUnavailable))
	}
	if resp.JSON201 == nil {
		return document.Comment{}, unwritten(resp.HTTPResponse, resp.Body)
	}
	var out document.Comment
	err = convert(*resp.JSON201, &out)
	return out, err
}

// Resolve implements bottool.Comments. It asks to read too: the answer
// is the conversation's first comment.
func (b BotComments) Resolve(
	ctx context.Context, bot string, on document.CommentedPage, id string, resolved bool,
) error {
	api, a, err := b.as(ctx, bot, actionDocumentComment, actionDocumentRead)
	if err != nil {
		return err
	}
	resp, err := api.ChangeCoworkCommentWithResponse(ctx, a.Organization, on.Page, id, platformsdk.CoworkCommentChange{Resolved: &resolved})
	if err != nil {
		return lost(errorx.Wrap(err, "change the conversation", errorx.KindUnavailable))
	}
	if resp.JSON200 == nil {
		return unwritten(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// noticesListed is how many rows the bot's inbox asks for.
const noticesListed = 50

// rowMail is the kind of a mail's row, which list_inbox lists as mail.
const rowMail = "mail"

// Notices implements bottool.Comments. Reading them starts nothing: the
// platform answers them and sends none.
func (b BotComments) Notices(ctx context.Context, bot string, unread bool) ([]bottool.Notice, bool, error) {
	api, a, err := b.as(ctx, bot, actionTaskRead)
	if err != nil {
		return nil, false, err
	}
	size := platformsdk.PageSize(noticesListed)
	params := &platformsdk.ListBotInboxParams{PageSize: &size}
	if unread {
		params.Unread = &unread
	}
	resp, err := api.ListBotInboxWithResponse(ctx, a.Organization, a.Slug, params)
	if err != nil {
		return nil, false, errorx.Wrap(err, "list the bot's inbox", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, false, taskRefusal(resp.HTTPResponse, resp.Body)
	}
	var out []bottool.Notice
	for _, r := range resp.JSON200.Rows {
		if r.Kind != rowMail {
			out = append(out, noticeOfRow(r))
		}
	}
	more := resp.JSON200.NextPageToken != nil || resp.JSON200.More != nil && len(*resp.JSON200.More) > 0
	return out, more, nil
}

// noticeOfRow is a row of garam's Inbox as a bot reads it. Its title
// and line are empty where the bot may not read what it links.
func noticeOfRow(r platformsdk.InboxRow) bottool.Notice {
	out := bottool.Notice{
		ID: r.Id, Kind: string(r.Kind), What: whatOfRow(r.Of), Link: string(r.Link),
		Title: deref(r.Title), Line: deref(r.Line), Turn: r.Turn == "yours", At: r.At, Read: r.Read,
	}
	if r.From != nil {
		out.By = document.CommentPerson{ID: r.From.Id, Name: r.From.Name, Bot: r.From.Bot}
	}
	// grn:<org>/iam/task/<id> and grn:<org>/iam/document/<page>, each
	// perhaps with the place in it.
	at, place, _ := strings.Cut(out.Link, "#")
	parts := strings.Split(at, "/")
	if len(parts) != 4 {
		return out
	}
	switch parts[2] {
	case "task":
		out.Task = parts[3]
	case "document":
		out.Page = parts[3]
		if id, ok := strings.CutPrefix(place, "comment="); ok {
			out.Comment = id
		}
	}
	return out
}

// whatOfRow is the move, comment, question or event a row is of.
func whatOfRow(of platformsdk.InboxSubject) string {
	switch {
	case of.Move != nil:
		return string(*of.Move)
	case of.Event != nil:
		return string(*of.Event)
	case of.Type == "comment" && of.Mentioned != nil && *of.Mentioned:
		return "mentioned"
	}
	return string(of.Type)
}

// ReadNotices implements bottool.Comments.
func (b BotComments) ReadNotices(ctx context.Context, bot string, ids []string) error {
	api, a, err := b.as(ctx, bot, actionTaskRead)
	if err != nil {
		return err
	}
	read := true
	resp, err := api.MarkBotInboxWithResponse(ctx, a.Organization, a.Slug, platformsdk.InboxMarks{Ids: ids, Read: &read})
	if err != nil {
		return errorx.Wrap(err, "mark the bot's inbox read", errorx.KindUnavailable)
	}
	if resp.StatusCode() >= 300 {
		return taskRefusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// deref is what s points at, empty where it points at nothing.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
