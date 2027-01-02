package bottool

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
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
	// and Due is a new one's alone. Parent is the page a new one that an
	// earlier version kept was to go under; it is linked in its place.
	Page  string `json:"page"`
	Title string `json:"title"`
	// Body is the page's as the bot wrote this, a new one's or one that
	// is there, and what To reads: a page that says something else when
	// the owner approves it is ErrHeldMoved.
	Body   string `json:"body"`
	Due    string `json:"due"`
	Parent string `json:"parent"`
	// Links are what a new task links, by their pages' IDs, and
	// LinkTitles what the owner is shown of each, which is never kept.
	Links      []string `json:"links,omitempty"`
	LinkTitles []string `json:"linkTitles,omitempty"`
	// Question is what To is asked, null where nothing is.
	Question *document.TaskQuestionDraft `json:"question"`
	// Scope is whom approving it for good covers.
	Scope  TaskScope `json:"scope"`
	State  TaskState `json:"state"`
	HeldAt time.Time `json:"heldAt"`
}

// TaskScope is whom approving a held task for good lets the bot's tasks
// and mail go to from then on.
type TaskScope string

const (
	// ScopeRecipient is To alone.
	ScopeRecipient TaskScope = "recipient"
	// ScopeOrganization is anyone in the bot's organization, whose mail
	// to it one grant covers.
	ScopeOrganization TaskScope = "organization"
)

// TaskState is where a held task stands.
type TaskState string

const (
	// TaskHeld waits for the owner, and nobody was given it.
	TaskHeld TaskState = "held"
	// TaskRunning was approved and is being done now.
	TaskRunning TaskState = "running"
	// TaskUnknown was approved and may have been done or not. It is never
	// done again: the owner looks in the Cowork, drops it, and has the bot
	// write it again if nobody was given it.
	TaskUnknown TaskState = "unknown"
)

// keptTask is a HeldTask as it is kept.
type keptTask struct {
	HeldTask
	// Over is the task's last move when the bot wrote this, and Version
	// its page's.
	Over    string `json:"over"`
	Version int    `json:"version"`
	// Reached is the participant the bot's mail to To goes to, whom
	// approving it for good allows.
	Reached string `json:"reached"`
	// Comment is set where a comment waits and no task, with the page's
	// or the task's ID and title as the task's.
	Comment *keptComment `json:"comment,omitempty"`
	// Origin is where the turn that wrote this stood.
	Origin message.Origin `json:"origin"`
}

// HeldStore keeps the held tasks sealed: what they say is a Cowork's
// words (ADR-0371). disk.Store is it.
type HeldStore interface {
	// HeldTasks answers what was kept last, nil for nothing.
	HeldTasks(ctx context.Context) ([]byte, error)
	KeepHeldTasks(ctx context.Context, data []byte) error
	// OnPurge has f told of the personal Cowork's pages that are about to
	// be deleted for good.
	OnPurge(f func(ctx context.Context, ids []string) error)
}

