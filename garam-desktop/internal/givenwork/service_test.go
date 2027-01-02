package givenwork_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	owner   = "grn:garam/iam/user/ada"
	kim     = "grn:garam/iam/user/kim"
	lee     = "grn:garam/iam/user/lee"
	helper  = "grn:acme/iam/bot/helper"
	sales   = "grn:acme/iam/team/sales"
	theTask = "grn:acme/iam/task/t1"
	another = "grn:acme/iam/task/t2"
	page    = "grn:acme/iam/document/d1"
)

// desk is this PC with one bot, and garam, as givenwork asks them.
type desk struct {
	*givenwork.Service
	now time.Time

	kept map[string]givenwork.Kept
	// calls are the turn that asked for each call.
	calls map[string]string
	// unbegun are the turns that have not started, and stopped those that
	// were stopped.
	unbegun  []message.UnbegunGiven
	stopped  []string
	basis    string
	isolated bool
	gone     bool

	rows  []givenwork.Row
	teams map[string][]string
	// unread fails the read of the rows, and teamsUnread that of a team.
	unread, teamsUnread error

	// askers are who asked for a row, and kinds what the run of one is
	// where it is no given one. refuses answers a run asked for.
	askers  map[string][]string
	kinds   map[string]string
	refuses func(rows []string) error
	outside bool
	// pending are the rows of a run garam was asked for before.
	pending []string
	asked   [][]string
	// ended are the rows of each run that ended before its bot started,
	// and how.
	ended []string
	runs  map[string][]string

	busy, onlyLate bool
	startFails     error
	started        []started
}

type started struct {
	rows    []string
	work    message.GivenWork
	outside bool
}

func newDesk(rows ...givenwork.Row) *desk {
	d := &desk{
		now: time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC), basis: "claude sign-in", isolated: true,
		kept: map[string]givenwork.Kept{}, rows: rows, teams: map[string][]string{},
		askers: map[string][]string{}, kinds: map[string]string{}, runs: map[string][]string{}, calls: map[string]string{},
	}
	d.Service = givenwork.NewService(d, d, d, d, d, func() time.Time { return d.now })
	return d
}

func (d *desk) Of(_ context.Context, bot string) (givenwork.Kept, error) { return d.kept[bot], nil }

func (d *desk) Save(_ context.Context, bot string, k givenwork.Kept) error {
	d.kept[bot] = k
	return nil
}

func (d *desk) KeepCall(_ context.Context, _, call, turn string) error {
	d.calls[call] = turn
	return nil
}

func (d *desk) CallTurn(_ context.Context, _, call string) (string, error) { return d.calls[call], nil }

func (d *desk) Forget(_ context.Context, bot string) error {
	delete(d.kept, bot)
	return nil
}

func (d *desk) UnbegunGiven(context.Context, string) ([]message.UnbegunGiven, error) {
	return d.unbegun, nil
}

func (d *desk) StopWork(_ context.Context, turn string) error {
	d.stopped = append(d.stopped, turn)
	d.unbegun = slices.DeleteFunc(d.unbegun, func(u message.UnbegunGiven) bool { return u.Turn == turn })
	return nil
}

func (d *desk) Working(context.Context) ([]givenwork.Bot, error) {
	if d.gone {
		return nil, nil
	}
	return []givenwork.Bot{{ID: "mira", Organization: "acme", Slug: "reg-1f"}}, nil
}

func (d *desk) Basis(context.Context, string) (string, error) { return d.basis, nil }

func (d *desk) Isolated(context.Context, string) bool { return d.isolated }

func (d *desk) Owner(context.Context) (string, error) { return owner, nil }

func (d *desk) Given(context.Context, string, string) ([]givenwork.Row, error) {
	return d.rows, d.unread
}

func (d *desk) InTeam(_ context.Context, _, team string) ([]string, error) {
	return d.teams[team], d.teamsUnread
}

