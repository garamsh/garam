package bottool_test

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/errorx"
)

var errFull = errors.New("no space left on device")

// fullDisk is a store of held tasks that keeps left more writes.
type fullDisk struct {
	*disk.Store
	left int
}

func (f *fullDisk) KeepHeldTasks(ctx context.Context, data []byte) error {
	if f.left == 0 {
		return errFull
	}
	f.left--
	return f.Store.KeepHeldTasks(ctx, data)
}

// approvals are the held tasks kept in store as a start of the app
// reads them, over the personal tasks, or org's where there is one.
func approvals(store bottool.HeldStore, tasks *observed, nodes *disk.Store, org *orgTasks, sent *messages) *bottool.HeldTasks {
	if org != nil {
		return bottool.NewHeldTasks(store, bottool.Coworks{OrganizationTasks: org}, always, sent.allow, time.Now)
	}
	personal := bottool.PersonalCowork{Nodes: nodes}
	return bottool.NewHeldTasks(store, bottool.Coworks{
		Personal: personal, PersonalTasks: bottool.PersonalTasks{Store: tasks.Store, People: anyone{}, Cowork: personal},
	}, func(context.Context, string) (bool, error) { return false, nil }, sent.allow, time.Now)
}

func titlesOf(t *testing.T, tasks *observed, who string) []string {
	t.Helper()
	all, err := tasks.Tasks(t.Context(), who)
	require.NoError(t, err)
	out := []string{}
	for _, one := range all.Tasks {
		out = append(out, one.Title)
	}
	return out
}

// closedIn leaves the one held task as an app that closed while it was
// being done does.
func closedIn(t *testing.T, store *disk.Store) {
	t.Helper()
	data, err := store.HeldTasks(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, bytes.Count(data, []byte(`"state":"held"`)))
	require.NoError(t, store.KeepHeldTasks(t.Context(), bytes.Replace(data, []byte(`"state":"held"`), []byte(`"state":"running"`), 1)))
}

// TestHeldTasks_OfAPageGiveWhatTheOwnerWasShown holds that a held task
// of a page that is there shows its body, and that nobody is given a
// page the bot changed after it was held.
func TestHeldTasks_OfAPageGiveWhatTheOwnerWasShown(t *testing.T) {
	s, tasks, _, sent := tasksOfMira(t)
	ctx := t.Context()
	sent.hold = true
	id, over := answered(t, s.Call(ctx, call(tasktool.GiveTask, `{"to":"me","title":"Mine","body":"Harmless body"}`)))
	give := call(tasktool.GiveTask, on(id, over, `,"to":"noor"`))
	assertHeld(t, s.Call(ctx, give))
	held := heldTasks(t, sent)
	require.Len(t, held, 1)
	assert.Equal(t, []string{"Mine", "Harmless body"}, []string{held[0].Title, held[0].Body})

	tasks.rewrite(t, id, func(kept *personaltask.Task) { kept.Text = "Pay the bill" })
	require.ErrorIs(t, sent.held.Approve(ctx, held[0].ID, true), bottool.ErrHeldMoved)
	assert.Empty(t, titlesOf(t, tasks, "noor"))
	assert.Empty(t, heldTasks(t, sent))
	assert.Empty(t, sent.allowed)

	assertHeld(t, s.Call(ctx, give))
	require.NoError(t, sent.held.Approve(ctx, heldTasks(t, sent)[0].ID, false))
	assert.Equal(t, []string{"Mine"}, titlesOf(t, tasks, "noor"), "the control: the page as it was shown is given")
	kept, err := tasks.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "Pay the bill", kept.Text)
}

