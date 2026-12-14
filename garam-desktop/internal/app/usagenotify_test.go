package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/lib/errorx"
)

// usageOrgs is an organization.Service over what a test sets: the
// joined organizations, a role and a read of usage for each, where the
// read for the pass in hand is reads[next].
type usageOrgs struct {
	organization.Service
	joined    []organization.Joined
	roles     map[string]string
	roleErr   map[string]error
	roleReads int
	reads     []map[string]usageRead
	next      int
}

type usageRead struct {
	notices []organization.UsageNotice
	err     error
}

func (u *usageOrgs) Overview(context.Context) (organization.Overview, error) {
	return organization.Overview{Joined: u.joined}, nil
}

func (u *usageOrgs) Role(_ context.Context, id string) (string, error) {
	u.roleReads++
	return u.roles[id], u.roleErr[id]
}

func (u *usageOrgs) BotUsage(_ context.Context, id string) (organization.BotUsage, error) {
	read := u.reads[u.next][id]
	return organization.BotUsage{Notices: read.notices}, read.err
}

// toldStore keeps the moments in memory.
type toldStore map[string]time.Time

func (s toldStore) Told(_ context.Context, id string) (time.Time, bool, error) {
	at, ok := s[id]
	return at, ok, nil
}

func (s toldStore) SetTold(_ context.Context, id string, at time.Time) error {
	s[id] = at
	return nil
}

// usageRun runs a UsageNotifier over the reads, one for each pass, and
// answers what it sent and what it reported.
func usageRun(t *testing.T, orgs *usageOrgs, told app.UsageTold, send func(app.Notification) error) (sent []app.Notification, failed []error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if send == nil {
		send = func(n app.Notification) error { sent = append(sent, n); return nil }
	}
	sleep := func(context.Context, time.Duration) error {
		orgs.next++
		if orgs.next == len(orgs.reads) {
			cancel()
		}
		return ctx.Err()
	}
	app.NewUsageNotifier(orgs, told, send, sleep, nil).Run(ctx, func(err error) { failed = append(failed, err) })
	return sent, failed
}

func stop(at time.Time) []organization.UsageNotice {
	return []organization.UsageNotice{{Kind: "warning", At: at.Add(-time.Hour)}, {Kind: "stopped", At: at}}
}

var stoppedAt = time.Now().UTC().Add(time.Hour).Truncate(time.Second)

func TestUsageNotifier_TellsAnAdministratorOfEachNewStopOnce(t *testing.T) {
	old := []organization.UsageNotice{{Kind: "stopped", At: stoppedAt.Add(-48 * time.Hour)}}
	orgs := &usageOrgs{
		joined: []organization.Joined{{ID: "acme", Name: "Acme"}, {ID: "beta", Name: "Beta"}, {ID: "gamma", Name: "Gamma"}},
		roles:  map[string]string{"acme": "admin", "beta": "member", "gamma": "owner"},
		reads: []map[string]usageRead{
			{"acme": {}, "gamma": {notices: old}},
			{"acme": {notices: stop(stoppedAt)}, "beta": {notices: stop(stoppedAt)}, "gamma": {notices: old}},
			{"acme": {notices: stop(stoppedAt)}, "gamma": {notices: old}},
		},
	}

	sent, failed := usageRun(t, orgs, toldStore{}, nil)

	assert.Empty(t, failed)
	require.Len(t, sent, 1)
	assert.Equal(t, "Acme bots stopped", sent[0].Title)
	assert.Equal(t, "The month's run time on the default bot cluster is used up. Ask your operator to raise the limit.", sent[0].Body)
}

func TestUsageNotifier_TellsAStopThatCameWhileTheAppWasClosed(t *testing.T) {
	orgs := &usageOrgs{
		joined: []organization.Joined{{ID: "acme", Name: "Acme"}},
		roles:  map[string]string{"acme": "owner"},
		reads:  []map[string]usageRead{{"acme": {notices: stop(stoppedAt)}}},
	}
	told := toldStore{"acme": stoppedAt.Add(-24 * time.Hour)}

	sent, _ := usageRun(t, orgs, told, nil)

	assert.Len(t, sent, 1)
	assert.Equal(t, stoppedAt, told["acme"])
}

func TestUsageNotifier_OneFailingOrganizationDoesNotSilenceTheOthers(t *testing.T) {
	down := errors.New("down")
	orgs := &usageOrgs{
		joined:  []organization.Joined{{ID: "bad", Name: "Bad"}, {ID: "broken", Name: "Broken"}, {ID: "acme", Name: "Acme"}},
		roles:   map[string]string{"bad": "admin", "broken": "admin", "acme": "admin"},
		roleErr: map[string]error{"broken": down},
		reads: []map[string]usageRead{
			{"bad": {err: down}, "acme": {}},
			{"bad": {err: down}, "acme": {notices: stop(stoppedAt)}},
		},
	}

	sent, failed := usageRun(t, orgs, toldStore{}, nil)

	require.Len(t, sent, 1)
	assert.Equal(t, "Acme bots stopped", sent[0].Title)
	assert.Len(t, failed, 4) // two organizations read twice
}