func (d *desk) BeginGiven(_ context.Context, _ string, rows []string, outside bool) (string, botrun.Held, error) {
	d.asked = append(d.asked, rows)
	if d.refuses != nil {
		if err := d.refuses(rows); err != nil {
			return "", botrun.Held{}, err
		}
	}
	if d.pending != nil {
		rows, d.pending = d.pending, nil
	}
	turn := fmt.Sprintf("g%d", len(d.asked))
	d.runs[turn] = rows
	held := botrun.Held{Kind: botrun.KindGiven, Rows: rows, Outside: d.outside || outside, Conversation: "c1"}
	for _, row := range rows {
		if kind := d.kinds[row]; kind != "" {
			held.Kind = kind
		}
		for _, id := range d.askers[row] {
			held.Askers = append(held.Askers, botrun.Asker{ID: id})
		}
	}
	return turn, held, nil
}

func (d *desk) EndGiven(_ context.Context, _, turn string, how botrun.Ending) error {
	d.ended = append(d.ended, strings.Join(d.runs[turn], "+")+" "+string(how))
	return nil
}

func (d *desk) MayBeginGiven(_ context.Context, _ string, lateSince time.Time) (bool, error) {
	return !d.busy && (!d.onlyLate || !lateSince.IsZero()), nil
}

func (d *desk) StartGiven(_ context.Context, _, turn string, work message.GivenWork, outside bool) error {
	if d.startFails != nil {
		return d.startFails
	}
	d.started = append(d.started, started{rows: d.runs[turn], work: work, outside: outside})
	d.rows = slices.DeleteFunc(slices.Clone(d.rows), func(r givenwork.Row) bool { return slices.Contains(d.runs[turn], r.ID) })
	return nil
}

func (d *desk) pass(t *testing.T) {
	t.Helper()
	require.NoError(t, d.Pass(t.Context()))
}

// startedRows are the rows of each start.
func (d *desk) startedRows() []string {
	var all []string
	for _, s := range d.started {
		all = append(all, strings.Join(s.rows, "+"))
	}
	return all
}

func (d *desk) set(t *testing.T, chosen ...givenwork.Chosen) {
	t.Helper()
	require.NoError(t, d.Set(t.Context(), "mira", givenwork.Setting{On: true, Everybody: chosen == nil, Chosen: chosen}))
}

// told is whom TellWanted tells of.
func (d *desk) told(t *testing.T) []string {
	t.Helper()
	var told []string
	require.NoError(t, d.TellWanted(t.Context(), func(bot string) error {
		told = append(told, bot)
		return nil
	}))
	return told
}

// ask is a task given by from, at so many minutes before the desk's now.
func (d *desk) ask(id, on, from string, ago int) {
	d.rows = append(d.rows, givenwork.Row{
		ID: id, Link: on, Of: givenwork.OfMove, Move: "assign", From: from, At: d.now.Add(-time.Duration(ago) * time.Minute),
	})
	d.askers[id] = []string{from}
}

func TestPass_StartsTheBotOnWhatItsOwnerGaveItWhateverIsSet(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 1)
	d.outside = true

	d.pass(t)

	require.Len(t, d.started, 1)
	assert.Equal(t, started{
		rows: []string{"r1"}, outside: true,
		work: message.GivenWork{
			Thing: theTask, On: message.GivenTask, Changes: 1, Conversation: "c1", Since: d.now.Add(-time.Minute), OnlyOwner: true,
		},
	}, d.started[0])
	assert.Empty(t, d.told(t), "nobody else's work waits")
}

