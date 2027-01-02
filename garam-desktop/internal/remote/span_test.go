package remote_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	format "github.com/garamsh/garam/lib/remote"
)

// kinds is a page as text: each message by what it says and each line as
// what it is, the last first.
func kinds(page format.ChatPageData) []string {
	var all []string
	for _, one := range page.Items {
		if one.Line != "" {
			all = append(all, one.Line)
			continue
		}
		all = append(all, *one.Text)
	}
	return all
}

// chatOf is what the list says of a bot's chat.
func (v *viewer) chatOf(name string) format.Chat {
	v.t.Helper()
	_, id := v.of(name)
	all := v.views().Chats
	return all[slices.IndexFunc(all, func(c format.Chat) bool { return c.ID == id })]
}

// What was said while a bot was hidden stays on the PC, whatever becomes
// of it later: one line stands for it.
func TestSpans_WhatWasSaidWhileHiddenStaysHere(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("noah", "N0", "before", false)
		_, chat := v.of("Noah")
		require.Equal(t, []string{"before"}, kinds(v.page(format.ChatGetData{Chat: chat})), "control")
		a.hub.hide("noah", true)
		v.views()
		from := len(g.sent)
		a.hub.say("noah", "N1", "MARK one", false)
		a.hub.say("noah", "N2", "MARK two", false)
		a.hub.hide("noah", false)
		listed := v.chatOf("Noah")
		assert.Nil(t, listed.Last)
		assert.Zero(t, listed.Unread)
		assert.Equal(t, []string{format.StaysOnHost}, kinds(v.page(format.ChatGetData{Chat: listed.ID})))

		a.hub.say("noah", "N3", "after", false)
		// The owner reads them at the PC, which gives each a new number.
		require.NoError(t, a.hub.MarkRead(t.Context(), "noah", 3))
		listed = v.chatOf("Noah")
		assert.Equal(t, "after", listed.Last.Text)
		assert.EqualValues(t, 1, listed.Unread)
		page := v.page(format.ChatGetData{Chat: listed.ID})
		assert.Equal(t, []string{"after", format.StaysOnHost}, kinds(page))
		assert.Equal(t, []int64{2, 1}, []int64{page.Items[0].Place, page.Items[1].Place})
		assert.EqualValues(t, 2, page.Change, "no number tells how much there is")
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayMessageGet, format.MessageGetData{Chat: listed.ID, Message: "N1"}))
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayMessageGet, format.MessageGetData{Chat: listed.ID, Message: "line 3"}))
		assert.NotContains(t, strings.Join(v.opened(from), "\n"), "MARK")

		// The line is no message to read up to.
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayChatRead, format.ChatReadData{Chat: listed.ID, Place: 1}))
		assert.Empty(t, v.asks(format.SayChatRead, format.ChatReadData{Chat: listed.ID, Place: 2}))
		assert.Zero(t, v.chatOf("Noah").Unread)

		a.hub.remove("noah", "N1")
		a.hub.say("noah", "N4", "more", false)
		assert.Equal(t, []string{"after", "more"}, kinds(v.page(format.ChatGetData{Chat: listed.ID, After: &page.Change})), "one line is told once, and the other was read")
	})
}

// The daemon ran otherwise while the app was closed. What was said after
// the last look and before the run there is now is not known to be
// isolated.
func TestSpans_WhatNobodySawStaysHere(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "M0", "seen", false)
		v.views()
		a.stop()
		later(time.Hour)
		a.hub.say("mira", "M1", "MARK", false)
		later(time.Hour)
		a.hub.rerun("second", time.Now())
		later(time.Hour)
		a.hub.say("mira", "M2", "isolated again", false)
		a.start()
		synctest.Wait()
		assert.Equal(t, []string{"isolated again", format.StaysOnHost, "seen"}, kinds(v.page(format.ChatGetData{Chat: v.chatOf("Mira").ID})))

		// The app was closed and the daemon was not.
		a.stop()
		a.hub.say("mira", "M3", "the same run", false)
		later(time.Hour)
		a.start()
		synctest.Wait()
		assert.Equal(t, "the same run", v.chatOf("Mira").Last.Text)

		// A run that nobody can say the beginning of.
		a.hub.say("mira", "M4", "MARK", false)
		a.hub.rerun("third", time.Time{})
		page := v.page(format.ChatGetData{Chat: v.chatOf("Mira").ID})
		assert.Equal(t, format.StaysOnHost, kinds(page)[0])
		a.hub.rerun("", time.Now())
		later(time.Second)
		a.hub.say("mira", "M5", "MARK", false)
		next := v.page(format.ChatGetData{Chat: v.chatOf("Mira").ID})
		assert.Equal(t, page.Change+1, next.Change, "nor one that is not named")
		assert.NotContains(t, kinds(next), "MARK")
	})
}