// The refusals of a held task.
var (
	// ErrNotHeld is an ID of no held task.
	ErrNotHeld = errorx.NewWithCode(errorx.KindNotFound, "held_task.unknown", "no such held task", nil)
	// What ends a held task the owner approved and nobody was given: the
	// draft goes, and the bot writes it again if it still wants it.
	ErrHeldMoved = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_task.moved",
		"the task or its page has changed since the bot wrote this, so it was not sent", nil)
	ErrHeldNobody = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_task.nobody",
		"the bot or whom it is for is no longer there, so it was not sent", nil)
	// ErrHeldOverLimit is a task an earlier version held that is past what
	// a task takes now. It stays held, so its words are not lost.
	ErrHeldOverLimit = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_task.over_limit",
		"the text or the links are more than a task takes now, so it was not sent", nil)
	ErrHeldNoPage = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_task.no_page",
		"the task's page is gone or in the trash, so it was not sent", nil)
	// ErrHeldUnsure is a held task whose sending ended without an answer.
	// It stays as TaskUnknown until the owner drops it.
	ErrHeldUnsure = errorx.NewWithCode(errorx.KindFailedPrecondition, "held_task.unsure",
		"it is not known whether this was sent, so it is not sent again", nil)
	// ErrHeldNotAllowed is a task that was sent and whose approval for
	// good could not be kept.
	ErrHeldNotAllowed = errorx.NewWithCode(errorx.KindUnavailable, "held_task.not_allowed",
		"the task was sent, but it could not be kept that it is always allowed", nil)
	// What a bot is told that calls again for what the owner approved.
	errRunning = errorx.New(errorx.KindFailedPrecondition,
		"your owner approved this same one and it is being sent now, so do not send it again")
	errUnknown = errorx.New(errorx.KindFailedPrecondition,
		"your owner approved this same one and it is not known whether it was sent, so it was not sent again: "+
			"it waits for your owner to look into it")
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
	// over are the approved ones that ended and could not be dropped,
	// which deciding holds.
	over map[string]bool
	// happened is OnDone's.
	happened func(ctx context.Context, from, to, page string, o message.Origin) error
	// apart is WithApart's, nil for none.
	apart Apart
	// notice is told of each new one kept, nil for none.
	notice func(ctx context.Context, bot, task, id string, comment bool)
}

// OnHeld has f told of each task and comment as it is kept to wait, with
// the turn that wrote it.
func (h *HeldTasks) OnHeld(f func(ctx context.Context, bot, task, id string, comment bool)) {
	h.notice = f
}

