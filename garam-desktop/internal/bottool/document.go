package bottool

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// formatSchema is a document's format as a tool's schema names it.
var formatSchema = `{"type":"string","enum":["md","html","txt"],` +
	`"description":"How the content is written: md (Markdown), html, txt (plain text) or canvas (pages of drawn elements, see read_canvas)"}`

// limits says what the hub refuses, so a model writes within it.
var limits = fmt.Sprintf("A title is required and at most %d characters, a description at most %d, "+
	"and the content at most %d KiB of UTF-8.",
	document.MaxTitleRunes, document.MaxDescribeRunes, document.MaxContentBytes>>10)

// accessNote says what a bot may do in a document, so a model picks the
// tool its access allows.
var accessNote = "Your access to each document is edit, where you change it directly, " +
	"or suggest, where you suggest a change or write a draft copy and someone who edits it decides. " +
	"A folder's rules set it; without one, you edit the documents you created and suggest elsewhere."

// idSchema is a document's id as a tool's schema names it.
var idSchema = `"id":{"type":"string","description":"The document's id, from list_documents"}`

var documentTools = [...]Tool{
	{
		Name: ListDocuments,
		Description: "List the hub's documents, the one changed last first, with each one's title, description, " +
			"format, folder, author, latest version and your access, but not its content; and the folders. " +
			accessNote,
		Schema: json.RawMessage(`{"type":"object","additionalProperties":false}`),
	},
	{
		Name: ReadDocument,
		Description: "Read one document in full, its content included, at its latest version or an earlier one. " +
			"Keep the version you read: a change you write goes over it.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + idSchema + `,` +
			`"version":{"type":"integer","description":"An earlier version to read, from list_versions"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name:        CreateDocument,
		Description: "Create a document, which you are the author of and may edit. " + limits,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"title":{"type":"string","description":"What the document is called"},` +
			`"description":{"type":"string","description":"What the document is for, in a sentence"},` +
			`"format":` + formatSchema + `,` +
			`"content":{"type":"string","description":"The document itself"},` +
			`"folder":{"type":"string","description":"The folder to put it in, from list_documents; the top if none"}},` +
			`"required":["title","format","content"],"additionalProperties":false}`),
	},
	{
		Name: ChangeDocument,
		Description: "Change a document you may edit: what you give replaces what it says, and what you leave out " +
			"stays. New content is written over the version you read and merged into what others wrote since; " +
			"where they changed the same place, it is refused, and you read the latest version and write again. " +
			limits,
		Schema: json.RawMessage(`{"type":"object","properties":{` + idSchema + `,` +
			`"version":{"type":"integer","description":"The version you read, required with content"},` +
			`"title":{"type":"string","description":"Its new title"},` +
			`"description":{"type":"string","description":"Its new description"},` +
			`"format":` + formatSchema + `,` +
			`"content":{"type":"string","description":"Its new content, in full"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name: SuggestChange,
		Description: "Suggest a small change to a document: old, text that stands once in the version you read, " +
			"replaced by new. Someone who edits the document accepts or refuses it; accepted, it is merged into " +
			"what others wrote since.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + idSchema + `,` +
			`"version":{"type":"integer","description":"The version you read; the latest if none"},` +
			`"old":{"type":"string","description":"The text to replace, standing once in that version"},` +
			`"new":{"type":"string","description":"What to put in its place; empty removes it"},` +
			`"note":{"type":"string","description":"Why, in a sentence"}},` +
			`"required":["id","old","new"],"additionalProperties":false}`),
	},
	{
		Name: ListSuggestions,
		Description: "List a document's open suggestions, each with where it now stands in the latest content " +
			"(none where that place changed since and it no longer merges), and its open draft copies.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + idSchema + `},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name:        DecideSuggestion,
		Description: "Accept or refuse a suggestion on a document you may edit, or withdraw one you made.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The suggestion's id, from list_suggestions"},` +
			`"accept":{"type":"boolean","description":"True to accept it, false to refuse or withdraw it"}},` +
			`"required":["id","accept"],"additionalProperties":false}`),
	},
	{
		Name: WriteDraft,
		Description: "Write a draft copy of a document, for a rewrite too big to suggest in pieces: " +
			"a new copy of the version you read, or new content for a copy you wrote. " +
			"Someone who edits the document reads its difference and applies or refuses it whole; " +
			"applied, it is merged into what others wrote since. " + limits,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"document":{"type":"string","description":"The document's id, from list_documents, for a new copy"},` +
			`"draft":{"type":"string","description":"The id of a copy you wrote, to change it"},` +
			`"version":{"type":"integer","description":"The version you read; the latest if none"},` +
			`"content":{"type":"string","description":"The copy's content, in full"},` +
			`"note":{"type":"string","description":"What the rewrite does, in a sentence"}},` +
			`"required":["content"],"additionalProperties":false}`),
	},
	{
		Name: ReadDraft,
		Description: "Read a draft copy in full, with its difference from the document's latest content " +
			"and whether it still merges into it.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The copy's id, from list_suggestions"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name:        DecideDraft,
		Description: "Apply or refuse a draft copy of a document you may edit, or withdraw one you wrote.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The copy's id, from list_suggestions"},` +
			`"apply":{"type":"boolean","description":"True to apply it, false to refuse or withdraw it"}},` +
			`"required":["id","apply"],"additionalProperties":false}`),
	},
	{
		Name: ListVersions,
		Description: "List a document's versions, the first first, with who made each and how: " +
			"an edit, an accepted suggestion, an applied copy or an undo.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + idSchema + `},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name: UndoVersion,
		Description: "Undo what one version of a document you may edit changed, keeping what others wrote since. " +
			"It is refused where they changed the same place.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + idSchema + `,` +
			`"version":{"type":"integer","description":"The version to undo, from list_versions"}},` +
			`"required":["id","version"],"additionalProperties":false}`),
	},
	{
		Name: ReadCanvas,
		Description: "Read a canvas document's pages, or one page's elements: each element's id, type, place, size and " +
			"text. A canvas is written as content in format canvas: the line " + document.CanvasSignature + ", then for each page " +
			"a line `# {\"id\":\"p1\",\"name\":\"Page 1\"}` and its elements under it, one Excalidraw element as JSON a line " +
			"(id, type of rectangle, diamond, ellipse, arrow, line, freedraw, text, frame or image, x, y, width, height, " +
			"strokeColor, backgroundColor, points, text). Add an element by adding its line; change one by changing its line. " +
			fmt.Sprintf("At most %d pages, %d elements a page and %d KiB an element.", document.MaxCanvasPages,
				document.MaxPageElements, document.MaxElementBytes>>10),
		Schema: json.RawMessage(`{"type":"object","properties":{` + idSchema + `,` +
			`"page":{"type":"string","description":"A page's id, from the pages this tool lists without it"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
	{
		Name: ExportCanvasPage,
		Description: "Export one page of a canvas document as an SVG image a person or a bot shares; " +
			"the first page where none is named.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + idSchema + `,` +
			`"page":{"type":"string","description":"A page's id, from read_canvas"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
}

// pageArguments name a canvas and one of its pages.
type pageArguments struct {
	ID   string `json:"id"`
	Page string `json:"page"`
}

// canvasOf answers the pages of the canvas document a.ID.
func (s *service) canvasOf(ctx context.Context, id string) (document.Document, []document.CanvasPage, error) {
	d, err := s.documents.Get(ctx, id)
	if err != nil {
		return d, nil, unknown(err, id)
	}
	if d.Format != document.FormatCanvas {
		return d, nil, fmt.Errorf("document %q is %s, not a canvas", id, d.Format)
	}
	pages, err := document.ParseCanvas(d.Content)
	return d, pages, err
}

type canvasPageSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Elements int    `json:"elements"`
}

type canvasElementSummary struct {
	ID     string  `json:"id"`
	Type   string  `json:"type"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Text   string  `json:"text,omitempty"`
	Name   string  `json:"name,omitempty"`
}

// readCanvas lists a canvas's pages, or one page's elements.
func (s *service) readCanvas(ctx context.Context, c Call) (any, error) {
	var a pageArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	d, pages, err := s.canvasOf(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	if a.Page == "" {
		summary := []canvasPageSummary{}
		for _, p := range pages {
			summary = append(summary, canvasPageSummary{ID: p.ID, Name: p.Name, Elements: len(p.Elements)})
		}
		return map[string]any{"id": d.ID, "title": d.Title, "version": d.Version, "pages": summary}, nil
	}
	for _, p := range pages {
		if p.ID != a.Page {
			continue
		}
		elements := []canvasElementSummary{}
		for _, e := range p.Elements {
			if !e.IsDeleted {
				elements = append(elements, canvasElementSummary{
					ID: e.ID, Type: e.Type, X: e.X, Y: e.Y, Width: e.Width, Height: e.Height, Text: e.Text, Name: e.Name,
				})
			}
		}
		return map[string]any{
			"id": d.ID, "version": d.Version, "page": canvasPageSummary{ID: p.ID, Name: p.Name, Elements: len(p.Elements)},
			"elements": elements,
		}, nil
	}
	return nil, document.ErrUnknownPage
}

// exportCanvasPage answers a page's SVG as the text it is, carried once.
func (s *service) exportCanvasPage(ctx context.Context, c Call) Answer {
	var a pageArguments
	if err := arguments(c, &a); err != nil {
		return failed(err.Error())
	}
	d, _, err := s.canvasOf(ctx, a.ID)
	if err != nil {
		return failed(err.Error())
	}
	images, err := s.documents.Images(ctx, a.ID)
	if err != nil {
		return failed(err.Error())
	}
	svg, err := document.CanvasSVG(d.Content, a.Page, images)
	if err != nil {
		return failed(err.Error())
	}
	return Answer{Text: svg}
}

// listed is one document as a list shows it to a bot.
type listed struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Description string          `json:"description,omitempty"`
	Format      document.Format `json:"format"`
	Folder      string          `json:"folder,omitempty"`
	Author      string          `json:"author"`
	Editor      string          `json:"changedBy"`
	Version     int             `json:"version"`
	ChangedAt   time.Time       `json:"changedAt"`
	Access      document.Level  `json:"access"`
}

func listedOf(s document.Summary, access document.Level) listed {
	return listed{
		ID: s.ID, Title: s.Title, Description: s.Description, Format: s.Format, Folder: s.Folder,
		Author: s.Author, Editor: s.Editor, Version: s.Version, ChangedAt: s.ChangedAt, Access: access,
	}
}

// folder is one folder as a list shows it to a bot.
type folder struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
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
		access, err := s.documents.Access(ctx, c.Bot, d.ID)
		if err != nil {
			return nil, err
		}
		one := listedOf(d, access)
		instead, err := s.withheld(ctx, c, d.ID)
		if err != nil {
			return nil, err
		}
		if instead != "" {
			one.Title, one.Description = instead, ""
		}
		documents = append(documents, one)
	}
	made, _, err := s.documents.Folders(ctx)
	if err != nil {
		return nil, err
	}
	folders := []folder{}
	for _, f := range made {
		folders = append(folders, folder{ID: f.ID, Name: f.Name, Parent: f.Parent})
	}
	return map[string]any{"documents": documents, "folders": folders}, nil
}

type idArguments struct {
	ID string `json:"id"`
}

type versionArguments struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

// unknown names the document a bot asked for that the hub does not
// know.
func unknown(err error, id string) error {
	if errors.Is(err, document.ErrUnknown) {
		return fmt.Errorf("%w: %q", err, id)
	}
	return err
}

// readDocument answers the latest version, or the one asked for, with
// the access the bot has to the document now.
func (s *service) readDocument(ctx context.Context, c Call) (any, error) {
	var a versionArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	d, err := s.documents.Get(ctx, a.ID)
	if err != nil {
		return nil, unknown(err, a.ID)
	}
	access, err := s.documents.Access(ctx, c.Bot, a.ID)
	if err != nil {
		return nil, err
	}
	shown := read{listed: listedOf(d.Summary, access), CreatedAt: d.CreatedAt, Content: d.Content}
	if a.Version != 0 && a.Version != d.Version {
		v, err := s.documents.Version(ctx, a.ID, a.Version)
		if err != nil {
			return nil, err
		}
		shown.Title, shown.Description, shown.Format, shown.Content = v.Title, v.Description, v.Format, v.Content
		shown.Version, shown.Editor, shown.ChangedAt = v.Number, v.Author, v.At
	}
	return shown, nil
}

type createArguments struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Format      document.Format `json:"format"`
	Content     string          `json:"content"`
	Folder      string          `json:"folder"`
}

// createDocument writes as the bot that called, whatever the arguments
// say of an author.
func (s *service) createDocument(ctx context.Context, c Call) (any, error) {
	var a createArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	key, err := s.keyed(ctx, c, rand.Text)
	if err != nil {
		return nil, err
	}
	d, err := s.documents.Create(ctx, c.Bot, document.Draft{
		Key: key, Title: a.Title, Description: a.Description, Format: a.Format, Content: a.Content, Folder: a.Folder,
	})
	if err != nil {
		return nil, err
	}
	return listedOf(d.Summary, document.LevelEdit), nil
}

// changeArguments is a change, each member absent left as it is.
type changeArguments struct {
	ID          string           `json:"id"`
	Version     int              `json:"version"`
	Title       *string          `json:"title"`
	Description *string          `json:"description"`
	Format      *document.Format `json:"format"`
	Content     *string          `json:"content"`
}

var (
	// errNoChange is a change that names nothing to change.
	errNoChange = errors.New("give at least one of title, description, format and content")
	// errNoVersion is new content with no version it was written over,
	// which would write over what others wrote since unseen.
	errNoVersion = errors.New("give version, the version you read, with content")
)

// changeDocument writes as the bot that called: new content over the
// version it read, the rest over the document as it is now.
func (s *service) changeDocument(ctx context.Context, c Call) (any, error) {
	var a changeArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	if a.Title == nil && a.Description == nil && a.Format == nil && a.Content == nil {
		return nil, errNoChange
	}
	if a.Content != nil && a.Version == 0 {
		return nil, errNoVersion
	}
	d, err := s.documents.Get(ctx, a.ID)
	if err != nil {
		return nil, unknown(err, a.ID)
	}
	draft := document.Draft{
		Title: d.Title, Description: d.Description, Format: d.Format, Folder: d.Folder, Content: d.Content,
	}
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
		draft.Content, draft.Version = *a.Content, a.Version
	}
	changed, err := s.documents.Change(ctx, c.Bot, a.ID, draft)
	if err != nil {
		return nil, err
	}
	return listedOf(changed.Summary, document.LevelEdit), nil
}

type suggestArguments struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Old     string `json:"old"`
	New     string `json:"new"`
	Note    string `json:"note"`
}

func (s *service) suggestChange(ctx context.Context, c Call) (any, error) {
	var a suggestArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	made, err := s.documents.Suggest(ctx, c.Bot, document.NewSuggestion{
		Document: a.ID, Version: a.Version, Old: a.Old, New: a.New, Note: a.Note,
	})
	if err != nil {
		return nil, unknown(err, a.ID)
	}
	return made, nil
}

func (s *service) listSuggestions(ctx context.Context, c Call) (any, error) {
	var a idArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	suggestions, err := s.documents.Suggestions(ctx, a.ID)
	if err != nil {
		return nil, unknown(err, a.ID)
	}
	copies, err := s.documents.Copies(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"suggestions": suggestions, "drafts": copies}, nil
}

type decideArguments struct {
	ID     string `json:"id"`
	Accept bool   `json:"accept"`
}

func (s *service) decideSuggestion(ctx context.Context, c Call) (any, error) {
	var a decideArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	return s.documents.DecideSuggestion(ctx, c.Bot, a.ID, a.Accept)
}

type draftArguments struct {
	Document string `json:"document"`
	Draft    string `json:"draft"`
	Version  int    `json:"version"`
	Content  string `json:"content"`
	Note     string `json:"note"`
}

// errDraftOf is a draft copy named neither by its document nor by
// itself.
var errDraftOf = errors.New("give document for a new copy, or draft for one you wrote")

// writeDraft writes a copy as the bot that called, and answers it
// without its content, which the bot holds.
func (s *service) writeDraft(ctx context.Context, c Call) (any, error) {
	var a draftArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	if (a.Document == "") == (a.Draft == "") {
		return nil, errDraftOf
	}
	written, err := s.documents.WriteCopy(ctx, c.Bot, document.NewCopy{
		ID: a.Draft, Document: a.Document, Version: a.Version, Content: a.Content, Note: a.Note,
	})
	if err != nil {
		return nil, unknown(err, a.Document)
	}
	written.Content = ""
	return written, nil
}

func (s *service) readDraft(ctx context.Context, c Call) (any, error) {
	var a idArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	return s.documents.ViewCopy(ctx, a.ID)
}

type applyArguments struct {
	ID    string `json:"id"`
	Apply bool   `json:"apply"`
}

func (s *service) decideDraft(ctx context.Context, c Call) (any, error) {
	var a applyArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	decided, err := s.documents.DecideCopy(ctx, c.Bot, a.ID, a.Apply)
	if err != nil {
		return nil, err
	}
	decided.Content = ""
	return decided, nil
}

func (s *service) listVersions(ctx context.Context, c Call) (any, error) {
	var a idArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	versions, err := s.documents.History(ctx, a.ID)
	if err != nil {
		return nil, unknown(err, a.ID)
	}
	return map[string][]document.Version{"versions": versions}, nil
}

func (s *service) undoVersion(ctx context.Context, c Call) (any, error) {
	var a versionArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	d, err := s.documents.Undo(ctx, c.Bot, a.ID, a.Version)
	if err != nil {
		return nil, unknown(err, a.ID)
	}
	return listedOf(d.Summary, document.LevelEdit), nil
}