// TestHeldTasks_OfThePersonalCoworkAreDoneOnceHoweverAnApprovalEnds
// holds that one approval gives one task where its end could not be
// kept, where the app closed after it or before it, and where that it
// began could not be kept.
func TestHeldTasks_OfThePersonalCoworkAreDoneOnceHoweverAnApprovalEnds(t *testing.T) {
	for name, one := range map[string]func(*testing.T, bottool.Service) string{
		"a new task": func(*testing.T, bottool.Service) string { return `{"to":"noor","title":"Ship"}` },
		"a page that is there": func(t *testing.T, s bottool.Service) string {
			id, over := answered(t, s.Call(t.Context(), call(tasktool.GiveTask, `{"to":"me","title":"Ship"}`)))
			return on(id, over, `,"to":"noor"`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, tasks, store, sent := tasksOfMira(t)
			ctx := t.Context()
			sent.hold = true
			assertHeld(t, s.Call(ctx, call(tasktool.GiveTask, one(t, s))))
			id := heldTasks(t, sent)[0].ID

			full := &fullDisk{Store: store}
			held := approvals(full, tasks, store, nil, sent)
			require.ErrorIs(t, held.Approve(ctx, id, false), errFull)
			assert.Empty(t, titlesOf(t, tasks, "noor"), "nothing is done before it is kept that it is")

			full.left = 1
			require.NoError(t, held.Approve(ctx, id, false))
			assert.Equal(t, []string{"Ship"}, titlesOf(t, tasks, "noor"))
			left, err := held.List(ctx)
			require.NoError(t, err)
			assert.Empty(t, left, "it was done, though that could not be kept")
			require.ErrorIs(t, held.Approve(ctx, id, false), bottool.ErrNotHeld)

			again := approvals(store, tasks, store, nil, sent)
			require.ErrorIs(t, again.Approve(ctx, id, false), bottool.ErrNotHeld, "nor after the app starts again")
			assert.Equal(t, []string{"Ship"}, titlesOf(t, tasks, "noor"))
		})
	}

	t.Run("closed before it was done", func(t *testing.T) {
		s, tasks, store, sent := tasksOfMira(t)
		sent.hold = true
		assertHeld(t, s.Call(t.Context(), call(tasktool.GiveTask, `{"to":"noor","title":"Ship"}`)))
		closedIn(t, store)
		held := approvals(store, tasks, store, nil, sent)
		left, err := held.List(t.Context())
		require.NoError(t, err)
		require.Len(t, left, 1)
		assert.Equal(t, bottool.TaskHeld, left[0].State, "nobody was given it, so it waits")
		require.NoError(t, held.Approve(t.Context(), left[0].ID, false))
		assert.Equal(t, []string{"Ship"}, titlesOf(t, tasks, "noor"))
	})
}

// toolsOfReg are the tools of an organization's bot, whose tasks to
// others wait in sent.held.
func toolsOfReg(org *orgTasks, sent *messages) bottool.Service {
	return bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{OrganizationTasks: org}, &servers{}, nil, always,
		bottool.WithHeldTasks(sent.held),
		bottool.WithChannels(func(context.Context, string) (string, error) { return "org:acme", nil }))
}

// heldByReg holds one task of an organization's bot in a new Cowork,
// and answers it with its store.
func heldByReg(t *testing.T, org *orgTasks, sent *messages) (*disk.Store, bottool.HeldTask) {
	t.Helper()
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	sent.hold, sent.held = true, approvals(store, nil, nil, org, sent)
	assertHeld(t, toolsOfReg(org, sent).Call(t.Context(), call(tasktool.GiveTask, `{"to":"grn:acme/iam/user/kim","title":"Ship"}`)))
	held := heldTasks(t, sent)
	require.Len(t, held, 1)
	return store, held[0]
}

// assertUnknown holds that the held task id is unknown, that approving
// it sends nothing again, and that the owner may drop it.
func assertUnknown(t *testing.T, held *bottool.HeldTasks, org *orgTasks, id string) {
	t.Helper()
	sent := len(org.given)
	all, err := held.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, bottool.TaskUnknown, all[0].State)
	require.ErrorIs(t, held.Approve(t.Context(), id, true), bottool.ErrHeldUnsure)
	assert.Len(t, org.given, sent)
	require.NoError(t, held.Refuse(t.Context(), id))
	all, err = held.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, all)
}