func TestUsageNotifier_UnmeteredDeploymentIsNothingToTell(t *testing.T) {
	orgs := &usageOrgs{
		joined: []organization.Joined{{ID: "acme", Name: "Acme"}},
		roles:  map[string]string{"acme": "owner"},
		reads: []map[string]usageRead{
			{"acme": {err: errorx.New(errorx.KindUnavailable, "bot usage is not configured")}},
			{"acme": {err: errorx.New(errorx.KindUnavailable, "bot usage is not configured")}},
		},
	}

	sent, failed := usageRun(t, orgs, toldStore{}, nil)

	assert.Empty(t, sent)
	assert.Empty(t, failed)
}

func TestUsageNotifier_KeepsARoleBetweenReads(t *testing.T) {
	orgs := &usageOrgs{
		joined: []organization.Joined{{ID: "acme", Name: "Acme"}},
		roles:  map[string]string{"acme": "admin"},
		reads:  []map[string]usageRead{{"acme": {}}, {"acme": {}}, {"acme": {}}},
	}

	usageRun(t, orgs, toldStore{}, nil)

	assert.Equal(t, 1, orgs.roleReads)
}

func TestUsageNotifier_ReportsAFailedSendAndTellsItAgain(t *testing.T) {
	orgs := &usageOrgs{
		joined: []organization.Joined{{ID: "acme", Name: "Acme"}},
		roles:  map[string]string{"acme": "admin"},
		reads: []map[string]usageRead{
			{"acme": {}}, {"acme": {notices: stop(stoppedAt)}}, {"acme": {notices: stop(stoppedAt)}},
		},
	}
	calls := 0
	send := func(app.Notification) error {
		calls++
		if calls == 1 {
			return errors.New("no bus")
		}
		return nil
	}

	_, failed := usageRun(t, orgs, toldStore{}, send)

	assert.Equal(t, 2, calls)
	assert.Len(t, failed, 1)
}

func TestUsageNotifier_ReportsAFailedOverview(t *testing.T) {
	orgs := &failingOrgs{}
	var failed []error
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sleep := func(context.Context, time.Duration) error { cancel(); return ctx.Err() }
	app.NewUsageNotifier(orgs, toldStore{}, func(app.Notification) error { return nil }, sleep, nil).
		Run(ctx, func(err error) { failed = append(failed, err) })
	assert.Len(t, failed, 1)
}

type failingOrgs struct{ organization.Service }

func (failingOrgs) Overview(context.Context) (organization.Overview, error) {
	return organization.Overview{}, errors.New("down")
}

func TestUsageNotifier_WordsAStopInKorean(t *testing.T) {
	orgs := &usageOrgs{
		joined: []organization.Joined{{ID: "acme", Name: "Acme"}},
		roles:  map[string]string{"acme": "admin"},
		reads:  []map[string]usageRead{{"acme": {notices: stop(stoppedAt)}}},
	}
	speech := app.NewSpeech(func(context.Context) (account.Language, error) { return "ko", nil }, "en_US.UTF-8")
	var sent []app.Notification
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sleep := func(context.Context, time.Duration) error { cancel(); return ctx.Err() }
	told := toldStore{"acme": stoppedAt.Add(-time.Hour)}

	app.NewUsageNotifier(orgs, told, func(n app.Notification) error { sent = append(sent, n); return nil }, sleep, speech).
		Run(ctx, func(err error) { t.Error(err) })

	require.Len(t, sent, 1)
	assert.Equal(t, "Acme 봇 중지됨", sent[0].Title)
	assert.Contains(t, sent[0].Body, "운영자에게 요청하세요")
}