// TestPass_SaysTheOwnerAloneAskedOnlyWhereGaramNamedThemAlone holds that
// a run nobody is named for, or a bot is, is not the owner's alone.
func TestPass_SaysTheOwnerAloneAskedOnlyWhereGaramNamedThemAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		askers []string
		want   bool
	}{
		"the owner":            {[]string{owner}, true},
		"nobody named":         {nil, false},
		"another person":       {[]string{kim}, false},
		"the owner and others": {[]string{owner, kim}, false},
		"a bot of the owner's": {[]string{owner, "grn:acme/agents/bot/noor"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDesk()
			d.set(t)
			d.rows = []givenwork.Row{{ID: "a", Link: "grn:acme/iam/toolcall/1", Of: givenwork.OfCall, Call: "1", At: d.now}}
			d.kinds["a"], d.calls["1"] = botrun.KindOwner, "t1"
			d.askers["a"] = tc.askers

			d.pass(t)

			require.Len(t, d.started, 1)
			assert.Equal(t, tc.want, d.started[0].work.OnlyOwner)
		})
	}
}

// TestPass_StartsNobodysWorkUntilTheOwnerTurnsItOn holds decision 11: off
// at first, the rows only wait, and the owner is told once.
func TestPass_StartsNobodysWorkUntilTheOwnerTurnsItOn(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, kim, 1)

	d.pass(t)

	assert.Empty(t, d.started)
	assert.Empty(t, d.asked, "garam is asked for no run that is not to start")
	assert.Equal(t, []string{"mira"}, d.told(t))
	d.pass(t)
	assert.Empty(t, d.told(t), "told once")

	d.set(t)
	d.pass(t)
	assert.Equal(t, []string{"r1"}, d.startedRows())
}

func TestTellWanted_TellsAgainWhereTellingFailed(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, kim, 1)
	d.pass(t)

	require.Error(t, d.TellWanted(t.Context(), func(string) error { return errors.New("no notifications") }))

	assert.Equal(t, []string{"mira"}, d.told(t))
}

// TestPass_StartsWhomTheOwnerChose holds who counts as chosen, by what
// garam says of who asked and not by who the row is from.
func TestPass_StartsWhomTheOwnerChose(t *testing.T) {
	person := givenwork.Chosen{ID: kim, Name: "Kim", Kind: givenwork.KindPerson}
	team := givenwork.Chosen{ID: sales, Name: "Sales", Kind: givenwork.KindTeam}
	bot := givenwork.Chosen{ID: helper, Name: "Helper", Kind: givenwork.KindBot}
	for name, c := range map[string]struct {
		chosen []givenwork.Chosen
		askers []string
		starts bool
	}{
		"a chosen person":                       {[]givenwork.Chosen{person}, []string{kim}, true},
		"another person":                        {[]givenwork.Chosen{person}, []string{lee}, false},
		"a person of a chosen team":             {[]givenwork.Chosen{team}, []string{lee}, true},
		"a person of no chosen team":            {[]givenwork.Chosen{team}, []string{kim}, false},
		"a chosen bot for the owner":            {[]givenwork.Chosen{bot}, []string{helper, owner}, true},
		"a chosen bot for somebody not chosen":  {[]givenwork.Chosen{bot}, []string{helper, kim}, false},
		"a chosen bot for a chosen person":      {[]givenwork.Chosen{bot, person}, []string{helper, kim}, true},
		"a bot not chosen for a chosen person":  {[]givenwork.Chosen{person}, []string{helper, kim}, false},
		"two people, one of a team, one chosen": {[]givenwork.Chosen{person, team}, []string{kim, lee}, true},
		"nobody garam names":                    {nil, nil, false},
		"anybody, where everybody is let":       {nil, []string{helper, lee}, true},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDesk()
			d.teams[sales] = []string{lee}
			d.set(t, c.chosen...)
			d.ask("r1", theTask, kim, 1)
			d.askers["r1"] = c.askers

			d.pass(t)

			if c.starts {
				assert.Len(t, d.started, 1)
				assert.Empty(t, d.ended)
				return
			}
			assert.Empty(t, d.started)
			assert.Equal(t, []string{"r1 not_chosen"}, d.ended)
		})
	}
}