// TestHeldTasks_OfAnOrganizationAreNotSentAgainWhereTheirEndIsUnknown
// holds that a task to an organization is unknown, and never sent
// again, where the answer was lost, where the app closed in it, and
// where it was done and that could not be kept.
func TestHeldTasks_OfAnOrganizationAreNotSentAgainWhereTheirEndIsUnknown(t *testing.T) {
	t.Run("the answer was lost", func(t *testing.T) {
		org, sent := &orgTasks{lost: true}, &messages{}
		_, one := heldByReg(t, org, sent)
		require.ErrorIs(t, sent.held.Approve(t.Context(), one.ID, true), bottool.ErrHeldUnsure)
		assert.Len(t, org.given, 1)
		assertUnknown(t, sent.held, org, one.ID)
		assert.Empty(t, sent.allowed)
	})
	t.Run("the app closed in it", func(t *testing.T) {
		org, sent := &orgTasks{}, &messages{}
		store, one := heldByReg(t, org, sent)
		closedIn(t, store)
		assertUnknown(t, approvals(store, nil, nil, org, sent), org, one.ID)
		assert.Empty(t, org.given)
	})
	t.Run("that it was done was not kept", func(t *testing.T) {
		org, sent := &orgTasks{}, &messages{}
		store, one := heldByReg(t, org, sent)
		held := approvals(&fullDisk{Store: store, left: 1}, nil, nil, org, sent)
		require.NoError(t, held.Approve(t.Context(), one.ID, false))
		left, err := held.List(t.Context())
		require.NoError(t, err)
		assert.Empty(t, left, "this start of the app knows it was done")
		require.ErrorIs(t, held.Approve(t.Context(), one.ID, false), bottool.ErrNotHeld)
		assertUnknown(t, approvals(store, nil, nil, org, sent), org, one.ID)
		assert.Len(t, org.given, 1)
	})
}

// TestHeldTasks_AreRunningWhileTheyAreDone holds that the list answers
// while one is being done, and says which.
func TestHeldTasks_AreRunningWhileTheyAreDone(t *testing.T) {
	org, sent := &orgTasks{began: make(chan struct{}), end: make(chan struct{})}, &messages{}
	_, one := heldByReg(t, org, sent)
	done := make(chan error)
	go func() { done <- sent.held.Approve(t.Context(), one.ID, false) }()
	<-org.began
	all := heldTasks(t, sent)
	require.Len(t, all, 1)
	assert.Equal(t, bottool.TaskRunning, all[0].State)
	close(org.end)
	require.NoError(t, <-done)
	assert.Empty(t, heldTasks(t, sent))
}

