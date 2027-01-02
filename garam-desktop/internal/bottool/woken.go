package bottool

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"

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
	MakeWait: nil, ListWaits: nil, CancelWait: nil,
	hubtool.FindSkills: nil, hubtool.ListSkills: nil, hubtool.ReadSkill: nil,

	// mayUse narrows what a woken turn does with workers.
	StartWorker: nil, ListWorkers: nil, ReadWorker: nil, TellWorker: nil, StopWorker: nil, DismissWorker: nil,
	TakeFromWorker: nil,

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
	tasktool.CommentOnTask: {"id"},
}

// optionalTargets name a target only where the call is of one that is
// there: a call without one makes a new one.
var optionalTargets = map[string][]string{tasktool.GiveTask: {"id"}}

var errNotWoken = errorx.New(errorx.KindPermissionDenied,
	"a turn that garam started does not have this tool. Ask your owner about it.")

// wokenMay is why a call of a woken turn is refused before it is made,
// nil for one that is not. A bot with no sandbox has its targets judged
// so in every turn, as the answer to a write carries what they say
// (ADR-0451 decision 12).
func (s *service) wokenMay(ctx context.Context, c Call) error {
	woken, err := s.messages.Woken(ctx, c.Bot, c.Task)
	if err != nil {
		return err
	}
	if _, _, ok := connectorTool(c.Name); ok {
		return nil
	}
	keys, known := wokenTargets[c.Name]
	if woken && !known {
		return errNotWoken
	}
	optional := optionalTargets[c.Name]
	keys = append(slices.Clone(keys), optional...)
	if len(keys) == 0 {
		return nil
	}
	if !woken {
		if open, err := s.open(ctx, c); err != nil || !open {
			return err
		}
	}
	named, err := targetsOf(c.Arguments, keys)
	if err != nil {
		if woken {
			return err
		}
		return errArguments
	}
	var targets []string
	for _, key := range keys {
		id := named[key]
		if id == "" {
			continue
		}
		of, err := s.documentOf(ctx, c.Name, key, id)
		if err != nil {
			return err
		}
		targets = append(append(targets, id), of...)
	}
	// A call that names no target it must is one this could not judge. A
	// turn that no wake started leaves it to the tool to answer.
	if len(targets) == 0 {
		if woken && len(keys) > len(optional) {
			return errNotWoken
		}
		return nil
	}
	if err := s.took(ctx, c, false, targets...); err != nil {
		return err
	}
	for _, id := range targets {
		if err := s.notAnothers(ctx, c, id); err != nil {
			return err
		}
	}
	return nil
}

// targetsOf is what arguments name under keys, read as the tools read
// them: a key in any case is the same key (encoding/json). One given
// twice is refused, as the two may be read apart, and so are arguments
// that are no object.
func targetsOf(arguments []byte, keys []string) (map[string]string, error) {
	d := json.NewDecoder(bytes.NewReader(arguments))
	if open, err := d.Token(); err != nil || open != json.Delim('{') {
		return nil, errNotWoken
	}
	named, seen := map[string]string{}, map[string]bool{}
	for d.More() {
		token, err := d.Token()
		name, isName := token.(string)
		var value any
		if err != nil || !isName || d.Decode(&value) != nil {
			return nil, errNotWoken
		}
		for _, key := range keys {
			if !strings.EqualFold(name, key) {
				continue
			}
			if seen[key] {
				return nil, errNotWoken
			}
			seen[key] = true
			named[key], _ = value.(string)
		}
	}
	return named, nil
}

// documentOf is the document a suggestion or a draft copy is of, which
// the answer to a call of name shows; none for any other target. key is
// the argument that named id.
func (s *service) documentOf(ctx context.Context, name, key, id string) ([]string, error) {
	// A new draft copy names its document itself.
	if key == "document" {
		return nil, nil
	}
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