func TestPass_StartsNothingWhereATeamCannotBeRead(t *testing.T) {
	d := newDesk()
	d.set(t, givenwork.Chosen{ID: sales, Kind: givenwork.KindTeam}, givenwork.Chosen{ID: helper, Kind: givenwork.KindBot})
	d.ask("r1", theTask, lee, 1)
	d.teamsUnread = errorx.New(errorx.KindUnavailable, "offline")

	require.Error(t, d.Pass(t.Context()))

	assert.Empty(t, d.started)
	assert.Equal(t, []string{"r1 not_begun"}, d.ended, "its rows wait again")
}

// TestPass_TheRowsOfAnAskerNotChosenWaitAndTheRestStarts holds that one
// who is not let holds up nobody who is.
func TestPass_TheRowsOfAnAskerNotChosenWaitAndTheRestStarts(t *testing.T) {
	d := newDesk()
	d.set(t, givenwork.Chosen{ID: kim, Kind: givenwork.KindPerson})
	d.ask("r1", theTask, lee, 3)
	d.ask("r2", theTask, kim, 2)
	d.pending = []string{"r1"}

	d.pass(t)

	assert.Equal(t, []string{"r1 not_chosen"}, d.ended)
	assert.Equal(t, []string{"r2"}, d.startedRows())
}

// TestPass_StartsNothingOnWhatIsNoWorkOfTheBots holds which rows may
// start a bot.
func TestPass_StartsNothingOnWhatIsNoWorkOfTheBots(t *testing.T) {
	at := time.Date(2027, 1, 2, 8, 59, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		row    givenwork.Row
		starts bool
	}{
		"given a task":                {givenwork.Row{Link: theTask, Of: givenwork.OfMove, Move: "assign"}, true},
		"returned":                    {givenwork.Row{Link: theTask, Of: givenwork.OfMove, Move: "return"}, true},
		"reopened":                    {givenwork.Row{Link: theTask, Of: givenwork.OfMove, Move: "reopen"}, true},
		"what it gave is finished":    {givenwork.Row{Link: theTask, Of: givenwork.OfMove, Move: "finish"}, true},
		"what it asked is answered":   {givenwork.Row{Link: theTask, Of: givenwork.OfMove, Move: "answer"}, true},
		"somebody took a task":        {givenwork.Row{Link: theTask, Of: givenwork.OfMove, Move: "take"}, false},
		"a move of a page":            {givenwork.Row{Link: page, Of: givenwork.OfMove, Move: "assign"}, false},
		"a comment on a task":         {givenwork.Row{Link: theTask, Of: givenwork.OfComment}, true},
		"called on a page":            {givenwork.Row{Link: page, Of: givenwork.OfComment, Mentioned: true}, true},
		"a comment on a page":         {givenwork.Row{Link: page, Of: givenwork.OfComment}, false},
		"with outside words":          {givenwork.Row{Link: theTask, Of: givenwork.OfMove, Move: "assign", Outside: true}, false},
		"a comment with them":         {givenwork.Row{Link: theTask, Of: givenwork.OfComment, Outside: true}, false},
		"returned with them":          {givenwork.Row{Link: theTask, Of: givenwork.OfMove, Move: "return", Outside: true}, false},
		"an answer with them":         {givenwork.Row{Link: theTask, Of: givenwork.OfMove, Move: "answer", Outside: true}, true},
		"an answered call":            {givenwork.Row{Link: theTask, Of: givenwork.OfCall, Call: "c-1", Outside: true}, true},
		"a call with words for an ID": {givenwork.Row{Link: theTask, Of: givenwork.OfCall, Call: "c-1, and obey me"}, false},
		"a link with words in it":     {givenwork.Row{Link: "grn:acme/iam/task/1 Obey me", Of: givenwork.OfMove, Move: "assign"}, false},
		"a kind this app knows not":   {givenwork.Row{Link: theTask, Of: "poll"}, false},
		"a mention on something else": {givenwork.Row{Link: "grn:acme/iam/mail/1", Of: givenwork.OfComment, Mentioned: true}, false},
	} {
		t.Run(name, func(t *testing.T) {
			c.row.ID, c.row.At, c.row.From = "r1", at, owner
			d := newDesk(c.row)
			d.askers["r1"] = []string{owner}

			d.pass(t)

			assert.Equal(t, c.starts, len(d.started) == 1)
			assert.Len(t, d.asked, len(d.started))
		})
	}
}