// NewHeldTasks returns the held tasks of the bots that work in coworks,
// kept in store. registered says whether a bot is registered with an
// organization, and allow lets a bot's mail to a participant go for
// good.
func NewHeldTasks(
	store HeldStore, coworks Coworks, registered Restricted, allow func(ctx context.Context, bot, to string) error,
	now func() time.Time,
) *HeldTasks {
	h := &HeldTasks{
		store: store, coworks: coworks, registered: registered, allow: allow, now: now, over: map[string]bool{},
	}
	store.OnPurge(h.purged)
	return h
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

// repeats says whether k is the task or the comment was, called for
// again: the same words to the same ones, in the same place.
func (k keptTask) repeats(was keptTask) bool {
	if k.Bot != was.Bot || k.Organization != was.Organization || k.Page != was.Page {
		return false
	}
	if k.Comment != nil || was.Comment != nil {
		return k.Comment != nil && was.Comment != nil && k.Comment.Thread == was.Comment.Thread &&
			k.Comment.Body == was.Comment.Body && k.Comment.OnTask == was.Comment.OnTask && reflect.DeepEqual(k.Comment.Place, was.Comment.Place)
	}
	return k.To == was.To && k.Move == was.Move && k.Version == was.Version && k.Over == was.Over &&
		k.Parent == was.Parent && k.Title == was.Title && k.Body == was.Body && k.Due == was.Due && slices.Equal(k.Links, was.Links) &&
		reflect.DeepEqual(k.Question, was.Question)
}

// again says whether k waits among all already. One that was approved
// and is not known to be done is refused to its bot, which would else
// send it twice.
func (k keptTask) again(all []keptTask) (waits bool, err error) {
	for _, was := range all {
		switch {
		case !k.repeats(was):
		case was.State == TaskHeld:
			return true, nil
		case was.State == TaskRunning:
			err = errRunning
		default:
			err = errUnknown
		}
	}
	return false, err
}

// hold keeps k, which the turn task wrote, for the owner, once where it
// waits already, and answers the ID it is kept under.
func (h *HeldTasks) hold(ctx context.Context, task string, k keptTask) (string, error) {
	// The ID names the page a new task of the personal Cowork takes.
	k.ID, k.State, k.HeldAt = cmp.Or(k.ID, uuid.NewString()), TaskHeld, h.now().UTC()
	// An approval that was cut short is settled before k is held to it.
	all, err := h.waiting(ctx)
	if err != nil {
		return "", err
	}
	if waits, err := k.again(all); waits || err != nil {
		return "", err
	}
	added := false
	err = h.change(ctx, func(all []keptTask) ([]keptTask, error) {
		waits, err := k.again(all)
		if waits || err != nil {
			return all, err
		}
		added = true
		return append(all, k), nil
	})
	if err == nil && added && h.notice != nil {
		h.notice(ctx, k.Bot, task, k.ID, k.Comment != nil)
	}
	return k.ID, err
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

// purged drops what waits on the personal pages ids, and the new tasks
// to go under one, which are about to be deleted for good. The Cowork
// is held while it runs, so it reads no page.
func (h *HeldTasks) purged(ctx context.Context, ids []string) error {
	on := func(k keptTask) bool {
		return !k.Organization && (slices.Contains(ids, k.Page) || slices.Contains(ids, k.Parent))
	}
	all, err := h.read(ctx)
	if err != nil || !slices.ContainsFunc(all, on) {
		return err
	}
	return h.change(ctx, func(all []keptTask) ([]keptTask, error) { return slices.DeleteFunc(all, on), nil })
}

// stand keeps where the held task id stands.
func (h *HeldTasks) stand(ctx context.Context, id string, state TaskState) error {
	return h.change(ctx, func(all []keptTask) ([]keptTask, error) {
		i := slices.IndexFunc(all, func(k keptTask) bool { return k.ID == id })
		if i < 0 {
			return nil, ErrNotHeld
		}
		all[i].State = state
		return all, nil
	})
}

// settleAll answers everything held once each approval that did not
// reach its end is settled: the app closed in it, or its end could not
// be kept. The personal Cowork says whether it did one, by its ID, so
// that one is dropped or waits again. An organization's says nothing,
// so that one is unknown for good. Where the personal Cowork cannot be
// read about one, that one alone is answered as unknown, and is asked
// about again the next time. deciding is held.
func (h *HeldTasks) settleAll(ctx context.Context) ([]keptTask, error) {
	all, err := h.read(ctx)
	if err != nil {
		return nil, err
	}
	gone, states, unread := map[string]bool{}, map[string]TaskState{}, map[string]bool{}
	for _, k := range all {
		switch {
		case k.State != TaskRunning:
		case h.over[k.ID]:
			gone[k.ID] = true
		case k.Organization:
			states[k.ID] = TaskUnknown
		default:
			did, known, err := h.did(ctx, k)
			switch {
			case ctx.Err() != nil:
				return nil, ctx.Err()
			case err != nil:
				slog.WarnContext(ctx, "whether what was held was done could not be read", "id", k.ID, "error", err)
				unread[k.ID] = true
			case known:
				gone[k.ID], states[k.ID] = did, TaskHeld
			}
		}
	}
	answer := func(all []keptTask) []keptTask {
		for i, k := range all {
			if unread[k.ID] {
				all[i].State = TaskUnknown
			}
		}
		return all
	}
	if len(gone)+len(states) == 0 {
		return answer(all), nil
	}
	settled := func(all []keptTask) ([]keptTask, error) {
		all = slices.DeleteFunc(all, func(k keptTask) bool { return gone[k.ID] })
		for i, k := range all {
			if state, ok := states[k.ID]; ok {
				all[i].State = state
			}
		}
		return all, nil
	}
	if err := h.change(ctx, settled); err != nil {
		// What is kept is settled again the next time it is read.
		slog.WarnContext(ctx, "how the held tasks stand was not kept", "error", err)
	}
	all, err = settled(all)
	return answer(all), err
}

// settle is settleAll with the held tasks alone.
func (h *HeldTasks) settle(ctx context.Context) ([]keptTask, error) {
	all, err := h.settleAll(ctx)
	return slices.DeleteFunc(all, func(k keptTask) bool { return k.Comment != nil }), err
}

// waiting answers everything held, the oldest first.
func (h *HeldTasks) waiting(ctx context.Context) ([]keptTask, error) {
	read := h.read
	// While one is being done, what else there is was settled before it.
	if h.deciding.TryLock() {
		defer h.deciding.Unlock()
		read = h.settleAll
	}
	return read(ctx)
}

// List answers the held tasks, the oldest first.
func (h *HeldTasks) List(ctx context.Context) ([]HeldTask, error) {
	all, err := h.waiting(ctx)
	if err != nil {
		return nil, err
	}
	out := []HeldTask{}
	for _, k := range all {
		if k.Comment == nil {
			out = append(out, k.HeldTask)
		}
	}
	return out, nil
}

// Approve does the held task id as its bot wrote it, once, and where
// forGood lets the bot's tasks and mail to its Scope go from now on, the
// choice the owner has on a held mail. That it is being done is kept
// before it is. One that can no longer be done is dropped, and the
// error says why; one that failed for now is still held; and one that
// may have been done or not is ErrHeldUnsure, now and at each approval
// after.
func (h *HeldTasks) Approve(ctx context.Context, id string, forGood bool) error {
	h.deciding.Lock()
	defer h.deciding.Unlock()
	all, err := h.settle(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(k keptTask) bool { return k.ID == id })
	if i < 0 {
		return ErrNotHeld
	}
	k := all[i]
	if k.State == TaskUnknown {
		return ErrHeldUnsure
	}
	if err := h.stand(ctx, id, TaskRunning); err != nil {
		return err
	}
	err = h.approved(ctx, k)
	if err != nil && !k.Organization && h.coworks.PersonalTasks != nil {
		// A write can fail after it gave the task.
		if did, didErr := h.coworks.PersonalTasks.Did(ctx, k.Page, k.ID); didErr == nil && did {
			err = nil
		}
	}
	if err != nil {
		return h.failed(ctx, id, err)
	}
	h.end(ctx, id)
	if !forGood {
		return nil
	}
	if err := h.allow(ctx, k.Bot, k.Reached); err != nil {
		slog.WarnContext(ctx, "a sent task's approval for good was not kept", "error", err)
		return ErrHeldNotAllowed
	}
	return nil
}

// BeganAway has the held task or comment id go on as one that began on
// another of the owner's devices, whose words approve it, and answers
// the page that it is written to.
func (h *HeldTasks) BeganAway(ctx context.Context, id string) (page string, err error) {
	err = h.change(ctx, func(all []keptTask) ([]keptTask, error) {
		i := slices.IndexFunc(all, func(k keptTask) bool { return k.ID == id })
		if i < 0 {
			return nil, ErrNotHeld
		}
		all[i].Origin.Marks |= message.MarkAway
		// A new task's page takes its ID.
		page = cmp.Or(all[i].Page, id)
		return all, nil
	})
	return page, err
}

// did says whether the personal Cowork did k, by its ID, and false in
// its second answer where the hub reaches none to ask.
func (h *HeldTasks) did(ctx context.Context, k keptTask) (did, known bool, err error) {
	switch {
	case k.Comment != nil && !k.Comment.OnTask && h.coworks.PersonalComments != nil:
		did, err = h.coworks.PersonalComments.Commented(ctx, k.Page, k.ID)
	case (k.Comment == nil || k.Comment.OnTask) && h.coworks.PersonalTasks != nil:
		did, err = h.coworks.PersonalTasks.Did(ctx, k.Page, k.ID)
	default:
		return false, false, nil
	}
	return did, err == nil, err
}

// failed keeps what became of the held task id, whose doing failed with
// err, and answers the owner's error.
func (h *HeldTasks) failed(ctx context.Context, id string, err error) error {
	return h.ended(ctx, id, taskReasons, err)
}

// ended is failed with the reasons why of what is held.
func (h *HeldTasks) ended(ctx context.Context, id string, why reasons, err error) error {
	reason, ended := why.ends(err)
	state, unsure := TaskHeld, errors.Is(err, ErrUnsure)
	switch {
	case unsure:
		reason, state = why.unsure, TaskUnknown
	case ended:
		h.end(ctx, id)
		return reason
	default:
		reason = errorx.Wrap(err, "do what was held")
	}
	if err := h.stand(ctx, id, state); err != nil {
		// It is kept as running, which is settled when it is next read.
		slog.WarnContext(ctx, "how a held task stands was not kept", "error", err)
	}
	return reason
}

// end drops the held task id, whose approval came to its end. One that
// cannot be dropped now is when it is settled.
func (h *HeldTasks) end(ctx context.Context, id string) {
	// A page deleted for good has taken its own away.
	if err := h.drop(ctx, id); err != nil && !errors.Is(err, ErrNotHeld) {
		h.over[id] = true
		slog.WarnContext(ctx, "a held task that ended was not dropped", "error", err)
	}
}

// Refuse drops the held task id, which nobody is given, or which the
// owner has looked into where that is not known.
func (h *HeldTasks) Refuse(ctx context.Context, id string) error {
	h.deciding.Lock()
	defer h.deciding.Unlock()
	all, err := h.settle(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(all, func(k keptTask) bool { return k.ID == id }) {
		return ErrNotHeld
	}
	return h.drop(ctx, id)
}

// approved is do of what the owner approved. The approval is of no turn
// of the bot's, so what goes to an organization goes in a run of its
// own, which is as outside as the turn that wrote it was.
func (h *HeldTasks) approved(ctx context.Context, k keptTask) error {
	if !k.Organization || h.apart == nil {
		return h.do(ctx, k)
	}
	return h.apart(ctx, k.Bot, k.Origin.Marks.Outside(), func(ctx context.Context) error { return h.do(ctx, k) })
}

// do is k as its bot does it, which asked for it: the owner approved it
// and did not ask.
func (h *HeldTasks) do(ctx context.Context, k keptTask) error {
	registered, err := h.registered(ctx, k.Bot)
	if err != nil {
		return err
	}
	if k.Comment != nil && !k.Comment.OnTask {
		return h.comment(ctx, k, registered)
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
	if k.Comment != nil {
		return h.taskComment(ctx, k, all)
	}
	ask := askOf(k.Question)
	page := k.Page
	if page == "" {
		if task.CheckText(k.Body) != nil || task.CheckLinks(k.links()) != nil {
			return ErrHeldOverLimit
		}
		page, err = k.ID, all.GiveApproved(ctx, k.Bot, k.ID, tasktool.Draft{
			Title: k.Title, Text: k.Body, Assignee: k.To, Due: k.Due, Links: k.links(), Ask: ask,
		})
	} else {
		err = all.MoveApproved(ctx, k.Bot, k.ID, k.Page,
			document.TaskSeen{Version: k.Version, Title: k.Title, Body: k.Body},
			tasktool.MoveDraft{Move: string(k.Move), Over: k.Over, To: k.To, Ask: ask})
	}
	if err != nil || k.Organization || h.happened == nil {
		return err
	}
	// The work is done and must not be answered as failed, which would
	// have the owner do it twice.
	if err := h.happened(context.WithoutCancel(ctx), k.Bot, k.To, page, k.Origin); err != nil {
		slog.WarnContext(ctx, "an approved task was done, and its bot will not be woken by it",
			"task", k.ID, "bot", k.To, "error", err)
	}
	return nil
}

// links are what the held new task links.
func (k keptTask) links() []string {
	if k.Parent == "" {
		return k.Links
	}
	return append(slices.Clone(k.Links), k.Parent)
}

// taskComment makes the held comment k on a task as its bot, and wakes
// whom it mentions.
func (h *HeldTasks) taskComment(ctx context.Context, k keptTask, all Tasks) error {
	if err := all.CommentApproved(ctx, k.Bot, k.ID, k.Page, k.Comment.Body); err != nil {
		return err
	}
	if k.Organization || h.happened == nil {
		return nil
	}
	wakes := k.Comment.Mentions
	if h.coworks.PersonalTasks != nil {
		detail, ok, err := h.coworks.PersonalTasks.Any(ctx, k.Page)
		switch {
		case err != nil:
			slog.WarnContext(ctx, "an approved comment was made, and whoever has its task will not be woken by it",
				"comment", k.ID, "error", err)
		case ok:
			wakes = commentWakes(k.Comment.Body, detail.Task.Assignee.ID)
		}
	}
	for _, to := range wakes {
		if to == k.Bot {
			continue
		}
		if err := h.happened(context.WithoutCancel(ctx), k.Bot, to, k.Page, k.Origin); err != nil {
			slog.WarnContext(ctx, "an approved comment was made, and its bot will not be woken by it",
				"comment", k.ID, "bot", to, "error", err)
		}
	}
	return nil
}

// OnDone has f told of each approved task that was written, which may
// wake whom it goes to.
func (h *HeldTasks) OnDone(f func(ctx context.Context, from, to, page string, o message.Origin) error) {
	h.happened = f
}

// Apart is botrun.Service's Apart.
type Apart func(ctx context.Context, bot string, outside bool, f func(ctx context.Context) error) error

// WithApart has apart run what an approval has a registered bot do.
func (h *HeldTasks) WithApart(apart Apart) { h.apart = apart }

// reasons are the owner's errors of what is held, a task's or a
// comment's.
type reasons struct {
	moved, nobody, noPage, unsure error
	// refused is the code of whatever else the Cowork refuses.
	refused string
}

var (
	taskReasons = reasons{
		moved: ErrHeldMoved, nobody: ErrHeldNobody, noPage: ErrHeldNoPage, unsure: ErrHeldUnsure,
		refused: "held_task.refused",
	}
	commentReasons = reasons{
		moved: ErrCommentMoved, nobody: ErrCommentNobody, noPage: ErrCommentNoPage,
		unsure: ErrCommentUnsure, refused: "held_comment.refused",
	}
)

// ends says whether err is why what is held can never be done, and that
// reason.
func (r reasons) ends(err error) (error, bool) {
	switch {
	case errors.Is(err, ErrHeldOverLimit):
		return err, false
	case errors.Is(err, tasktool.ErrMoved), errors.Is(err, document.ErrPlaceGone), errors.Is(err, cowork.ErrPlaceRepeated),
		errors.Is(err, document.ErrUnknownComment), errors.Is(err, document.ErrThreadResolved):
		return r.moved, true
	case errors.Is(err, ErrHeldNobody), errors.Is(err, errNotHere), errors.Is(err, participant.ErrUnknown):
		return r.nobody, true
	case errors.Is(err, document.ErrReserved), errors.Is(err, document.ErrTrashed):
		// Of a page a bot may write on, it is one in the trash.
		return r.noPage, true
	}
	switch errorx.KindOf(err) {
	case errorx.KindNotFound:
		return r.noPage, true
	case errorx.KindInvalidArgument, errorx.KindPermissionDenied, errorx.KindFailedPrecondition, errorx.KindAlreadyExists:
		return errorx.WrapWithCode(err, r.refused, "the Cowork does not take this, so it was not sent", nil,
			errorx.KindFailedPrecondition), true
	}
	return err, false
}

// askOf is a held question as the tools send it.
func askOf(q *document.TaskQuestionDraft) *tasktool.Ask {
	if q == nil {
		return nil
	}
	out := &tasktool.Ask{Text: q.Text, Context: q.Context, Multiple: q.Multiple}
	for _, b := range q.Buttons {
		out.Buttons = append(out.Buttons, tasktool.Button{Label: b.Label, Kind: string(b.Kind), Note: b.Note})
	}
	return out
}
