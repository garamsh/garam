package bottool

import (
	"context"
	"encoding/json"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// A turn a wake started is not given outside content (ADR-0450 decision
// 14), and the answer to a write may carry what its target says. Every
// tool is named here with the arguments that name such a target, which
// is judged before anything is written. A tool that is not named is
// refused, so that a new one is judged before a woken turn has it.
//
// A tool with no argument here either judges what it reads itself or
// answers no more than the call said. A connector's tools and
// send_with_secret are the bot's own reach to other places, which a
// woken turn keeps and which mark it.
var wokenTargets = map[string][]string{
	ListInbox: nil, ReadMail: nil, SendChat: nil, SendMail: nil,
	ListContacts: nil, hubtool.FindContacts: nil,
	ListConnectors: nil, AskForConnector: nil, AskOwner: nil, hubtool.AskInChat: nil, ApplyForSeat: nil,
	ListSecrets: nil, SendWithSecret: nil,
	hubtool.FindSkills: nil, hubtool.ListSkills: nil, hubtool.ReadSkill: nil,

	ListDocuments: nil, ReadDocument: nil, ListSuggestions: nil, ReadDraft: nil, ListVersions: nil,
	ReadCanvas: nil, ExportCanvasPage: nil, CreateDocument: nil,
	ChangeDocument: {"id"}, SuggestChange: {"id"}, UndoVersion: {"id"},
	DecideSuggestion: {"id"}, DecideDraft: {"id"}, WriteDraft: {"document", "draft"},

	hubtool.FindInCowork: nil, hubtool.ReadNode: nil, hubtool.Recall: nil, hubtool.ReadMemory: nil,
	hubtool.CreatePage: nil, hubtool.ScheduleMeeting: nil, hubtool.Remember: nil,
	hubtool.EditNode: {"id"}, hubtool.WriteMeetingNotes: {"id"}, hubtool.PostInRoom: {"id"},
	hubtool.ReviseMemory: {"id"}, hubtool.Forget: {"id"},
	hubtool.ListComments: nil, hubtool.MarkNoticesRead: nil,
	hubtool.CommentOnPage: {"page"}, hubtool.ResolveConversation: {"page"},

	tasktool.ListTasks: nil, tasktool.ReadTask: nil, tasktool.GiveTask: nil,
	tasktool.TakeTask: {"id"}, tasktool.UpdateTask: {"id"}, tasktool.AskAboutTask: {"id"},
	tasktool.AnswerTask: {"id"}, tasktool.ReturnTask: {"id"}, tasktool.FinishTask: {"id"},
}

var errNotWoken = errorx.New(errorx.KindPermissionDenied,
	"a turn that garam started does not have this tool. Ask your owner about it.")

// wokenMay is why a call of a woken turn is refused before it is made,
// nil for one that is not.
func (s *service) wokenMay(ctx context.Context, c Call) error {
	woken, err := s.messages.Woken(ctx, c.Bot, c.Task)
	if err != nil || !woken {
		return err
	}
	if _, _, ok := connectorTool(c.Name); ok {
		return nil
	}
	keys, known := wokenTargets[c.Name]
	if !known {
		return errNotWoken
	}
	var arguments map[string]any
	// The tool refuses arguments that cannot be read.
	_ = json.Unmarshal(c.Arguments, &arguments)
	var targets []string
	for _, key := range keys {
		if id, _ := arguments[key].(string); id != "" {
			targets = append(targets, id)
		}
	}
	if len(targets) == 0 {
		return nil
	}
	// A new draft copy names its document itself.
	name := c.Name
	if document, _ := arguments["document"].(string); document != "" {
		name = ""
	}
	of, err := s.documentOf(ctx, name, targets[0])
	if err != nil {
		return err
	}
	return s.took(ctx, c, false, append(targets, of...)...)
}

// documentOf is the document a suggestion or a draft copy is of, which
// the answer to a call of name shows; none for any other target.
func (s *service) documentOf(ctx context.Context, name, id string) ([]string, error) {
	var of string
	var err error
	switch name {
	case DecideSuggestion:
		var sg document.Suggestion
		sg, err = s.documents.Suggestion(ctx, id)
		of = sg.Document
	case DecideDraft, WriteDraft:
		var view document.CopyView
		view, err = s.documents.ViewCopy(ctx, id)
		of = view.Copy.Document
	default:
		return nil, nil
	}
	// The tool itself answers that there is no such one.
	if errorx.IsKind(err, errorx.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []string{of}, nil
}
