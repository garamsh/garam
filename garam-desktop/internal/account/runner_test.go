package account_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/presence"
)

// reporting sends r to a garam that answers the PC's report with status
// and body, and answers what it was sent.
func reporting(t *testing.T, r presence.Report, status int, body string) (string, presence.Answer, error) {
	t.Helper()
	return reportingTo(t, r, status, body, func() {})
}

// reportingTo is reporting that calls requested where garam says a
// request from outside waits.
func reportingTo(
	t *testing.T, r presence.Report, status int, body string, requested func(),
) (string, presence.Answer, error) {
	t.Helper()
	garam := newFake()
	sent := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/api/v1/me/runner" {
			garam.ServeHTTP(w, req)
			return
		}
		b, _ := io.ReadAll(req.Body)
		sent = req.Method + " " + string(b)
		w.Header().Set("Content-Type", asJSON)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	signIn(t, client, srv)
	answer, err := app.NewPresenceRunner(account.RegisteredBots{Client: client}, func() {}, requested).ReportRunner(t.Context(), r)
	return sent, answer, err
}

func TestReportRunner_TellsEachBotsStateAlone(t *testing.T) {
	sent, answer, err := reporting(t, presence.Report{
		Revision: 4, All: true,
		Changes: []presence.Entry{{GRN: "grn:acme/iam/bot/reg-1", State: presence.Working}},
	}, http.StatusOK, `{"revision":4,"refused":["grn:acme/iam/bot/reg-1"],"errands":false}`)

	require.NoError(t, err)
	assert.JSONEq(t, `{"revision":4,"all":true,"changes":[{"bot":"grn:acme/iam/bot/reg-1","status":"working"}]}`,
		sent[len("PUT "):])
	assert.Equal(t, presence.Answer{Revision: 4, Refused: []string{"grn:acme/iam/bot/reg-1"}}, answer)
}

func TestReportRunner_TellsWhereAnErrandWaits(t *testing.T) {
	for _, waits := range []bool{true, false} {
		told := 0
		runner := app.NewPresenceRunner(answering{account.RunnerAnswer{Errands: waits}}, func() { told++ }, func() {})
		_, err := runner.ReportRunner(t.Context(), presence.Report{})
		require.NoError(t, err)
		assert.Equal(t, waits, told == 1)
	}
}

func TestReportRunner_TellsWhereARequestFromOutsideWaits(t *testing.T) {
	for _, waits := range []bool{true, false} {
		told := 0
		runner := app.NewPresenceRunner(answering{account.RunnerAnswer{Webhooks: waits}}, func() {}, func() { told++ })
		_, err := runner.ReportRunner(t.Context(), presence.Report{})
		require.NoError(t, err)
		assert.Equal(t, waits, told == 1)
	}
}

// answering is a garam that answers every report alike.
type answering struct{ answer account.RunnerAnswer }

func (a answering) ReportRunner(context.Context, account.RunnerReport) (account.RunnerAnswer, error) {
	return a.answer, nil
}

func TestReportRunner_ReadsWhetherRequestsFromOutsideWait(t *testing.T) {
	for body, waits := range map[string]bool{
		`{"revision":4,"refused":[],"errands":false,"webhooks":true}`: true,
		`{"revision":4,"refused":[],"errands":false}`:                 false,
	} {
		told := 0
		_, _, err := reportingTo(t, presence.Report{}, http.StatusOK, body, func() { told++ })
		require.NoError(t, err)
		assert.Equal(t, waits, told == 1, body)
	}
}

func TestReportRunner_AHeartbeatNamesNoBotAndAQuittingPCNamesNone(t *testing.T) {
	answered := `{"revision":4,"refused":[],"errands":false}`

	heartbeat, _, err := reporting(t, presence.Report{Revision: 4}, http.StatusOK, answered)
	require.NoError(t, err)
	assert.Equal(t, `PUT {"revision":4}`, heartbeat)

	quit, _, err := reporting(t, presence.Report{Revision: 4, All: true}, http.StatusOK, answered)
	require.NoError(t, err)
	assert.JSONEq(t, `{"revision":4,"all":true,"changes":[]}`, quit[len("PUT "):])
}

func TestReportRunner_AGaramWithoutTheRouteIsUnservedAndARefusalIsNot(t *testing.T) {
	_, _, err := reporting(t, presence.Report{}, http.StatusNotFound, "")
	assert.ErrorIs(t, err, presence.ErrUnserved)

	_, _, err = reporting(t, presence.Report{}, http.StatusServiceUnavailable, "")
	require.Error(t, err)
	assert.NotErrorIs(t, err, presence.ErrUnserved)
}

// oneBusyBot is a daemon, a roster and a hub of one bot with a task in
// hand.
type oneBusyBot struct{ summary string }

func (o oneBusyBot) Bots(context.Context) ([]place.Bot, error) {
	bot := place.Bot{Name: "seat", Available: &place.Availability{Status: "True"}}
	bot.Activity.Current = &v1alpha1.CurrentTask{Summary: o.summary}
	return []place.Bot{bot}, nil
}

func (oneBusyBot) Members(context.Context) ([]presence.Member, error) {
	return []presence.Member{{Name: "seat", GRN: "grn:acme/iam/bot/reg-1", Registered: true}}, nil
}

func (oneBusyBot) InHand(context.Context, string) (presence.Task, error) {
	return presence.Task{}, nil
}

func TestPresence_TheDaemonsSummaryIsSentNowhere(t *testing.T) {
	garam := newFake()
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		sent = append(sent, req.URL.String()+" "+string(b))
		if req.URL.Path != "/api/v1/me/runner" {
			req.Body = io.NopCloser(strings.NewReader(string(b)))
			garam.ServeHTTP(w, req)
			return
		}
		w.Header().Set("Content-Type", asJSON)
		_, _ = io.WriteString(w, `{"revision":1,"refused":[],"errands":false}`)
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	signIn(t, client, srv)
	bot := oneBusyBot{summary: "a private first line"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	service := presence.NewService(bot, bot, bot, app.NewPresenceRunner(account.RegisteredBots{Client: client}, func() {}, func() {}), nil,
		func(context.Context, time.Duration) error { cancel(); return context.Canceled }, time.Now)

	service.Run(ctx, func(err error) { t.Error(err) })
	require.NoError(t, service.Quit(t.Context()))

	assert.Contains(t, strings.Join(sent, "\n"), `"status":"working"`)
	assert.NotContains(t, strings.Join(sent, "\n"), "private")
}