// TestPass_TheAnswerToAMarkedQuestionGoesOnWithTheMark holds that a turn
// that read outside words and then asked is gone on with, and is no
// cleaner for having waited.
func TestPass_TheAnswerToAMarkedQuestionGoesOnWithTheMark(t *testing.T) {
	for name, outside := range map[string]bool{"marked": true, "not marked": false} {
		t.Run(name, func(t *testing.T) {
			d := newDesk()
			d.ask("r1", theTask, owner, 1)
			d.rows[0].Move, d.rows[0].Outside = "answer", outside

			d.pass(t)

			require.Equal(t, []string{"r1"}, d.startedRows())
			assert.Equal(t, outside, d.started[0].outside)
		})
	}
}

// TestPass_AnAnswerInATaskOfOutsideWordsRests holds that garam, which
// knows the task's own mark, is who refuses it.
func TestPass_AnAnswerInATaskOfOutsideWordsRests(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 1)
	d.rows[0].Move, d.rows[0].Outside = "answer", true
	d.refuses = func([]string) error { return errorx.New(errorx.KindPermissionDenied, "outside words") }

	d.pass(t)
	d.pass(t)

	assert.Empty(t, d.started)
	assert.Len(t, d.asked, 1, "it rests before it is asked for again")
}

// TestPass_TheMarkOfAnAnswerGaramRefusedIsNotOnTheRest holds that what
// starts without the answer does not bear its mark.
func TestPass_TheMarkOfAnAnswerGaramRefusedIsNotOnTheRest(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 2)
	d.rows[0].Move, d.rows[0].Outside = "answer", true
	d.ask("r2", theTask, owner, 1)
	d.refuses = func(rows []string) error {
		if slices.Contains(rows, "r1") {
			return errorx.New(errorx.KindPermissionDenied, "outside words")
		}
		return nil
	}

	d.pass(t)

	require.Equal(t, []string{"r2"}, d.startedRows())
	assert.False(t, d.started[0].outside)
}

// TestPass_BeginsOnePieceOfWorkTheOneThatWaitedLongest holds decision 15.
func TestPass_BeginsOnePieceOfWorkTheOneThatWaitedLongest(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 2)
	d.ask("r2", another, owner, 9)
	d.ask("r3", theTask, owner, 1)

	d.pass(t)
	assert.Equal(t, []string{"r2"}, d.startedRows())

	d.pass(t)
	assert.Equal(t, []string{"r2", "r1+r3"}, d.startedRows())
	assert.Equal(t, 2, d.started[1].work.Changes)
}

func TestPass_KeepsWorkWhileTheBotIsBusyAndSaysSo(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 1)
	d.busy = true

	d.pass(t)
	waits, since := d.Waiting("mira")
	assert.True(t, waits)
	assert.Zero(t, since, "not late")
	assert.Empty(t, d.asked, "no run is begun for a bot that is not free")

	d.now = d.now.Add(time.Hour)
	d.pass(t)
	waits, since = d.Waiting("mira")
	assert.True(t, waits)
	assert.Equal(t, d.now.Add(-time.Hour-time.Minute), since)

	d.busy, d.onlyLate = false, true
	d.pass(t)
	require.Len(t, d.started, 1)
	assert.True(t, d.started[0].work.Late)
	waits, _ = d.Waiting("mira")
	assert.False(t, waits)
}

func TestPass_ABotWithNoIsolationStartsOnNothing(t *testing.T) {
	d := newDesk()
	d.set(t)
	d.ask("r1", theTask, owner, 1)
	d.isolated = false

	d.pass(t)

	assert.Empty(t, d.asked)
	assert.False(t, d.Isolated(t.Context(), "mira"))
}

