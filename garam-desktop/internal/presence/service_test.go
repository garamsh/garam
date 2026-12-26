package presence_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/presence"
)

// pc is the parts of the Service, and a clock its sleep moves.
type pc struct {
	at      time.Time
	bots    []place.Bot
	silent  bool
	members []presence.Member
	tasks   map[string]presence.Task
	// sent is every report, and held the revision garam holds.
	sent     []presence.Report
	held     int64
	answer   error
	service  presence.Service
	failures []string
	// presented is the time of each report of the registered bots one by
	// one, and refused the bots garam refuses of each report.
	presented []time.Duration
	refused   []string
	bounded   []bool
}

func (p *pc) Present(context.Context) error {
	p.presented = append(p.presented, p.at.Sub(time.Unix(1000, 0)))
	return nil
}

func (p *pc) Bots(context.Context) ([]place.Bot, error) {
	if p.silent {
		return nil, errors.New("no daemon")
	}
	return p.bots, nil
}

func (p *pc) Members(ctx context.Context) ([]presence.Member, error) {
	p.bound(ctx)
	return p.members, nil
}

// bound notes whether a call to garam has a time limit.
func (p *pc) bound(ctx context.Context) {
	_, ok := ctx.Deadline()
	p.bounded = append(p.bounded, ok)
}

func (p *pc) InHand(_ context.Context, bot string) (presence.Task, error) { return p.tasks[bot], nil }

func (p *pc) ReportRunner(ctx context.Context, r presence.Report) (presence.Answer, error) {
	p.bound(ctx)
	p.sent = append(p.sent, r)
	if p.answer != nil {
		return presence.Answer{}, p.answer
	}
	if r.All || (len(r.Changes) > 0 && r.Revision == p.held+1) {
		p.held = r.Revision
	}
	var refused []string
	for _, c := range r.Changes {
		if slices.Contains(p.refused, c.GRN) {
			refused = append(refused, c.GRN)
		}
	}
	return presence.Answer{Revision: p.held, Refused: refused}, nil
}

// run runs the Service for d of the clock, calling each of changes
// once its time has come.
func (p *pc) run(t *testing.T, d time.Duration, changes map[time.Duration]func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	start, passed := p.at, time.Duration(0)
	sleep := func(_ context.Context, wait time.Duration) error {
		p.at = p.at.Add(wait)
		passed = p.at.Sub(start)
		if change, ok := changes[passed]; ok {
			change()
		}
		if passed >= d {
			cancel()
			return ctx.Err()
		}
		return nil
	}
	if p.service == nil {
		p.service = presence.NewService(p, p, p, p, p, func(ctx context.Context, wait time.Duration) error {
			return sleep(ctx, wait)
		}, func() time.Time { return p.at })
	}
	p.service.Run(ctx, func(err error) { p.failures = append(p.failures, err.Error()) })
}

const (
	org = "grn:acme/iam/bot/reg-1"
	own = "grn:root/iam/bot/mine"
)

// twoBots is a PC with a registered bot and a personal one, both idle.
func twoBots() *pc {
	a, b := ready(), ready()
	a.Name, b.Name = "seat", "mine"
	return &pc{
		at: time.Unix(1000, 0), bots: []place.Bot{a, b},
		members: []presence.Member{{Name: "seat", GRN: org, Registered: true}, {Name: "mine", GRN: own}},
		tasks:   map[string]presence.Task{},
	}
}

func entry(grn string, s presence.State) presence.Entry { return presence.Entry{GRN: grn, State: s} }

func TestService_SendsAllAtStartThenChangesAndAHeartbeat(t *testing.T) {
	p := twoBots()

	p.run(t, 36*time.Second, map[time.Duration]func(){
		4 * time.Second: func() { p.bots[0].Activity = busy().Activity },
	})

	assert.Equal(t, []presence.Report{
		{Revision: 1, All: true, Changes: []presence.Entry{entry(org, presence.Online), entry(own, presence.Online)}},
		{Revision: 2, Changes: []presence.Entry{entry(org, presence.Working)}},
		{Revision: 2},
	}, p.sent)
}

func TestService_TellsAnOrganizationNothingOfTheOwnersWork(t *testing.T) {
	p := twoBots()
	p.bots[0].Activity, p.bots[1].Activity = busy().Activity, busy().Activity
	p.tasks = map[string]presence.Task{"seat": {Owners: true}, "mine": {Owners: true}}

	p.run(t, time.Second, nil)

	require.Len(t, p.sent, 1)
	assert.Equal(t, []presence.Entry{entry(org, presence.Online), entry(own, presence.Working)}, p.sent[0].Changes)
}

