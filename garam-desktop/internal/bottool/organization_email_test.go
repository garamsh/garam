package bottool_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// posts is garam's email of the bots, on in each run of on. Each email of
// it says "the shop's words".
type posts struct {
	hubtool.Email
	on    map[string]bool
	down  error
	asked []string
	// said is what was asked of the email itself, each with its run.
	said []string
	// lost is how many sends get no answer.
	lost int
}

const shopSaid = "the shop's words"

func (p *posts) Box(ctx context.Context, bot string) (hubtool.EmailBox, error) {
	p.asked = append(p.asked, botrun.Of(ctx)+" "+bot)
	return hubtool.EmailBox{On: p.on[botrun.Of(ctx)], Addresses: []hubtool.EmailAddress{{ID: "ad1", Address: "a@b.example", Kind: "own"}}}, p.down
}

func (p *posts) As(bot string) hubtool.Email { return postsOf{posts: p, bot: bot} }

type postsOf struct {
	*posts
	bot string
}

func (p postsOf) took(ctx context.Context, what string) {
	p.said = append(p.said, botrun.Of(ctx)+" "+p.bot+" "+what)
}

func (p postsOf) Threads(ctx context.Context, after string) (hubtool.EmailThreads, error) {
	p.took(ctx, "threads "+after)
	if after != "" {
		return hubtool.EmailThreads{}, nil
	}
	return hubtool.EmailThreads{Threads: []hubtool.EmailThread{{ID: "th", Subject: shopSaid}}}, nil
}

func (p postsOf) Thread(ctx context.Context, id, _ string, _ int) (hubtool.Emails, error) {
	p.took(ctx, "thread "+id)
	return hubtool.Emails{Emails: []hubtool.OneEmail{{ID: "e1", From: hubtool.Mailbox{Address: "b@shop.example"}, Text: shopSaid}}}, nil
}

func (p postsOf) Attachment(ctx context.Context, email, id string) ([]byte, error) {
	p.took(ctx, "attachment "+email+" "+id)
	return []byte(shopSaid), nil
}

func (p postsOf) Send(ctx context.Context, r hubtool.EmailRequest) (hubtool.EmailSend, error) {
	p.took(ctx, "send "+r.To[0])
	if p.lost > 0 {
		p.lost--
		<-ctx.Done()
		return hubtool.EmailSend{}, hubtool.ErrUnsure
	}
	return hubtool.EmailSend{ID: "s1", State: "waiting"}, nil
}

func emailsOver(p *posts, m bottool.Messages, opts ...bottool.Option) bottool.Service {
	return organizations(&connected{}, m, append(opts, bottool.WithOrganizationEmail(p))...)
}

func TestReady_ListsTheToolsForEmailOfABotWhoseEmailIsOnInTheRun(t *testing.T) {
	p := &posts{on: map[string]bool{"r1": true}}
	s := emailsOver(p, &messages{})
	listedIn := func(ctx context.Context, bot string) []string {
		ready, _, err := s.Ready(ctx, bot)
		require.NoError(t, err)
		return names(ready.For(bot))
	}

	assert.Contains(t, listedIn(botrun.WithID(t.Context(), "r1"), "mira"), hubtool.ReadEmailThread)
	assert.Equal(t, []string{"r1 mira"}, p.asked)

	p.down = errors.New("the network is down")
	ready, listed, err := s.Ready(botrun.WithID(t.Context(), "r1"), "mira")
	require.ErrorIs(t, err, p.down)
	assert.True(t, listed)
	assert.Contains(t, names(ready.For("mira")), hubtool.SendEmail, "they stay where garam does not say")

	p.down = nil
	assert.NotContains(t, listedIn(botrun.WithID(t.Context(), "r2"), "mira"), hubtool.ReadEmailThread, "it is off in r2")
	assert.Contains(t, listedIn(botrun.WithID(t.Context(), "r1"), "mira"), hubtool.ReadEmailThread)
	asked := len(p.asked)
	assert.NotContains(t, listedIn(t.Context(), "mira"), hubtool.ReadEmailThread, "a turn of no run")
	_, listed, err = s.Ready(botrun.WithID(t.Context(), "r1"), "noor")
	require.NoError(t, err)
	assert.False(t, listed)
	assert.Len(t, p.asked, asked, "garam is asked nothing of a turn of no run, nor of a personal bot")
}

func TestReady_ListsTheToolsForEmailWhereNoConnectionIsReached(t *testing.T) {
	p := &posts{on: map[string]bool{"r1": true}}

	ready, listed, err := organizations(nil, &messages{}, bottool.WithOrganizationEmail(p)).Ready(botrun.WithID(t.Context(), "r1"), "mira")

	require.NoError(t, err)
	require.True(t, listed)
	assert.Contains(t, names(ready.For("mira")), hubtool.SendEmail)
}

func TestLists_ABotInARunAsTheAppBeginsHasItsToolsForEmail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &posts{on: map[string]bool{"r1": true}}
		s := emailsOver(p, &messages{}, inHand("r1"))

		for range 2 {
			lists, err := s.Lists(t.Context())
			require.NoError(t, err)
			assert.Contains(t, names(lists.For("mira")), hubtool.AnswerEmail)
			assert.NotContains(t, names(lists.For("noor")), hubtool.AnswerEmail)
		}
		assert.Equal(t, []string{"r1 mira"}, p.asked, "asked once")
	})
}

