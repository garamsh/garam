package bottool_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/lib/errorx"
)

var errNoRun = errorx.NewWithReason(errorx.KindPermissionDenied, errorx.Reason{Code: "bot.no_run"}, "the token names no run")

// inRuns is an organization whose bot was in a run before, so that garam
// takes nothing from it outside one. It notes the runs named.
type inRuns struct {
	*orgTasks
	bottool.Comments
	named []string
}

func (o *inRuns) took(ctx context.Context) error {
	if botrun.Of(ctx) == "" {
		return errNoRun
	}
	o.named = append(o.named, botrun.Of(ctx))
	return nil
}

func (o *inRuns) GiveApproved(ctx context.Context, bot, id string, d tasktool.Draft) error {
	if err := o.took(ctx); err != nil {
		return err
	}
	return o.orgTasks.GiveApproved(ctx, bot, id, d)
}

func (o *inRuns) CommentApproved(ctx context.Context, _, _, _, _ string) error { return o.took(ctx) }

// apart is a bottool.Apart that notes how outside each run was begun,
// and begins none where refused is set.
type apart struct {
	outside []bool
	refused error
}

func (a *apart) run(ctx context.Context, bot string, outside bool, f func(ctx context.Context) error) error {
	if a.refused != nil {
		return a.refused
	}
	a.outside = append(a.outside, outside)
	return f(botrun.WithID(ctx, "apart of "+bot))
}

// heldItem is a held item of an organization's as the store keeps it.
func heldItem(t *testing.T, kept string) *disk.Store {
	t.Helper()
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	require.NoError(t, store.KeepHeldTasks(t.Context(), []byte("["+kept+"]")))
	return store
}

// TestHeldTasks_AnOrganizationsGoInARunOfTheirOwn holds that what the
// owner approves outside the bot's turns names a run begun for it, as
// outside as the turn that wrote it was, and is held on where garam
// begins none.
func TestHeldTasks_AnOrganizationsGoInARunOfTheirOwn(t *testing.T) {
	task := func(h *bottool.HeldTasks) error { return h.Approve(t.Context(), "h1", false) }
	comment := func(h *bottool.HeldTasks) error { return h.ApproveComment(t.Context(), "h1", false) }
	for name, c := range map[string]struct {
		kept    string
		approve func(*bottool.HeldTasks) error
		outside bool
	}{
		"a task": {`"to":"grn:kim","title":"Ship"`, task, false},
		"a task of a turn that read outside words": {`"to":"grn:kim","title":"Ship","origin":{"marks":1}`, task, true},
		"a comment": {`"page":"t1","comment":{"body":"see","onTask":true}`, comment, false},
	} {
		t.Run(name, func(t *testing.T) {
			org := &inRuns{orgTasks: &orgTasks{}}
			store := heldItem(t, `{"id":"h1","bot":"mira","organization":true,"state":"held",`+c.kept+`}`)
			held := bottool.NewHeldTasks(store, bottool.Coworks{OrganizationTasks: org}, always, (&messages{}).allow, time.Now)
			runs := &apart{refused: errorx.Wrap(errNoRun, "begin a run", errorx.KindUnavailable)}
			held.WithApart(runs.run)

			require.Error(t, c.approve(held))
			assert.Empty(t, org.named)
			runs.refused = nil
			require.NoError(t, c.approve(held), "one that no run began for is still held")

			assert.Equal(t, []string{"apart of mira"}, org.named)
			assert.Equal(t, []bool{c.outside}, runs.outside)
		})
	}
}

// view is the organization as the owner is shown it.
type view struct{ bottool.OwnersView }

func (view) Title(_ context.Context, _, id string) (string, error) { return "Title of " + id, nil }

func (view) Comments(_ context.Context, _, page string, q document.CommentQuery) (document.CommentList, error) {
	return document.CommentList{Comments: []document.Comment{{ID: q.Thread, Body: "on " + page}}}, nil
}

// TestHeldTasks_ShowTheOrganizationAsItsOwnerReadsIt holds that what the
// owner is shown of a held item of an organization's is asked for as
// them: a bottool.Coworks with nothing read as the bot answers it.
func TestHeldTasks_ShowTheOrganizationAsItsOwnerReadsIt(t *testing.T) {
	held := bottool.NewHeldTasks(heldItem(t, ""), bottool.Coworks{Shown: view{}}, always, (&messages{}).allow, time.Now)
	task := bottool.HeldTask{Bot: "mira", Organization: true, Parent: "p1", Links: []string{"p2"}}

	title, err := held.ParentTitle(t.Context(), task)
	require.NoError(t, err)
	assert.Equal(t, "Title of p1", title)
	assert.Contains(t, held.LinkTitles(t.Context(), task), "Title of p2")
	first, _, err := held.Thread(t.Context(), bottool.HeldComment{Bot: "mira", Organization: true, Page: "p1", Thread: "c1"})
	require.NoError(t, err)
	assert.Equal(t, "on p1", first.Body)
}