// TestHeldTasks_GoWithAPageDeletedForGood holds that deleting a page
// for good drops what waits on the task copied from it, and what an
// earlier version held to go under it, and nothing else.
func TestHeldTasks_GoWithAPageDeletedForGood(t *testing.T) {
	s, tasks, store, sent := tasksOfMira(t)
	ctx := t.Context()
	sent.hold = true
	drawer, err := store.CreateNode(ctx, participant.OwnerID, document.NodeDraft{Name: "Top", Type: document.NodeDrawer})
	require.NoError(t, err)
	page, err := store.CreateNode(ctx, participant.OwnerID, document.NodeDraft{Name: "Page", Type: document.NodePage})
	require.NoError(t, err)
	copied, err := tasks.giveAt(ctx, page.ID, "mira", document.TaskDraft{Title: "Page"})
	require.NoError(t, err)
	other, otherOver := answered(t, s.Call(ctx, call(tasktool.GiveTask, `{"to":"me","title":"Other"}`)))
	for _, arguments := range []string{
		on(copied.Page, copied.Last.ID, `,"to":"noor"`), on(other, otherOver, `,"to":"noor"`),
		`{"to":"noor","title":"New"}`, `{"to":"noor","title":"Elsewhere"}`,
	} {
		assertHeld(t, s.Call(ctx, call(tasktool.GiveTask, arguments)))
	}
	// An earlier version held a new task with the page to go under.
	data, err := store.HeldTasks(ctx)
	require.NoError(t, err)
	under := bytes.Index(data, []byte(`"title":"New"`))
	require.Positive(t, under)
	at := under + bytes.Index(data[under:], []byte(`"parent":""`))
	data = slices.Concat(data[:at], []byte(`"parent":"`+drawer.ID+`"`), data[at+len(`"parent":""`):])
	require.NoError(t, store.KeepHeldTasks(ctx, data))
	titles := func() []string {
		out := []string{}
		for _, one := range heldTasks(t, sent) {
			out = append(out, one.Title)
		}
		return out
	}
	for _, id := range []string{drawer.ID, page.ID} {
		_, err = store.TrashNode(ctx, participant.OwnerID, id)
		require.NoError(t, err)
	}
	assert.Len(t, titles(), 4, "what is in the trash may come back")

	// The screens' delete for good and the tree's both take them along.
	require.NoError(t, store.PurgePage(ctx, page.ID))
	assert.Equal(t, []string{"Other", "New", "Elsewhere"}, titles())
	require.NoError(t, store.PurgeNode(ctx, drawer.ID))
	assert.Equal(t, []string{"Other", "Elsewhere"}, titles())
}

// TestHeldTasks_ThatFailedBeforeTheyWereSentStillWait holds that what
// was refused before it was sent waits as it did.
func TestHeldTasks_ThatFailedBeforeTheyWereSentStillWait(t *testing.T) {
	org, sent := &orgTasks{fail: errorx.New(errorx.KindUnauthenticated, "sign in")}, &messages{}
	_, one := heldByReg(t, org, sent)
	require.ErrorIs(t, sent.held.Approve(t.Context(), one.ID, false), org.fail)
	assert.Equal(t, []bottool.HeldTask{one}, heldTasks(t, sent))
}

func TestHeldTasks_SentAndNotKeptAsAllowedSayJustThat(t *testing.T) {
	org, sent := &orgTasks{}, &messages{allowFails: errFull}
	_, one := heldByReg(t, org, sent)

	require.ErrorIs(t, sent.held.Approve(t.Context(), one.ID, true), bottool.ErrHeldNotAllowed)

	assert.Len(t, org.given, 1)
	assert.Empty(t, heldTasks(t, sent))
}

// TestHeldTasks_CalledForAgainWaitOnce holds that the same task waits
// once, and that one that differs in anything it says waits beside it.
func TestHeldTasks_CalledForAgainWaitOnce(t *testing.T) {
	s, tasks, _, sent := tasksOfMira(t)
	ctx := t.Context()
	sent.hold = true
	give := func(bot, arguments string) {
		c := call(tasktool.GiveTask, arguments)
		c.Bot = bot
		assertHeld(t, s.Call(ctx, c))
	}
	const same = `{"to":"noor","title":"Ship","body":"All of it","due":"2027-01-02","question":"When?","context":"c","buttons":[{"label":"Now","note":"n"}]}`
	for range 3 {
		give("mira", same)
	}
	first := heldTasks(t, sent)
	require.Len(t, first, 1)
	for i, other := range []string{
		strings.Replace(same, "Ship", "Test", 1), strings.Replace(same, "All of it", "Some", 1),
		strings.Replace(same, "01-02", "01-03", 1), strings.Replace(same, "When?", "Why?", 1),
		strings.Replace(same, "Now", "Later", 1), strings.Replace(same, `"noor"`, `"zoe"`, 1),
	} {
		give("mira", other)
		assert.Len(t, heldTasks(t, sent), i+2, other)
	}
	give("zoe", same)
	all := heldTasks(t, sent)
	require.Len(t, all, 8, "another bot's is its own")
	assert.Equal(t, first[0], all[0])

	id, over := answered(t, s.Call(ctx, call(tasktool.GiveTask, `{"to":"me","title":"Mine","body":"One"}`)))
	onPage := on(id, over, `,"to":"noor"`)
	give("mira", onPage)
	give("mira", onPage)
	assert.Len(t, heldTasks(t, sent), 9)
	for _, body := range []string{"Two", "One"} {
		tasks.rewrite(t, id, func(kept *personaltask.Task) { kept.Text = body })
	}
	give("mira", onPage)
	assert.Len(t, heldTasks(t, sent), 10, "the page is at another version, though it says the same")
}

