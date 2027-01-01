package bottasks

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
)

// noticesListed is how many notices the bot's inbox asks for, as the desktop's.
const noticesListed = 50

// comments is what is said about the organization's pages as one bot (hubtool.Comments).
type comments struct{ as tasks }

var _ hubtool.Comments = comments{}

type comment struct {
	ID       string     `json:"id"`
	Thread   string     `json:"thread"`
	Author   string     `json:"author"`
	Name     string     `json:"name"`
	Bot      bool       `json:"bot"`
	Body     string     `json:"body"`
	At       time.Time  `json:"at"`
	EditedAt *time.Time `json:"editedAt"`
	Deleted  bool       `json:"deleted"`
	Resolved *struct {
		By person `json:"by"`
	} `json:"resolved"`
	Unreached []string `json:"unreached"`
}

type thread struct {
	ID     string    `json:"id"`
	First  comment   `json:"first"`
	Count  int       `json:"count"`
	LastAt time.Time `json:"lastAt"`
	Place  *struct {
		Quote string `json:"quote"`
		Start *int   `json:"start"`
	} `json:"place"`
}

func orgComment(c comment) hubtool.Comment {
	out := hubtool.Comment{
		ID: c.ID, Thread: c.Thread, By: orgPerson(person{ID: c.Author, Name: c.Name, Bot: c.Bot}), Body: c.Body, At: c.At,
		Edited: c.EditedAt != nil, Deleted: c.Deleted, Unreached: c.Unreached,
	}
	if c.Resolved != nil {
		out.ResolvedBy = orgOptional(&c.Resolved.By)
	}
	return out
}

// Personal implements hubtool.Comments.
func (comments) Personal() bool { return false }

// Self implements hubtool.Comments.
func (c comments) Self(context.Context) (string, error) { return c.as.grn, nil }

// Title implements hubtool.Comments.
func (c comments) Title(ctx context.Context, page string) (string, error) {
	n, err := cowork{as: c.as}.Node(ctx, page)
	return n.Name, err
}

// List implements hubtool.Comments.
func (c comments) List(ctx context.Context, on hubtool.CommentedPage, q hubtool.CommentQuery) (hubtool.CommentList, error) {
	query := url.Values{}
	for name, value := range map[string]string{"thread": q.Thread, "pageToken": q.After} {
		if value != "" {
			query.Set(name, value)
		}
	}
	if q.Resolved {
		query.Set("resolved", "true")
	}
	var listed struct {
		Threads       []thread  `json:"threads"`
		Comments      []comment `json:"comments"`
		NextPageToken string    `json:"nextPageToken"`
	}
	if err := c.as.readAt(ctx, "/cowork/nodes/{}/comments", query, &listed, on.Page); err != nil {
		return hubtool.CommentList{}, err
	}
	out := hubtool.CommentList{Next: listed.NextPageToken}
	for _, t := range listed.Threads {
		one := hubtool.Thread{ID: t.ID, First: orgComment(t.First), Count: t.Count, LastAt: t.LastAt}
		if t.Place != nil {
			one.Place = &hubtool.Words{Quote: t.Place.Quote, Lost: t.Place.Start == nil}
		}
		out.Threads = append(out.Threads, one)
	}
	for _, one := range listed.Comments {
		out.Comments = append(out.Comments, orgComment(one))
	}
	return out, nil
}

// Blocks implements hubtool.Comments.
func (c comments) Blocks(ctx context.Context, page string) ([]hubtool.Block, error) {
	var listed struct {
		Blocks []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"blocks"`
	}
	if err := c.as.get(ctx, page, "/blocks", nil, &listed); err != nil {
		return nil, err
	}
	out := make([]hubtool.Block, 0, len(listed.Blocks))
	for _, b := range listed.Blocks {
		out = append(out, hubtool.Block{ID: b.ID, Text: b.Text})
	}
	return out, nil
}

// Add implements hubtool.Comments. A comment on words of the page asks to read it too, since the answer
// tells whether the page holds them. One that mentions anyone else reaches them as a message does, and
// so asks to send, and one that brings someone into its conversation counts to the hour's limit.
func (c comments) Add(ctx context.Context, on hubtool.CommentedPage, d hubtool.CommentDraft) (hubtool.Comment, error) {
	scope := []string{scopeComment}
	if d.Place != nil {
		scope = append(scope, scopeRead)
	}
	if len(d.Mentions) > 0 {
		scope = append(scope, scopeSend)
	}
	if len(d.Brings) > 0 {
		if err := c.as.service.reach(c.as.grn); err != nil {
			return hubtool.Comment{}, err
		}
	}
	var made comment
	err := c.as.writeAt(ctx, http.MethodPost, "/cowork/nodes/{}/comments", scope, d, &made, on.Page)
	return orgComment(made), err
}

// Resolve implements hubtool.Comments. It asks to read too: the answer is the conversation's first comment.
func (c comments) Resolve(ctx context.Context, on hubtool.CommentedPage, id string, resolved bool) error {
	return c.as.writeAt(ctx, http.MethodPatch, "/cowork/nodes/{}/comments/{}", []string{scopeComment, scopeRead},
		map[string]bool{"resolved": resolved}, nil, on.Page, id)
}