// What there was before remote use was turned on stays, and a bot made
// since is known from its first word.
func TestSpans_BeginWithRemoteUse(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.hub.say("mira", "M0", "MARK", false)
		a.hub.hide("noah", true)
		a.turnOn(t)
		v := view(t, g, a, format.KindPhone)
		a.hub.set(func() { a.hub.bots = append(a.hub.bots, remote.Bot{ID: "zoe", Name: "Zoe"}) })
		a.hub.say("zoe", "Z0", "first", true)
		a.hub.say("noah", "N0", "MARK", false)
		a.hub.hide("noah", false)
		assert.Equal(t, []string{"first"}, kinds(v.page(format.ChatGetData{Chat: v.chatOf("Zoe").ID})))
		assert.Equal(t, []string{format.StaysOnHost}, kinds(v.page(format.ChatGetData{Chat: v.chatOf("Mira").ID})))
		assert.Equal(t, []string{format.StaysOnHost}, kinds(v.page(format.ChatGetData{Chat: v.chatOf("Noah").ID})), "it was there, and hidden")
	})
}

func (h *hub) set(change func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	change()
}

// A span is of a bot's run, and a time out of order counts for nothing.
func TestLook_Sees(t *testing.T) {
	at := func(ms int64) time.Time { return time.UnixMilli(ms) }
	last := remote.Span{ID: 7, After: 2, Through: 10, Began: 100, Till: 1000, Run: "a"}
	now := remote.Look{At: 5000, Place: 20, Run: "a"}
	for name, one := range map[string]struct {
		now    remote.Look
		bot    remote.Bot
		last   *remote.Span
		before *remote.Look
		want   remote.Span
	}{
		"first":                   {now, remote.Bot{Run: "a"}, nil, nil, remote.Span{After: 20, Through: 20, Till: 5000, Looked: 5000, Run: "a"}},
		"new since the last look": {now, remote.Bot{Run: "a"}, nil, &remote.Look{At: 4000, Place: 15, Run: "a"}, remote.Span{After: 15, Through: 20, Began: 4000, Till: 5000, Looked: 5000, Run: "a"}},
		"new in another run":      {now, remote.Bot{Run: "a"}, nil, &remote.Look{At: 4000, Place: 15, Run: "b"}, remote.Span{After: 20, Through: 20, Till: 5000, Looked: 5000, Run: "a"}},
		"new in runs not known":   {now, remote.Bot{}, nil, &remote.Look{At: 4000, Place: 15}, remote.Span{After: 20, Through: 20, Till: 5000, Looked: 5000}},
		"the same run":            {now, remote.Bot{Run: "a"}, &last, nil, remote.Span{ID: 7, After: 2, Through: 20, Began: 100, Till: 5000, Run: "a"}},
		"a clock set back":        {remote.Look{At: 500, Place: 5}, remote.Bot{Run: "a"}, &last, nil, last},
		"another run":             {now, remote.Bot{Run: "b", Since: at(3000)}, &last, nil, remote.Span{After: 10, Through: 20, Began: 3000, Till: 5000, Looked: 5000, Run: "b"}},
		"since not known":         {now, remote.Bot{Run: "b"}, &last, nil, remote.Span{After: 20, Through: 20, Till: 5000, Looked: 5000, Run: "b"}},
		"since before the last":   {now, remote.Bot{Run: "b", Since: at(900)}, &last, nil, remote.Span{After: 20, Through: 20, Till: 5000, Looked: 5000, Run: "b"}},
		"a run not named":         {now, remote.Bot{Since: at(3000)}, &last, nil, remote.Span{After: 20, Through: 20, Till: 5000, Looked: 5000}},
		"never named":             {now, remote.Bot{}, &remote.Span{ID: 7, After: 2, Through: 10, Till: 1000}, nil, remote.Span{After: 20, Through: 20, Till: 5000, Looked: 5000}},
		"since to come":           {now, remote.Bot{Run: "b", Since: at(9000)}, &last, nil, remote.Span{After: 20, Through: 20, Till: 5000, Looked: 5000, Run: "b"}},
	} {
		assert.Equal(t, one.want, one.now.Sees(one.bot, one.last, one.before), name)
	}
}