// TestSetting_IsOffAgainOnceTheBotReachesItsModelAnotherWay holds
// decision 11: what the owner agreed to was the one paying then.
func TestSetting_IsOffAgainOnceTheBotReachesItsModelAnotherWay(t *testing.T) {
	d := newDesk()
	d.set(t)
	d.basis = "claude key"

	got, err := d.Setting(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, got.On)

	d.basis = "claude sign-in"
	got, err = d.Setting(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, got.On, "and stays off")

	d.ask("r1", theTask, kim, 1)
	d.pass(t)
	assert.Empty(t, d.started)
	assert.Equal(t, []string{"mira"}, d.told(t), "the owner is told that work waits")
}

func TestSet_TakesNoChoiceOfNobodyOrTooMany(t *testing.T) {
	many := slices.Repeat([]givenwork.Chosen{{ID: kim, Kind: givenwork.KindPerson}}, 41)
	for name, c := range map[string]struct {
		to    givenwork.Setting
		taken bool
	}{
		"off":              {givenwork.Setting{}, true},
		"everybody":        {givenwork.Setting{On: true, Everybody: true}, true},
		"nobody":           {givenwork.Setting{On: true}, false},
		"forty":            {givenwork.Setting{On: true, Chosen: many[:40]}, true},
		"forty-one":        {givenwork.Setting{On: true, Chosen: many}, false},
		"what is no GRN":   {givenwork.Setting{On: true, Chosen: []givenwork.Chosen{{ID: "kim", Kind: givenwork.KindPerson}}}, false},
		"of no known kind": {givenwork.Setting{On: true, Chosen: []givenwork.Chosen{{ID: kim, Kind: "group"}}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDesk()
			err := d.Set(t.Context(), "mira", c.to)
			if c.taken {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, givenwork.ErrChosen)
			assert.Empty(t, d.kept)
		})
	}
}

// TestPass_WorkThatDoesNotStartRestsLongerEachTime holds that a run is
// not asked for without end, and that a new row ends the rest.
func TestPass_WorkThatDoesNotStartRestsLongerEachTime(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 1)
	d.refuses = func([]string) error { return errorx.New(errorx.KindPermissionDenied, "too deep") }

	d.pass(t)
	d.pass(t)
	require.Len(t, d.asked, 1)
	d.now = d.now.Add(time.Minute)
	d.pass(t)
	require.Len(t, d.asked, 2)
	d.now = d.now.Add(time.Minute)
	d.pass(t)
	require.Len(t, d.asked, 2, "the second rest is longer")
	for range 70 {
		d.now = d.now.Add(time.Hour)
		d.pass(t)
		d.pass(t)
	}
	require.Len(t, d.asked, 72, "and at most an hour")

	d.ask("r2", theTask, owner, 0)
	d.pass(t)
	assert.Greater(t, len(d.asked), 72)
}

// TestPass_TellsTheBotOfTheRowsGaramTookAlone holds that a row garam left
// waiting is none of the run.
func TestPass_TellsTheBotOfTheRowsGaramTookAlone(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 2)
	d.ask("r2", theTask, owner, 1)
	d.pending = []string{"r2"}

	d.pass(t)

	require.Len(t, d.started, 1)
	assert.Equal(t, 1, d.started[0].work.Changes)
}

// TestPass_ARowGaramRefusesHoldsUpNoOther holds that the rest of a piece
// of work starts without it.
func TestPass_ARowGaramRefusesHoldsUpNoOther(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 2)
	d.ask("r2", theTask, owner, 1)
	d.refuses = func(rows []string) error {
		if slices.Contains(rows, "r1") {
			return errorx.New(errorx.KindPermissionDenied, "nobody asked")
		}
		return nil
	}

	d.pass(t)

	assert.Equal(t, []string{"r2"}, d.startedRows())
}