const sendOne = `{"from":"ad1","to":["a@shop.example"],"subject":"Hi","text":"Hello"}`

func TestCall_AnEmailsWordsMarkTheTurnBeforeItIsGivenThem(t *testing.T) {
	for _, e := range []struct{ name, arguments, said string }{
		{hubtool.ListEmailThreads, `{}`, "r1 mira threads "},
		{hubtool.ReadEmailThread, `{"thread":"th"}`, "r1 mira thread th"},
		{hubtool.ReadEmailAttachment, `{"email":"e1","attachment":"a1"}`, "r1 mira attachment e1 a1"},
	} {
		t.Run(e.name, func(t *testing.T) {
			p, m := &posts{on: map[string]bool{"r1": true}}, &messages{}

			got := emailsOver(p, m).Call(t.Context(), in("t1", e.name, e.arguments))

			assert.False(t, got.Failed, got.Text)
			assert.Contains(t, got.Text, "> "+shopSaid)
			assert.Equal(t, []string{e.said}, p.said)
			assert.Equal(t, message.MarkOutside, m.turns["mira/t1"])

			unmarked := emailsOver(p, &messages{turnFails: errors.New("the disk is full")})
			open := emailsOver(p, &messages{}, bottool.WithUnisolated(func(context.Context, string) (bool, error) { return true, nil }))
			for why, s := range map[string]bottool.Service{"a turn whose mark is not kept": unmarked, "a bot with no sandbox": open} {
				got := s.Call(t.Context(), in("t1", e.name, e.arguments))
				assert.True(t, got.Failed, why)
				assert.NotContains(t, got.Text+string(got.Structured), shopSaid, why)
			}
		})
	}
}

func TestCall_WhatSaysNothingOfAnEmailMarksNoTurn(t *testing.T) {
	p, m := &posts{on: map[string]bool{"r1": true}}, &messages{}
	s := emailsOver(p, m)

	succeeded(t, s.Call(t.Context(), in("t1", hubtool.ListEmailThreads, `{"after":"x"}`)))
	succeeded(t, s.Call(t.Context(), in("t1", hubtool.SendEmail, sendOne)))

	assert.Zero(t, m.turns["mira/t1"])
	assert.Equal(t, []string{"r1 mira threads x", "r1 mira send a@shop.example"}, p.said)
	assert.Equal(t, []string{"r1 mira"}, p.asked, "what was listed is kept")
}

func TestCall_AnAnswerIsNotSentWhereTheTurnMayNotBeGivenTheEmail(t *testing.T) {
	p := &posts{on: map[string]bool{"r1": true}}
	m := &messages{turnFails: errors.New("the disk is full")}

	got := emailsOver(p, m).Call(t.Context(), in("t1", hubtool.AnswerEmail, `{"from":"ad1","thread":"th","email":"e1","text":"Today."}`))

	assert.True(t, got.Failed)
	assert.Equal(t, []string{"r1 mira thread th"}, p.said)
}

func TestCall_ASendThatGetsNoAnswerIsAskedForAgainInTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &posts{on: map[string]bool{"r1": true}, lost: 2}

		succeeded(t, emailsOver(p, &messages{}).Call(t.Context(), in("t1", hubtool.SendEmail, sendOne)))

		assert.Len(t, p.said, 3)
	})
}

// ADR-0482 decision 23: work that began by itself is given no email.
func TestCall_ATurnGaramStartedHasNoToolForEmail(t *testing.T) {
	for name, arguments := range map[string]string{
		hubtool.ListEmailThreads: `{}`, hubtool.ReadEmailThread: `{"thread":"th"}`,
		hubtool.ReadEmailAttachment: `{"email":"e1","attachment":"a1"}`, hubtool.SendEmail: sendOne,
		hubtool.AnswerEmail: `{"from":"ad1","thread":"th","email":"e1","text":"Today."}`,
	} {
		p := &posts{on: map[string]bool{"r1": true}}

		got := emailsOver(p, &messages{woken: true}).Call(t.Context(), in("t1", name, arguments))

		assert.True(t, got.Failed, name)
		assert.Empty(t, p.said, name)
	}
}

func TestCall_AToolForEmailIsRefusedToWhoDoesNotHaveIt(t *testing.T) {
	personal := in("t1", hubtool.SendEmail, sendOne)
	personal.Bot = "noor"
	for name, test := range map[string]struct {
		posts *posts
		call  bottool.Call
		want  string
	}{
		"a personal bot":                 {&posts{on: map[string]bool{"r1": true}}, personal, ""},
		"a bot whose email is off":       {&posts{}, in("t1", hubtool.SendEmail, sendOne), "your email is off"},
		"a bot whose email is not known": {&posts{down: errors.New("down")}, in("t1", hubtool.SendEmail, sendOne), hubtool.ErrEmailUnread.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			got := emailsOver(test.posts, &messages{}).Call(t.Context(), test.call)

			assert.True(t, got.Failed)
			assert.Contains(t, got.Text, test.want)
			assert.Empty(t, test.posts.said)
		})
	}
}
