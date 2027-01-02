package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// givenMira is a PC whose bot mira has a task of another waiting at
// garam, where the run of it was asked for by Kim.
type givenMira struct {
	kept     givenwork.Kept
	isolated bool
	started  int
}

func (g *givenMira) Of(context.Context, string) (givenwork.Kept, error) { return g.kept, nil }

func (g *givenMira) Save(_ context.Context, _ string, k givenwork.Kept) error {
	g.kept = k
	return nil
}

func (*givenMira) Working(context.Context) ([]givenwork.Bot, error) {
	return []givenwork.Bot{{ID: "mira", Organization: "acme", Slug: "keeper"}}, nil
}

func (*givenMira) Basis(context.Context, string) (string, error) { return "claude sign-in", nil }

func (g *givenMira) Isolated(context.Context, string) bool { return g.isolated }

func (*givenMira) Owner(context.Context) (string, error) { return "grn:garam/iam/user/ada", nil }

func (*givenMira) InTeam(context.Context, string, string) ([]string, error) { return nil, nil }

func (*givenMira) Given(context.Context, string, string) ([]givenwork.Row, error) {
	return []givenwork.Row{{ID: "n1", Link: "grn:acme/iam/task/t1", Of: givenwork.OfMove, Move: "assign", From: kim}}, nil
}

func (*givenMira) BeginGiven(_ context.Context, _ string, rows []string, _ bool) (string, botrun.Held, error) {
	return "t1", botrun.Held{ID: "r1", Kind: botrun.KindGiven, Rows: rows, Askers: []botrun.Asker{{ID: kim}}}, nil
}

func (*givenMira) EndGiven(context.Context, string, string, botrun.Ending) error { return nil }

func (*givenMira) MayBeginGiven(context.Context, string, time.Time) (bool, error) { return true, nil }

func (*givenMira) KeepCall(context.Context, string, string, string) error { return nil }

func (*givenMira) CallTurn(context.Context, string, string) (string, error) { return "", nil }

func (*givenMira) Forget(context.Context, string) error { return nil }

func (*givenMira) UnbegunGiven(context.Context, string) ([]message.UnbegunGiven, error) {
	return nil, nil
}

func (*givenMira) StopWork(context.Context, string) error { return nil }

func (g *givenMira) StartGiven(context.Context, string, string, message.GivenWork, bool) error {
	g.started++
	return nil
}

const kim = "grn:garam/iam/user/kim"

func given(g *givenMira) *givenwork.Service {
	return givenwork.NewService(g, g, g, g, g, time.Now)
}

func TestGivenNotifierRun_SaysOnceThatOthersWorkWaitsForABotThatIsOff(t *testing.T) {
	mira := &givenMira{isolated: true}
	work := given(mira)
	require.NoError(t, work.Pass(t.Context()))
	require.Zero(t, mira.started)
	var sent []app.Notification
	send := func(n app.Notification) error { sent = append(sent, n); return nil }
	sleeps := 0
	sleep := func(context.Context, time.Duration) error {
		if sleeps++; sleeps == 3 {
			return context.Canceled
		}
		return work.Pass(t.Context())
	}

	app.NewGivenNotifier(work, named{}, send, sleep, nil).Run(t.Context(), func(err error) { t.Error(err) })

	assert.Equal(t, []app.Notification{{
		Bot: "mira", Title: "Work is waiting for Mira Kim",
		Body: "What others give it does not start by itself. Choose whose work starts it in its settings.",
	}}, sent)
}

func TestGivenWorkService_ShowsAndKeepsWhoseWorkStartsTheBot(t *testing.T) {
	mira := &givenMira{}
	service := app.NewGivenWorkService(given(mira))

	shown, err := service.Setting(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, app.BotGivenWork{Setting: givenwork.Setting{Chosen: []givenwork.Chosen{}}}, shown, "off, by nobody, and no null for the page")
	require.NoError(t, service.Set(t.Context(), "mira", givenwork.Setting{On: true, Everybody: true}))
	shown, err = service.Setting(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, shown.On && shown.Everybody)
	assert.False(t, shown.Isolated, "the page says that nothing starts it all the same")

	mira.isolated = true
	shown, err = service.Setting(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, shown.Isolated)
}
