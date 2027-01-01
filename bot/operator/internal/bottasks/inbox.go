package bottasks

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
)

// inboxRows is the rows of one bot's Inbox in its organization
// (hubtool.Notices). garam starts nothing by their being read.
type inboxRows struct{ as tasks }

var _ hubtool.Notices = inboxRows{}

// sender is who a row is of, and where they stand to the organization.
type sender struct {
	person
	Standing tasktool.Standing `json:"standing"`
}

// as is s as a bot reads them. A row that names no writer says nothing
// of one.
func (s sender) as() tasktool.Person {
	out := tasktool.Person{ID: s.ID, Name: s.Name, Bot: s.Bot, Standing: s.Standing}
	if out.Standing == "" {
		out.Standing = tasktool.StandingUnknown
	}
	return out
}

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
	From  sender `json:"from"`
	Title string `json:"title"`
	Line  string `json:"line"`
	Turn  string `json:"turn"`
	Read  bool   `json:"read"`
}

// rowMail is the kind of a mail's row. list_inbox lists as mail those of
// it that are no email, which no list of mail holds.
const rowMail = "mail"

// noticesPages is how many pages of rows are read for one answer.
const noticesPages = 3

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
		Turn: r.Turn == "yours", By: r.From.as(), At: r.At, Read: r.Read,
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
	// A page's words are answered to a token that may read pages too. A
	// bot that may not still has the rows of its tasks.
	scopes := []string{scopeTaskRead, scopeRead}
	var out []hubtool.Notice
	more := false
	for range noticesPages {
		var listed struct {
			Rows          []inboxRow `json:"rows"`
			More          []string   `json:"more"`
			NextPageToken string     `json:"nextPageToken"`
		}
		read := func() error {
			return i.as.send(ctx, call{
				method: http.MethodGet, path: i.path(), query: query, scope: scopes, by: garamItself,
			}, &listed)
		}
		err := read()
		if err != nil && len(scopes) > 1 {
			scopes = []string{scopeTaskRead}
			err = read()
		}
		if err != nil {
			return nil, false, err
		}
		for _, r := range listed.Rows {
			if r.Kind != rowMail || r.Of.Type == "email" {
				out = append(out, r.notice())
			}
		}
		more = more || len(listed.More) > 0
		query.Del("pageToken")
		if listed.NextPageToken != "" {
			query.Set("pageToken", listed.NextPageToken)
		}
		if listed.NextPageToken == "" || len(out) >= noticesListed {
			break
		}
	}
	more = more || query.Has("pageToken")
	if len(out) > noticesListed {
		return turnsFirst(out, noticesListed), true, nil
	}
	return out, more, nil
}

// turnsFirst is at most n of all in their order, those that wait for the
// bot kept before the others.
func turnsFirst(all []hubtool.Notice, n int) []hubtool.Notice {
	turns := 0
	for _, one := range all {
		if one.Turn {
			turns++
		}
	}
	others := max(n-turns, 0)
	out := make([]hubtool.Notice, 0, n)
	for _, one := range all {
		switch {
		case len(out) == n:
		case one.Turn:
			out = append(out, one)
		case others > 0:
			out, others = append(out, one), others-1
		}
	}
	return out
}

// ReadNotices implements hubtool.Notices.
func (i inboxRows) ReadNotices(ctx context.Context, ids []string) error {
	return i.as.send(ctx, call{
		method: http.MethodPost, path: i.path(), scope: []string{scopeTaskRead}, by: garamItself,
		body: map[string]any{"ids": ids, "read": true},
	}, nil)
}