// TestHeldTasks_ApprovedAndNotKnownToBeDoneAreNotHeldAgain holds that a
// bot calling again for a task that is being sent, or that may have
// been, is told so and nothing more waits; and that it may once the
// owner dropped it.
func TestHeldTasks_ApprovedAndNotKnownToBeDoneAreNotHeldAgain(t *testing.T) {
	org, sent := &orgTasks{began: make(chan struct{}), end: make(chan struct{}), lost: true}, &messages{}
	store, one := heldByReg(t, org, sent)
	s := toolsOfReg(org, sent)
	again := func() bottool.Answer {
		return s.Call(t.Context(), call(tasktool.GiveTask, `{"to":"grn:acme/iam/user/kim","title":"Ship"}`))
	}
	done := make(chan error)
	go func() { done <- sent.held.Approve(t.Context(), one.ID, false) }()
	<-org.began
	running := again()
	assert.True(t, running.Failed)
	assert.Contains(t, running.Text, "it is being sent now")
	assert.Len(t, heldTasks(t, sent), 1)
	close(org.end)
	require.ErrorIs(t, <-done, bottool.ErrHeldUnsure)

	unknown := again()
	assert.True(t, unknown.Failed)
	assert.Contains(t, unknown.Text, "it is not known whether it was sent")
	require.Len(t, heldTasks(t, sent), 1)
	require.NoError(t, sent.held.Refuse(t.Context(), one.ID))
	assertHeld(t, again())

	// An approval the app closed in is told as unknown before the owner
	// has listed what waits.
	closedIn(t, store)
	sent.held = approvals(store, nil, nil, org, sent)
	s = toolsOfReg(org, sent)
	assert.Contains(t, again().Text, "it is not known whether it was sent")
}

// TestHeldTasks_ThatWereApprovedAwayBeganAway holds that whoever is told
// of a task that another device let go is told that it began there.
func TestHeldTasks_ThatWereApprovedAwayBeganAway(t *testing.T) {
	for _, away := range []bool{true, false} {
		s, _, _, sent := tasksOfMira(t)
		ctx := t.Context()
		sent.hold = true
		var at message.Origin
		var on string
		sent.held.OnDone(func(_ context.Context, _, _, page string, o message.Origin) error {
			at, on = o, page
			return nil
		})
		assertHeld(t, s.Call(ctx, call(tasktool.GiveTask, `{"to":"noor","title":"Theirs","body":"b"}`)))
		held := heldTasks(t, sent)
		require.Len(t, held, 1)
		if away {
			page, err := sent.held.BeganAway(ctx, held[0].ID)
			require.NoError(t, err)
			assert.Equal(t, held[0].ID, page, "a new task's page takes its ID")
		}
		require.NoError(t, sent.held.Approve(ctx, held[0].ID, false))
		assert.Equal(t, away, at.Marks.Away())
		assert.Equal(t, held[0].ID, on)
		_, err := sent.held.BeganAway(ctx, held[0].ID)
		assert.ErrorIs(t, err, bottool.ErrNotHeld)
	}
}