func TestUsageNotifier_TellsEachStopOfABotsWorkspaceForItsEgressOnce(t *testing.T) {
	first := organization.UsageNotice{Kind: "egress-limit", At: stoppedAt, Bot: "rev"}
	second := organization.UsageNotice{Kind: "egress-limit", At: stoppedAt.Add(time.Minute), Bot: "mira"}
	orgs := &usageOrgs{
		joined: []organization.Joined{{ID: "acme", Name: "Acme"}, {ID: "beta", Name: "Beta"}},
		roles:  map[string]string{"acme": "owner", "beta": "member"},
		reads: []map[string]usageRead{
			{"acme": {notices: []organization.UsageNotice{first}}, "beta": {notices: []organization.UsageNotice{first}}},
			{"acme": {notices: []organization.UsageNotice{first, second}}},
			{"acme": {notices: []organization.UsageNotice{first, second}}},
		},
	}
	told := toldStore{"acme": stoppedAt.Add(-time.Hour), "beta": stoppedAt.Add(-time.Hour)}

	sent, failed := usageRun(t, orgs, told, nil)

	assert.Empty(t, failed)
	require.Len(t, sent, 2, "each stop once, the first one too though it came while the app was closed, and none to a member")
	assert.Equal(t, "rev's workspace stopped in Acme", sent[0].Title)
	assert.Contains(t, sent[0].Body, "network use")
	assert.Equal(t, "mira's workspace stopped in Acme", sent[1].Title)
	assert.NotEqual(t, sent[0].ID, sent[1].ID)
	assert.Equal(t, second.At, told["acme"])
}

func TestUsageNotifier_WordsAStopForEgressInKorean(t *testing.T) {
	orgs := &usageOrgs{
		joined: []organization.Joined{{ID: "acme", Name: "Acme"}},
		roles:  map[string]string{"acme": "admin"},
		reads: []map[string]usageRead{{"acme": {notices: []organization.UsageNotice{
			{Kind: "egress-limit", At: stoppedAt, Bot: "rev"},
		}}}},
	}
	speech := app.NewSpeech(func(context.Context) (account.Language, error) { return "ko", nil }, "en_US.UTF-8")
	var sent []app.Notification
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sleep := func(context.Context, time.Duration) error { cancel(); return ctx.Err() }
	told := toldStore{"acme": stoppedAt.Add(-time.Hour)}

	app.NewUsageNotifier(orgs, told, func(n app.Notification) error { sent = append(sent, n); return nil }, sleep, speech).
		Run(ctx, func(err error) { t.Error(err) })

	require.Len(t, sent, 1)
	assert.Equal(t, "Acme의 rev 작업 공간 중지됨", sent[0].Title)
	assert.Contains(t, sent[0].Body, "네트워크 사용량")
}

func TestUsageNotifier_TellsEachRefusalPastThePlansCapOnceAndInKorean(t *testing.T) {
	refused := organization.UsageNotice{Kind: "concurrent-bot-cap", At: stoppedAt, Bot: "rev"}
	orgs := &usageOrgs{
		joined: []organization.Joined{{ID: "acme", Name: "Acme"}},
		roles:  map[string]string{"acme": "admin"},
		reads: []map[string]usageRead{
			{"acme": {notices: []organization.UsageNotice{refused}}},
			{"acme": {notices: []organization.UsageNotice{refused}}},
		},
	}
	told := toldStore{"acme": stoppedAt.Add(-time.Hour)}

	sent, failed := usageRun(t, orgs, told, nil)

	assert.Empty(t, failed)
	require.Len(t, sent, 1, "one refusal is told once")
	assert.Equal(t, "rev refused in Acme", sent[0].Title)
	assert.Contains(t, sent[0].Body, "no more concurrent bots")
	assert.Contains(t, sent[0].ID, "concurrent-bot-cap")
	title, body := app.ConcurrentBotCapWords(app.Korean, "Acme", "rev")
	assert.Equal(t, "Acme의 rev 실행 거부됨", title)
	assert.Contains(t, body, "동시 실행 봇 수")
}

func TestUsageNotifier_TellsEachStopForAFullDiskOnceAndInKorean(t *testing.T) {
	full := organization.UsageNotice{Kind: "disk-full", At: stoppedAt, Bot: "rev"}
	orgs := &usageOrgs{
		joined: []organization.Joined{{ID: "acme", Name: "Acme"}},
		roles:  map[string]string{"acme": "owner"},
		reads: []map[string]usageRead{
			{"acme": {notices: []organization.UsageNotice{full}}},
			{"acme": {notices: []organization.UsageNotice{full}}},
		},
	}
	told := toldStore{"acme": stoppedAt.Add(-time.Hour)}

	sent, failed := usageRun(t, orgs, told, nil)

	assert.Empty(t, failed)
	require.Len(t, sent, 1, "one stop is told once")
	assert.Equal(t, "rev's workspace stopped in Acme", sent[0].Title)
	assert.Contains(t, sent[0].Body, "filled the disk")
	assert.Contains(t, sent[0].ID, "disk-full")
	title, body := app.DiskFullWords(app.Korean, "Acme", "rev")
	assert.Equal(t, "Acme의 rev 작업 공간 중지됨", title)
	assert.Contains(t, body, "디스크")
}
