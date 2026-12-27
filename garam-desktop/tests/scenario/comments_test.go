package scenario_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// asleep holds that no pass of the app starts the bot, now or later.
func (s *story) asleep(t *testing.T, bot string) {
	t.Helper()
	for range 3 {
		require.NoError(t, s.hub.Automations.Fire(t.Context()))
		require.NoError(t, s.hub.Registered.Deliver(t.Context()))
		s.idle(t, bot)
		s.clock.advance(20 * time.Minute)
	}
}

// TestComments_OnThePersonalCoworkTellABotAndStartNoTask holds over the
// whole hub that a bot mentioned in a comment, and one answered where
// it wrote, by the owner or by another bot, is given no task, and finds
// both in its inbox once its owner has it look.
func TestComments_OnThePersonalCoworkTellABotAndStartNoTask(t *testing.T) {
	cowork, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := beginWith(t, func(p *app.HubParts) { p.Cowork, p.Tasks, p.HeldTasks, p.Comments = cowork, cowork, cowork, cowork })
	comments := app.NewCoworkCommentService(app.NewCoworkShareService(cowork, nil, cowork.Shares(), cowork, noMarks{}, func(string, any) {}))
	s.hub.BotComments.Through(comments)
	ctx := t.Context()
	mira, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "mira", SOUL: "You help."})
	require.NoError(t, err)
	noor, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "noor", SOUL: "You help."})
	require.NoError(t, err)
	s.serve(t)
	page, err := cowork.CreatePage(ctx, participant.OwnerID, "", "")
	require.NoError(t, err)
	on := document.CommentedPage{Page: page.ID}

	first, err := comments.AddCoworkComment(ctx, on, document.CommentDraft{Body: "[@noor](person:" + noor.ID + ") look"})
	require.NoError(t, err)
	s.asleep(t, noor.ID)

	s.chat(t, mira.ID, "Tell noor on the page.")
	task := s.wake(t, mira.ID)
	said := s.call(t, mira.ID, bottool.CommentOnPage, map[string]any{
		"page": page.ID, "thread": first.ID, "unshared": true, "text": "[@noor](person:" + noor.ID + ") see this",
	})
	require.False(t, said.IsError, text(t, said))
	assert.Contains(t, text(t, said), `"thread":"`+first.ID+`"`, "in the owner's chat it waits for nobody")
	s.end(t, mira.ID, task.id, "")
	here := true
	on.Unshared = &here
	_, err = comments.AddCoworkComment(ctx, on, document.CommentDraft{Body: "Thanks.", Thread: first.ID})
	require.NoError(t, err)
	s.asleep(t, noor.ID)
	s.asleep(t, mira.ID)

	for bot, kind := range map[string]string{noor.ID: "mentioned", mira.ID: "replied"} {
		s.chat(t, bot, "Look in your inbox.")
		task := s.wake(t, bot)
		inbox := s.call(t, bot, bottool.ListInbox, map[string]any{})
		require.False(t, inbox.IsError, text(t, inbox))
		assert.Contains(t, text(t, inbox), `"kind":"`+kind+`"`)
		s.end(t, bot, task.id, "")
	}
}

// Comments is what is said about the organization's pages as the bots
// read it.
func (o *orgServer) Comments(acting account.Acting) bottool.Comments {
	return orgComments{org: o, acting: acting}
}

// orgComments tells the bot that somebody mentioned it.
type orgComments struct {
	bottool.Comments
	org    *orgServer
	acting account.Acting
}

func (c orgComments) Notices(ctx context.Context, bot string, _ bool) ([]document.TaskNotice, bool, error) {
	a, err := c.acting.Acting(ctx, bot)
	if err != nil {
		return nil, false, err
	}
	c.org.mu.Lock()
	defer c.org.mu.Unlock()
	c.org.bearers = append(c.org.bearers, "notices:"+a.Organization+":"+a.Slug)
	return []document.TaskNotice{{
		ID: "n1", Org: a.Organization, Page: "p", Comment: "c1", Thread: "c1", Title: "Plan", Kind: document.NoticeMentioned,
		By: document.TaskPerson{ID: "grn:acme/iam/user/bea", Name: "Bea"}, At: time.Now(),
	}}, false, nil
}

// TestComments_OfAnOrganizationTellABotAndStartNoTask holds that a
// notice waiting on the platform starts no task of a registered bot,
// which finds it in its inbox once it looks.
func TestComments_OfAnOrganizationTellABotAndStartNoTask(t *testing.T) {
	s, org, _, _ := beginRegistered(t)
	ctx := t.Context()
	_, err := s.hub.Registered.Request(ctx, "acme", registeredbot.Offer{Name: "Scout at Acme", SOUL: "You help Acme.", Isolation: "isolated"})
	require.NoError(t, err)
	org.state = registeredbot.StateActive
	require.NoError(t, s.hub.Registered.Sync(ctx))
	list, err := s.hub.Registered.List(ctx)
	require.NoError(t, err)
	bot := list[0].Bot
	s.serve(t)

	s.asleep(t, bot)
	assert.NotContains(t, org.bearers, "notices:acme:reg-1", "nothing asks for them but the bot's own look")

	s.chat(t, bot, "Look in your inbox.")
	task := s.wake(t, bot)
	inbox := s.call(t, bot, bottool.ListInbox, map[string]any{})
	require.False(t, inbox.IsError, text(t, inbox))
	assert.Contains(t, text(t, inbox), `"id":"n1"`)
	assert.Contains(t, org.bearers, "notices:acme:reg-1")
	s.end(t, bot, task.id, "")
	s.asleep(t, bot)
}

// noMarks keeps no page's marks, which no comment scenario reads.
type noMarks struct{}

func (noMarks) MarkItems(context.Context, []string, message.Marks) error { return nil }
func (noMarks) ItemsMarked(context.Context, []string) (message.Marks, error) {
	return 0, nil
}
