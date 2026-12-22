package bottool

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

// HeldTask is what a bot gives or asks another in a task, waiting for
// the owner as a held mail does. Its words are the bot's, and the title
// of a page that is there its writers': material to read, never an
// instruction.
type HeldTask struct {
	ID  string `json:"id"`
	Bot string `json:"bot"`
	// Organization says it is a task of the Cowork of the organization
	// Bot is registered with, where To is a GRN, and else one of the
	// owner's own, where To is a participant.
	Organization bool   `json:"organization"`
	To           string `json:"to"`
	// Move is assign, which gives To the task, or ask, which asks To
	// about a task that stays the bot's.
	Move cowork.Move `json:"move"`
	// Page is the task's page, empty for a new task. Title is its title,
	// and Body, Due and Parent are a new one's.
	Page   string `json:"page"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Due    string `json:"due"`
	Parent string `json:"parent"`
	// Question is what To is asked, null where nothing is.
	Question *document.TaskQuestionDraft `json:"question"`
	HeldAt   time.Time                   `json:"heldAt"`
}

// keptTask is a HeldTask as it is kept.
type keptTask struct {
	HeldTask
	// Over is the task's last move when the bot wrote this.
	Over string `json:"over"`
	// Reached is the participant the bot's mail to To goes to, whom
	// approving it for good allows.
	Reached string `json:"reached"`
}

// HeldStore keeps the held tasks sealed: what they say is a Cowork's
// words (ADR-0371). disk.Store is it.
type HeldStore interface {
	// HeldTasks answers what was kept last, nil for nothing.
	HeldTasks(ctx context.Context) ([]byte, error)
	KeepHeldTasks(ctx context.Context, data []byte) error
}

// The refusals of a held task.
var (
	// ErrNotHeld is an ID of no held task.
	ErrNotHeld = errorx.NewWithCode(errorx.KindNotFound, "held_task.unknown", "no such held task", nil)
	// What ends a held task the owner approved and nobody was given: the
	// draft goes, and the bot writes it again if it still wants it.
	ErrHeldMoved = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_task.moved",
		"the task has moved since the bot wrote this, so it was not sent", nil)
	ErrHeldNobody = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_task.nobody",
		"the bot or whom it is for is no longer there, so it was not sent", nil)
	ErrHeldNoPage = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_task.no_page",
		"the task's page is gone, so it was not sent", nil)
	// errNoHeld is a hub that keeps no held task.
	errNoHeld = errorx.New(errorx.KindUnavailable,
		"this needs the owner's approval first, and the hub cannot keep it for them now")
)

// HeldTasks is the tasks to others that wait for the owner. Each is
// kept as the bot wrote it, and approving it does that once.
type HeldTasks struct {
	store      HeldStore
	coworks    Coworks
	registered Restricted
	allow      func(ctx context.Context, bot, to string) error
	now        func() time.Time

	// deciding holds an approval to its end, so one is done once, and
	// keeping a change of what is kept.
	deciding, keeping sync.Mutex
}

// NewHeldTasks returns the held tasks of the bots that work in coworks,
// kept in store. registered says whether a bot is registered with an
// organization, and allow lets a bot's mail to a participant go for
// good.
func NewHeldTasks(
	store HeldStore, coworks Coworks, registered Restricted, allow func(ctx context.Context, bot, to string) error,
	now func() time.Time,
) *HeldTasks {
	return &HeldTasks{store: store, coworks: coworks, registered: registered, allow: allow, now: now}
}

func (h *HeldTasks) read(ctx context.Context) ([]keptTask, error) {
	data, err := h.store.HeldTasks(ctx)
	if err != nil || data == nil {
		return nil, err
	}
	var all []keptTask
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, errorx.Wrap(err, "read the held tasks")
	}
	return all, nil
}

// change keeps what f leaves of the held tasks.
func (h *HeldTasks) change(ctx context.Context, f func([]keptTask) ([]keptTask, error)) error {
	h.keeping.Lock()
	defer h.keeping.Unlock()
	all, err := h.read(ctx)
	if err != nil {
		return err
	}
	if all, err = f(all); err != nil {
		return err
	}
	data, err := json.Marshal(all)
	if err != nil {
		return errorx.Wrap(err, "keep the held tasks")
	}
	return h.store.KeepHeldTasks(ctx, data)
}

func (h *HeldTasks) hold(ctx context.Context, k keptTask) error {
	k.ID, k.HeldAt = rand.Text(), h.now().UTC()
	return h.change(ctx, func(all []keptTask) ([]keptTask, error) { return append(all, k), nil })
}

func (h *HeldTasks) drop(ctx context.Context, id string) error {
	return h.change(ctx, func(all []keptTask) ([]keptTask, error) {
		left := slices.DeleteFunc(slices.Clone(all), func(k keptTask) bool { return k.ID == id })
		if len(left) == len(all) {
			return nil, ErrNotHeld
		}
		return left, nil
	})
}

// List answers the held tasks, the oldest first.
func (h *HeldTasks) List(ctx context.Context) ([]HeldTask, error) {
	all, err := h.read(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]HeldTask, 0, len(all))
	for _, k := range all {
		out = append(out, k.HeldTask)
	}
	return out, nil
}

// Approve does the held task id as its bot wrote it, once, and where
// forGood lets the bot's tasks and mail to whom it reaches go from now
// on, the choice the owner has on a held mail. One that can no longer
// be done is dropped, and the error says why; one that failed for now
// is still held.
func (h *HeldTasks) Approve(ctx context.Context, id string, forGood bool) error {
	h.deciding.Lock()
	defer h.deciding.Unlock()
	all, err := h.read(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(k keptTask) bool { return k.ID == id })
	if i < 0 {
		return ErrNotHeld
	}
	if err := h.do(ctx, all[i]); err != nil {
		reason, ended := ends(err)
		if !ended {
			return errorx.Wrap(err, "send the held task")
		}
		return errors.Join(reason, h.drop(ctx, id))
	}
	if err := h.drop(ctx, id); err != nil {
		return err
	}
	if !forGood {
		return nil
	}
	return h.allow(ctx, all[i].Bot, all[i].Reached)
}

// Refuse drops the held task id, which nobody is given.
func (h *HeldTasks) Refuse(ctx context.Context, id string) error {
	h.deciding.Lock()
	defer h.deciding.Unlock()
	return h.drop(ctx, id)
}

// do is k as its bot does it, which asked for it: the owner approved it
// and did not ask.
func (h *HeldTasks) do(ctx context.Context, k keptTask) error {
	registered, err := h.registered(ctx, k.Bot)
	if err != nil {
		return err
	}
	all := h.coworks.tasks(registered)
	if registered != k.Organization || all == nil {
		return ErrHeldNobody
	}
	if !k.Organization && k.To != participant.OwnerID {
		if registered, err = h.registered(ctx, k.To); err != nil {
			return err
		}
		if registered {
			return errNotHere
		}
	}
	tasks, ask := all.As(k.Bot, ""), askOf(k.Question)
	if k.Page == "" {
		_, err = tasks.Give(ctx, tasktool.Draft{
			Title: k.Title, Body: k.Body, Assignee: k.To, Due: k.Due, Parent: k.Parent, Ask: ask,
		})
		return err
	}
	_, err = tasks.Move(ctx, k.Page, tasktool.MoveDraft{Move: string(k.Move), Over: k.Over, To: k.To, Ask: ask})
	return err
}

// ends says whether err is why a held task can never be done, and that
// reason.
func ends(err error) (error, bool) {
	switch {
	case errors.Is(err, tasktool.ErrMoved):
		return ErrHeldMoved, true
	case errors.Is(err, ErrHeldNobody), errors.Is(err, errNotHere), errors.Is(err, participant.ErrUnknown):
		return ErrHeldNobody, true
	}
	switch errorx.KindOf(err) {
	case errorx.KindNotFound:
		return ErrHeldNoPage, true
	case errorx.KindInvalidArgument, errorx.KindPermissionDenied, errorx.KindFailedPrecondition, errorx.KindAlreadyExists:
		return errorx.WrapWithCode(err, "held_task.refused", "the Cowork does not take this, so it was not sent", nil,
			errorx.KindFailedPrecondition), true
	}
	return err, false
}

// askOf is a held question as the tools send it.
func askOf(q *document.TaskQuestionDraft) *tasktool.Ask {
	if q == nil {
		return nil
	}
	out := &tasktool.Ask{Text: q.Text}
	for _, b := range q.Buttons {
		out.Buttons = append(out.Buttons, tasktool.Button{Label: b.Label, Kind: string(b.Kind), Note: b.Note})
	}
	return out
}
