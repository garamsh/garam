package bottasks

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
)

// inboxRows is the rows of one bot's Inbox in its organization
// (hubtool.Notices). garam starts nothing by their being read.
type inboxRows struct{ as tasks }

var _ hubtool.Notices = inboxRows{}

// inboxRow is a row as garam's Inbox route answers it. Title and Line are
// empty where the bot may not read what the row links.
type inboxRow struct {
	ID   string    `json:"id"`
	At   time.Time `json:"at"`
	Kind string    `json:"kind"`
	Link string    `json:"link"`
	Of   struct {
		Move      string `json:"move"`
		Event     string `json:"event"`
		Mentioned bool   `json:"mentioned"`
		Type      string `json:"type"`
	} `json:"of"`
	From  person `json:"from"`
	Title string `json:"title"`
	Line  string `json:"line"`
	Turn  string `json:"turn"`
	Read  bool   `json:"read"`
}

// rowMail is the kind of a mail's row, which list_inbox lists as mail.
const rowMail = "mail"

// what is the move, question, comment or event the row is of.
func (r inboxRow) what() string {
	switch {
	case r.Of.Move != "":
		return r.Of.Move
	case r.Of.Event != "":
		return r.Of.Event
	case r.Of.Type == "comment" && r.Of.Mentioned:
		return "mentioned"
	}
	return r.Of.Type
}

func (r inboxRow) notice() hubtool.Notice {
	out := hubtool.Notice{
		ID: r.ID, Kind: r.Kind, What: r.what(), Link: r.Link, Title: r.Title, Line: r.Line,
		Turn: r.Turn == "yours", By: orgPerson(r.From), At: r.At, Read: r.Read,
	}
	// grn:<org>/iam/task/<id> and grn:<org>/iam/document/<page>, each
	// perhaps with the place in it.
	at, place, _ := strings.Cut(r.Link, "#")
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

func (i inboxRows) path() string {
	return "/v1/orgs/" + i.as.org + "/bots/" + i.as.slug + "/inbox"
}

// Personal implements hubtool.Notices.
func (inboxRows) Personal() bool { return false }

// Notices implements hubtool.Notices.
func (i inboxRows) Notices(ctx context.Context, unread bool) ([]hubtool.Notice, bool, error) {
	query := url.Values{pageSize: {strconv.Itoa(noticesListed)}}
	if unread {
		query.Set("unread", "true")
	}
	var listed struct {
		Rows          []inboxRow `json:"rows"`
		More          []string   `json:"more"`
		NextPageToken string     `json:"nextPageToken"`
	}
	err := i.as.send(ctx, call{
		method: http.MethodGet, path: i.path(), query: query, scope: []string{scopeTaskRead}, by: garamItself,
	}, &listed)
	if err != nil {
		return nil, false, err
	}
	out := make([]hubtool.Notice, 0, len(listed.Rows))
	for _, r := range listed.Rows {
		if r.Kind != rowMail {
			out = append(out, r.notice())
		}
	}
	return out, listed.NextPageToken != "" || len(listed.More) > 0, nil
}

// ReadNotices implements hubtool.Notices.
func (i inboxRows) ReadNotices(ctx context.Context, ids []string) error {
	return i.as.send(ctx, call{
		method: http.MethodPost, path: i.path(), scope: []string{scopeTaskRead}, by: garamItself,
		body: map[string]any{"ids": ids, "read": true},
	}, nil)
}