func TestStands_ByPlaceAndByTime(t *testing.T) {
	spans := []remote.Span{
		{ID: 1, After: 2, Through: 10, Began: 100, Till: 1000}, {ID: 2, After: 10, Through: 20, Began: 3000, Till: 5000},
	}
	for name, one := range map[string]struct {
		place, at int64
		want      string
	}{
		"before the first":                 {2, 500, "line 1"},
		"in the first":                     {3, 500, "shown"},
		"in its last place":                {10, 1000, "shown"},
		"between them":                     {11, 2000, "line 2"},
		"in the second":                    {11, 3000, "shown"},
		"its last":                         {20, 5000, "shown"},
		"newer than the look":              {21, 5001, "later"},
		"a place that was given again":     {10, 2000, "line 2"},
		"one given again since the look":   {20, 5500, "later"},
		"of a clock that was ahead":        {20, 9000, "shown"},
		"by its place first, by time none": {12, 50, "line 1"},
	} {
		assert.Equal(t, one.want, remote.Stands(spans, one.place, time.UnixMilli(one.at), 6000), name)
	}
	assert.Equal(t, "later", remote.Stands(nil, 1, time.UnixMilli(1), 1), "a bot nobody looked at")
}

func TestMadeShown_IsInATimeThatIsKnown(t *testing.T) {
	spans := []remote.Span{
		{Till: 1000, Looked: 500}, {Began: 3000, Till: 5000, Looked: 4000}, {Till: 7000, Looked: 6000}, {Till: 7600}, {Began: 8000, Till: 9000, Looked: 8500},
	}
	for name, one := range map[string]struct {
		at   int64
		want bool
	}{
		"before the first look":                   {499, false},
		"in the first":                            {500, true},
		"between two":                             {1001, false},
		"in one before its look":                  {3000, true},
		"before one whose beginning nobody knows": {5999, false},
		"in that one":                             {6000, true},
		"in one of which nothing is known":        {7500, false},
		"in the last":                             {9000, true},
		"newer than the look":                     {9001, false},
		"of a clock that was ahead":               {9900, true},
	} {
		assert.Equal(t, one.want, remote.MadeShown(spans, time.UnixMilli(one.at), 9500), name)
	}
	assert.False(t, remote.MadeShown(nil, time.UnixMilli(1), 1))
}

// More than is kept at once has the places of the hub's order all the
// same.
func TestChats_MuchAtOnceKeepsItsOrder(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		for i := range 1203 {
			a.hub.say("mira", fmt.Sprint("M", i), fmt.Sprint("said ", i), false)
		}
		// The oldest have the newest numbers.
		require.NoError(t, a.hub.MarkRead(t.Context(), "mira", 700))
		listed := v.chatOf("Mira")
		assert.EqualValues(t, 1203, listed.Change)
		assert.EqualValues(t, 503, listed.Unread)
		page := v.page(format.ChatGetData{Chat: listed.ID, Before: new(int64(702))})
		assert.Equal(t, "said 700", *page.Items[0].Text)
		assert.EqualValues(t, 701, page.Items[0].Place)
	})
}

// A work of what the device is not told of is none.
func TestState_IsOfTheChatThatIsTold(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "M0", "told", true)
		a.hub.set(func() {
			a.hub.bots[0].Works = []remote.ChatMessage{{Chat: "mira", Message: "M0"}}
			a.hub.bots[1].Works = []remote.ChatMessage{{Chat: "noah", Message: "HIDDEN"}}
		})
		states := map[string]string{}
		for _, one := range v.views().Bots {
			states[one.Name] = one.State
		}
		assert.Equal(t, map[string]string{"Mira": "working", "Noah": "online"}, states)
	})
}

// A message says what it answers only where the device was told of that.
func TestItems_NameNoMessageThatIsNotTold(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "M0", "told", false)
		a.hub.say("mira", "M1", "one", true)
		a.hub.say("mira", "M2", "two", true)
		a.hub.set(func() { a.hub.said["mira"][1].RepliesTo, a.hub.said["mira"][2].RepliesTo = "M0", "HIDDEN" })
		items := v.page(format.ChatGetData{Chat: v.chatOf("Mira").ID}).Items
		assert.Empty(t, items[0].RepliesTo)
		assert.Equal(t, "M0", items[1].RepliesTo)
	})
}
