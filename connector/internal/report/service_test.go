package report_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/connector/internal/report"
)

const record = "grn:cluster:one"

type place struct {
	view report.View
	err  error
}

func (p *place) View(context.Context) (report.View, error) {
	return p.view, p.err
}

func (*place) Await(context.Context, string, time.Duration) error {
	return nil
}

type garam struct {
	answers []error
	sent    []report.Report
}

func (g *garam) Report(_ context.Context, _ string, encoded []byte) error {
	var got report.Report
	if err := json.Unmarshal(encoded, &got); err != nil {
		return err
	}
	g.sent = append(g.sent, got)
	if len(g.answers) == 0 {
		return nil
	}
	answer := g.answers[0]
	g.answers = g.answers[1:]
	return answer
}

type held struct {
	count       uint64
	invalidated int
}

func (h *held) Registration() (identity.Record, uint64, bool) {
	return identity.Record{GRN: record}, h.count, true
}

func (*held) Token(context.Context) (string, error) { return "token", nil }

func (h *held) Invalidate(string) { h.invalidated++ }

type declarations report.Declared

func (d declarations) Declared() report.Declared { return report.Declared(d) }

type rig struct {
	place   *place
	garam   *garam
	held    *held
	now     time.Time
	service report.Service
}

func newRig(declared report.Declarations, objects ...report.Object) *rig {
	r := &rig{
		place: &place{view: report.View{
			Namespace: "default", Cursor: "1", Objects: objects}},
		garam: &garam{}, held: &held{},
		now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	r.service = report.NewService(report.Config{
		Daemon: r.place, Garam: r.garam, Identity: r.held,
		Declarations: declared, Version: "1.2.3",
		Log: slog.New(slog.DiscardHandler),
		Now: func() time.Time { return r.now },
	})
	return r
}

// sync moves the clock by passed, syncs, and answers how many reports
// were sent in all.
func (r *rig) sync(t *testing.T, passed time.Duration) int {
	t.Helper()
	r.now = r.now.Add(passed)
	_, err := r.service.Sync(context.Background())
	require.NoError(t, err)
	return len(r.garam.sent)
}

func bot(name, binding string, marker report.Marker) report.Object {
	return report.Object{Kind: "Bot", Name: name, Generation: 1,
		Binding: binding, Marker: marker,
		Spec: json.RawMessage(`{}`),
		Status: json.RawMessage(`{"conditions":[{"type":"Available",` +
			`"status":"True","reason":"Available"}]}`)}
}

func TestSync_SendsOnAChangeAndWithinTheContactInterval(t *testing.T) {
	r := newRig(nil)

	assert.Equal(t, 1, r.sync(t, 0))
	assert.Equal(t, 1, r.sync(t, 5*time.Second))
	assert.Equal(t, 2, r.sync(t, 45*time.Second))

	r.place.view.Objects = []report.Object{bot("a", "cluster", report.Marker{})}
	assert.Equal(t, 3, r.sync(t, time.Second))

	r.held.count++
	assert.Equal(t, 4, r.sync(t, time.Second))
}

func TestSync_ReportsOwnObjectsAndOutcomes(t *testing.T) {
	declared := declarations{Record: record,
		Outcomes: []report.Outcome{{ID: "d1", Generation: 2,
			Outcome: "applied", Message: strings.Repeat("é", 1100)}},
		Orphaned: []string{"d2"}}
	r := newRig(declared,
		bot("kept", "garam", report.Marker{Record: record, ID: "d1"}),
		bot("orphan", "garam", report.Marker{Record: record, ID: "d2"}),
		bot("local", "cluster", report.Marker{}),
		bot("theirs", "garam", report.Marker{Record: "other", ID: "d3"}),
		bot("foreign", "someone", report.Marker{}))

	r.sync(t, 0)

	got := r.garam.sent[0]
	require.Len(t, got.Objects, 3)
	assert.Equal(t, []string{"kept", "local", "orphan"}, []string{
		got.Objects[0].Name, got.Objects[1].Name, got.Objects[2].Name})
	assert.False(t, *got.Objects[0].Orphaned)
	assert.Empty(t, got.Objects[0].Spec)
	assert.Equal(t, "cluster", got.Objects[1].Owner)
	assert.Nil(t, got.Objects[1].Orphaned)
	assert.True(t, *got.Objects[2].Orphaned)
	require.Len(t, got.Declarations, 1)
	assert.Len(t, []rune(got.Declarations[0].Message), 1024)
}

func TestSync_LeavesOutAnotherRecordsOutcomes(t *testing.T) {
	r := newRig(declarations{Record: "other",
		Outcomes: []report.Outcome{{ID: "d1"}}})

	r.sync(t, 0)

	assert.Empty(t, r.garam.sent[0].Declarations)
}

func TestSync_ReportsASilentDaemonsBotsAsNotAvailable(t *testing.T) {
	r := newRig(nil, bot("a", "cluster", report.Marker{}))
	r.sync(t, 0)
	r.place.err = errors.New("refused")

	assert.Equal(t, 2, r.sync(t, 5*time.Second))

	assert.JSONEq(t, `{"conditions":[{"type":"Available","status":"False",`+
		`"reason":"NotReady","message":"garam-bot daemon does not answer",`+
		`"lastTransitionTime":"2026-01-01T00:00:05Z"}]}`,
		string(r.garam.sent[1].Objects[0].Status))
	// It stays the same report, and is repeated only when due.
	assert.Equal(t, 2, r.sync(t, 5*time.Second))
	assert.Equal(t, 3, r.sync(t, 45*time.Second))
}

func TestSync_SendsNothingBeforeTheDaemonAnswers(t *testing.T) {
	r := newRig(nil)
	r.place.err = errors.New("refused")

	assert.Zero(t, r.sync(t, 0))
}

func TestSync_SendsTheDegradedFormOver4MiB(t *testing.T) {
	big := bot("big", "cluster", report.Marker{})
	big.Spec = json.RawMessage(`"` + strings.Repeat("a", 4<<20) + `"`)
	r := newRig(nil, big)

	r.sync(t, 0)

	assert.Empty(t, r.garam.sent[0].Objects)
	assert.Equal(t, 1, r.garam.sent[0].ObjectsOmitted)
}

func TestSync_RepeatsOnceOnARefusedToken(t *testing.T) {
	r := newRig(nil)
	r.garam.answers = []error{identity.ErrUnauthorized}

	assert.Equal(t, 2, r.sync(t, 0))
	assert.Equal(t, 1, r.held.invalidated)
}

func TestSync_SendsAgainAReportGaramDidNotTake(t *testing.T) {
	r := newRig(nil)
	r.garam.answers = []error{identity.ErrUnanswered}
	_, err := r.service.Sync(context.Background())
	require.ErrorIs(t, err, identity.ErrUnanswered)

	assert.Equal(t, 2, r.sync(t, time.Second))
}
