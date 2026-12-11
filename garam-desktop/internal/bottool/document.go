package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// formatSchema is a document's format as a tool's schema names it.
var formatSchema = `{"type":"string","enum":["md","html","txt"],` +
	`"description":"How the content is written: md (Markdown), html or txt (plain text)"}`

// limits says what the hub refuses, so a model writes within it.
var limits = fmt.Sprintf("A title is required and at most %d characters, a description at most %d, "+
	"and the content at most %d KiB of UTF-8.",
	document.MaxTitleRunes, document.MaxDescribeRunes, document.MaxContentBytes>>10)

var documentTools = [...]Tool{
	{
		Name: ListDocuments,
		Description: "List the hub's documents, which every participant reads and writes, " +
			"the one changed last first, with each one's title, description, format and author but not its content.",
		Schema: json.RawMessage(`{"type":"object","additionalProperties":false}`),
	},
	{
		Name:        ReadDocument,
		Description: "Read one document in full, its content included.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The document's id, from list_documents"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name:        CreateDocument,
		Description: "Create a document, which you are the author of and every participant can read and change. " + limits,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"title":{"type":"string","description":"What the document is called"},` +
			`"description":{"type":"string","description":"What the document is for, in a sentence"},` +
			`"format":` + formatSchema + `,` +
			`"content":{"type":"string","description":"The document itself"}},` +
			`"required":["title","format","content"],"additionalProperties":false}`),
	},
	{
		Name: ChangeDocument,
		Description: "Change a document: what you give replaces what it says, and what you leave out stays. " +
			"Whoever changed it last wins. " + limits,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The document's id, from list_documents"},` +
			`"title":{"type":"string","description":"Its new title"},` +
			`"description":{"type":"string","description":"Its new description"},` +
			`"format":` + formatSchema + `,` +
			`"content":{"type":"string","description":"Its new content, in full"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
}

// listed is one document as a list shows it to a bot.
type listed struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Description string          `json:"description,omitempty"`
	Format      document.Format `json:"format"`
	Author      string          `json:"author"`
	Editor      string          `json:"changedBy"`
	ChangedAt   time.Time       `json:"changedAt"`
}

func listedOf(s document.Summary) listed {
	return listed{
		ID: s.ID, Title: s.Title, Description: s.Description, Format: s.Format,
		Author: s.Author, Editor: s.Editor, ChangedAt: s.ChangedAt,
	}
}

// read is one document as a bot reads it.
type read struct {
	listed
	CreatedAt time.Time `json:"createdAt"`
	Content   string    `json:"content"`
}

func (s *service) listDocuments(ctx context.Context, c Call) (any, error) {
	if err := arguments(c, &struct{}{}); err != nil {
		return nil, err
	}
	all, err := s.documents.List(ctx)
	if err != nil {
		return nil, err
	}
	documents := []listed{}
	for _, d := range all {
		documents = append(documents, listedOf(d))
	}
	return map[string][]listed{"documents": documents}, nil
}

type idArguments struct {
	ID string `json:"id"`
}

func (s *service) readDocument(ctx context.Context, c Call) (any, error) {
	var a idArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	d, err := s.documents.Get(ctx, a.ID)
	if errors.Is(err, document.ErrUnknown) {
		return nil, fmt.Errorf("%w: %q", err, a.ID)
	}
	if err != nil {
		return nil, err
	}
	return read{listed: listedOf(d.Summary), CreatedAt: d.CreatedAt, Content: d.Content}, nil
}

type createArguments struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Format      document.Format `json:"format"`
	Content     string          `json:"content"`
}

// createDocument writes as the bot that called, whatever the arguments
// say of an author.
func (s *service) createDocument(ctx context.Context, c Call) (any, error) {
	var a createArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	d, err := s.documents.Create(ctx, c.Bot, document.Draft{
		Title: a.Title, Description: a.Description, Format: a.Format, Content: a.Content,
	})
	if err != nil {
		return nil, err
	}
	return listedOf(d.Summary), nil
}

// changeArguments is a change, each member absent left as it is.
type changeArguments struct {
	ID          string           `json:"id"`
	Title       *string          `json:"title"`
	Description *string          `json:"description"`
	Format      *document.Format `json:"format"`
	Content     *string          `json:"content"`
}

// errNoChange is a change that names nothing to change.
var errNoChange = errors.New("give at least one of title, description, format and content")

// changeDocument writes as the bot that called, over the document as it
// is read.
func (s *service) changeDocument(ctx context.Context, c Call) (any, error) {
	var a changeArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	if a.Title == nil && a.Description == nil && a.Format == nil && a.Content == nil {
		return nil, errNoChange
	}
	d, err := s.documents.Get(ctx, a.ID)
	if errors.Is(err, document.ErrUnknown) {
		return nil, fmt.Errorf("%w: %q", err, a.ID)
	}
	if err != nil {
		return nil, err
	}
	draft := document.Draft{Title: d.Title, Description: d.Description, Format: d.Format, Content: d.Content}
	if a.Title != nil {
		draft.Title = *a.Title
	}
	if a.Description != nil {
		draft.Description = *a.Description
	}
	if a.Format != nil {
		draft.Format = *a.Format
	}
	if a.Content != nil {
		draft.Content = *a.Content
	}
	changed, err := s.documents.Change(ctx, c.Bot, a.ID, draft)
	if err != nil {
		return nil, err
	}
	return listedOf(changed.Summary), nil
}