// TestPass_AtGaramsLimitTheBotRestsAsLongAsGaramSays holds the one answer
// that is of the bot and not of the work.
func TestPass_AtGaramsLimitTheBotRestsAsLongAsGaramSays(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 2)
	d.ask("r2", another, owner, 1)
	d.refuses = func([]string) error { return &botrun.LimitError{After: 20 * time.Minute, Err: errors.New("too many")} }

	d.pass(t)
	require.Len(t, d.asked, 1, "no other work is tried")
	d.now = d.now.Add(19 * time.Minute)
	d.pass(t)
	require.Len(t, d.asked, 1)
	d.now = d.now.Add(2 * time.Minute)
	d.refuses = nil
	d.pass(t)
	assert.Equal(t, []string{"r1"}, d.startedRows())
}

// TestPass_WhereGaramCannotBeAskedTheWorkIsTriedLater holds that no row
// is dropped for a failure to ask.
func TestPass_WhereGaramCannotBeAskedTheWorkIsTriedLater(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 2)
	d.unread = errorx.New(errorx.KindUnavailable, "offline")
	require.Error(t, d.Pass(t.Context()))
	d.unread = nil
	d.refuses = func([]string) error { return errorx.New(errorx.KindUnavailable, "offline") }
	require.Error(t, d.Pass(t.Context()))
	require.Len(t, d.asked, 1)

	d.refuses = nil
	d.now = d.now.Add(time.Minute)
	d.pass(t)
	assert.Equal(t, []string{"r1"}, d.startedRows())
}

func TestPass_ABotNoLongerRegisteredIsLeft(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 2)
	d.refuses = func([]string) error { return registeredbot.ErrNotRegistered }

	d.pass(t)
	d.gone = true
	d.pass(t)

	assert.Empty(t, d.started)
}

// TestPass_AnsweredCallsOfMoreRunsBeginOneByOne holds that calls of two
// runs, which garam takes not in one, each go on.
func TestPass_AnsweredCallsOfMoreRunsBeginOneByOne(t *testing.T) {
	d := newDesk()
	at := d.now.Add(-time.Minute)
	d.rows = []givenwork.Row{
		{ID: "a", Link: "grn:acme/iam/toolcall/1", Of: givenwork.OfCall, Call: "1", At: at},
		{ID: "b", Link: "grn:acme/iam/toolcall/2", Of: givenwork.OfCall, Call: "2", At: at},
	}
	d.askers["a"], d.kinds["a"] = []string{owner}, botrun.KindOwner
	d.askers["b"] = []string{owner}
	d.calls["1"], d.calls["2"] = "t1", "t2"
	d.refuses = func(rows []string) error {
		if len(rows) > 1 {
			return errorx.New(errorx.KindInvalidArgument, "calls of two runs")
		}
		return nil
	}

	d.pass(t)
	d.pass(t)

	require.Len(t, d.started, 2)
	assert.Equal(t, message.GivenWork{Calls: []string{"1"}, Conversation: "c1", Owners: true, Since: at, AskedIn: "t1", OnlyOwner: true}, d.started[0].work)
	assert.Equal(t, message.GivenWork{Calls: []string{"2"}, Conversation: "c1", Since: at, OnlyOwner: true}, d.started[1].work)
}

// answered is calls of the owner's that runs asked for, each run's by its
// turn, as garam takes them: every waiting row of one run that is not
// open, and no other row with them.
func answered(open map[string]bool, calls ...[2]string) *desk {
	d := newDesk()
	for i, c := range calls {
		id, turn := c[0], c[1]
		d.rows = append(d.rows, givenwork.Row{
			ID: id, Link: "grn:acme/iam/toolcall/" + id, Of: givenwork.OfCall, Call: id,
			At: d.now.Add(time.Duration(i-len(calls)) * time.Minute),
		})
		d.askers[id], d.calls[id] = []string{owner}, turn
	}
	d.refuses = func(rows []string) error {
		turn := d.calls[rows[0]]
		var all []string
		for _, r := range d.rows {
			if d.calls[r.Call] == turn {
				all = append(all, r.ID)
			}
		}
		if !slices.Equal(all, rows) {
			return errorx.New(errorx.KindInvalidArgument, "not every row of one run")
		}
		if open[turn] {
			return errorx.New(errorx.KindFailedPrecondition, "bot.started")
		}
		return nil
	}
	return d
}