func TestService_ASilentDaemonsBotsAreOfflineAfterFifteenSeconds(t *testing.T) {
	p := twoBots()

	p.run(t, 20*time.Second, map[time.Duration]func(){4 * time.Second: func() { p.silent = true }})

	require.Len(t, p.sent, 2)
	assert.Equal(t, []presence.Entry{entry(org, presence.Offline), entry(own, presence.Offline)}, p.sent[1].Changes)
}

func TestService_SaysNothingOfAPersonalBotThisPCDoesNotRun(t *testing.T) {
	p := twoBots()
	p.members = append(p.members, presence.Member{Name: "elsewhere", GRN: "grn:root/iam/bot/other"})

	p.run(t, time.Second, nil)

	require.Len(t, p.sent, 1)
	assert.Len(t, p.sent[0].Changes, 2)
}

func TestService_SendsAllAgainWhereGaramHoldsAnotherRevision(t *testing.T) {
	p := twoBots()

	p.run(t, 36*time.Second, map[time.Duration]func(){4 * time.Second: func() { p.held = 0 }})

	require.Len(t, p.sent, 3)
	assert.Equal(t, presence.Report{Revision: 1}, p.sent[1])
	assert.True(t, p.sent[2].All)
	assert.Len(t, p.sent[2].Changes, 2)
	assert.Equal(t, int64(1), p.held)
}

func TestService_SendsMoreThanAThousandBotsInFollowingRevisions(t *testing.T) {
	p := &pc{at: time.Unix(1000, 0), tasks: map[string]presence.Task{}}
	for i := range 1500 {
		name := fmt.Sprintf("b%04d", i)
		bot := ready()
		bot.Name = name
		p.bots = append(p.bots, bot)
		p.members = append(p.members, presence.Member{Name: name, GRN: "grn:root/iam/bot/" + name})
	}

	p.run(t, time.Second, nil)

	require.Len(t, p.sent, 2)
	assert.Equal(t, int64(1), p.sent[0].Revision)
	assert.True(t, p.sent[0].All)
	assert.Len(t, p.sent[0].Changes, 1000)
	assert.Equal(t, int64(2), p.sent[1].Revision)
	assert.False(t, p.sent[1].All)
	assert.Len(t, p.sent[1].Changes, 500)
}

func TestService_AnUnservedGaramHearsOfEachRegisteredBotAtOnceAndEveryThirtySeconds(t *testing.T) {
	p := twoBots()
	p.answer = presence.ErrUnserved

	p.run(t, 61*time.Second, nil)

	require.Len(t, p.sent, 1)
	assert.Equal(t, []time.Duration{0, 30 * time.Second, time.Minute}, p.presented)
	assert.Empty(t, p.failures)

	p.answer = nil
	p.service.Again()
	p.run(t, time.Minute, nil)

	assert.Greater(t, len(p.sent), 1)
	assert.Len(t, p.presented, 3, "a garam that takes the PC's report hears no bot by itself")
}

func TestService_ARefusedBotIsSentAgainAfterEachListOfTheBots(t *testing.T) {
	p := twoBots()
	p.refused = []string{org}

	p.run(t, 61*time.Second, map[time.Duration]func(){40 * time.Second: func() { p.refused = nil }})

	var with []int64
	for _, r := range p.sent[1:] {
		if slices.Contains(r.Changes, entry(org, presence.Online)) {
			with = append(with, r.Revision)
		}
	}
	// At 30 seconds, refused, and at 60, taken; a heartbeat carries none.
	assert.Len(t, with, 2)
	assert.Len(t, p.failures, 1, "a refusal is told once")
}

func TestService_WaitsForGaramNoLongerThanALimit(t *testing.T) {
	p := twoBots()

	p.run(t, time.Second, nil)

	assert.Equal(t, []bool{true, true}, p.bounded, "the list of bots and the report")
}

func TestService_AFailedReportIsSentWholeAndToldOnce(t *testing.T) {
	p := twoBots()
	p.answer = errors.New("garam is out")

	p.run(t, 30*time.Second, nil)

	require.Len(t, p.sent, 3)
	assert.True(t, p.sent[2].All)
	assert.Equal(t, []string{"garam is out"}, p.failures)
}

func TestService_QuittingSaysThePCRunsNoBotAndNothingAfter(t *testing.T) {
	p := twoBots()
	p.run(t, time.Second, nil)

	require.NoError(t, p.service.Quit(t.Context()))
	p.run(t, time.Minute, nil)

	require.Len(t, p.sent, 2)
	assert.Equal(t, presence.Report{Revision: 2, All: true}, p.sent[1])
}