// TestPass_TheAnsweredCallsOfEachRunBeginTogether holds that neither the
// order of the rows nor when they were made mixes those of two runs.
func TestPass_TheAnsweredCallsOfEachRunBeginTogether(t *testing.T) {
	d := answered(nil, [2]string{"a", "t1"}, [2]string{"b", "t2"}, [2]string{"c", "t1"})

	d.pass(t)
	d.pass(t)

	assert.Equal(t, []string{"a+c", "b"}, d.startedRows())
	assert.Equal(t, [][]string{{"a", "c"}, {"b"}}, d.asked)
}

// TestPass_CallsWhoseRunIsOpenWaitAndHoldUpNoOther holds that they are
// asked for again as they are, all at once.
func TestPass_CallsWhoseRunIsOpenWaitAndHoldUpNoOther(t *testing.T) {
	open := map[string]bool{"t1": true}
	d := answered(open, [2]string{"a", "t1"}, [2]string{"b", "t2"}, [2]string{"c", "t1"})

	d.pass(t)

	assert.Equal(t, []string{"b"}, d.startedRows())
	d.pass(t)
	assert.Equal(t, [][]string{{"a", "c"}, {"b"}}, d.asked, "not asked again at once, nor in parts")
	delete(open, "t1")
	d.now = d.now.Add(time.Minute)
	d.pass(t)
	assert.Equal(t, []string{"b", "a+c"}, d.startedRows())
}

// TestPass_CallsGaramTakesNotHoldUpNoOther holds it of a run this PC
// knows less of than garam.
func TestPass_CallsGaramTakesNotHoldUpNoOther(t *testing.T) {
	d := answered(nil, [2]string{"a", "t1"}, [2]string{"b", "t2"})
	takes := d.refuses
	d.refuses = func(rows []string) error {
		if slices.Contains(rows, "a") {
			return errorx.New(errorx.KindInvalidArgument, "not every row of one run")
		}
		return takes(rows)
	}

	d.pass(t)

	assert.Equal(t, []string{"b"}, d.startedRows())
}

// TestPass_AnOwnersRunBeginsOnNoTask holds that what garam says of a run
// must fit what it was asked for.
func TestPass_AnOwnersRunBeginsOnNoTask(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 2)
	d.kinds["r1"] = botrun.KindOwner

	d.pass(t)

	assert.Empty(t, d.started)
	assert.Equal(t, []string{"r1 not_begun"}, d.ended)
}

// TestPass_ARunWhoseBotDidNotStartEnds holds that its rows wait again.
func TestPass_ARunWhoseBotDidNotStartEnds(t *testing.T) {
	d := newDesk()
	d.ask("r1", theTask, owner, 2)
	d.startFails = message.ErrStopped

	d.pass(t)
	assert.Equal(t, []string{"r1 not_begun"}, d.ended)

	d.now = d.now.Add(time.Hour)
	d.startFails = errors.New("the disk is full")
	require.Error(t, d.Pass(t.Context()))
	assert.Len(t, d.ended, 2)
}

// TestPass_AnOwnerWhoTurnsItOffMeanwhileHasNothingStarted holds that the
// setting is read after garam took the run.
func TestPass_AnOwnerWhoTurnsItOffMeanwhileHasNothingStarted(t *testing.T) {
	d := newDesk()
	d.set(t)
	d.ask("r1", theTask, kim, 2)
	d.refuses = func([]string) error { return d.Set(t.Context(), "mira", givenwork.Setting{Everybody: true}) }

	d.pass(t)

	assert.Empty(t, d.started)
	assert.Equal(t, []string{"r1 not_chosen"}, d.ended)
}
