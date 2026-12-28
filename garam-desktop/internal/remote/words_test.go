package remote_test

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// hub is the chats of a PC's bots, in memory.
type hub struct {
	mu     sync.Mutex
	bots   []remote.Bot
	hidden map[string]bool
	// said holds each chat, by its bot, and changes the hub's one row of
	// numbers.
	said    map[string][]remote.Message
	changes []change
	place   int64
	written []remote.Words
	// run is the daemon's, since a time.
	run   string
	since time.Time
	// refuse is what each call answers, and refuseWrite what Write does.
	refuse, refuseWrite error
	// waiting is what waits for the owner.
	waiting []remote.Waiting
	// cards are those of the chats, and pressed the answers they took.
	cards   []remote.Waiting
	pressed []remote.Press
	// onAnswer is what Answer answers, before it looks at the card.
	onAnswer func(remote.Press) error
	// refuseWaiting is what Waiting answers.
	refuseWaiting error
	// onWrite is what Write answers for certain words.
	onWrite func(remote.Words) error
	// works are the bots' works, steps those of each, and stopped the ones
	// asked to stop. turns counts the changes beside those of messages.
	works      []remote.Work
	steps      map[string][]remote.WorkStep
	stopped    []string
	turns      int64
	refuseStop error
	// bounds are how long each call of Steps and Stop was given, 0 for
	// one that has no end.
	bounds []time.Duration
}

type change struct {
	bot string
	remote.MessageChange
}

func newHub() *hub {
	return &hub{
		bots:   []remote.Bot{{ID: "mira", Name: "Mira", State: "online"}, {ID: "noah", Name: "Noah", State: "online"}},
		hidden: map[string]bool{}, said: map[string][]remote.Message{}, run: "first",
	}
}

// note numbers a change of a message. mu is held.
func (h *hub) note(bot, message string, place int64, at time.Time, gone bool) {
	number := int64(1)
	if len(h.changes) > 0 {
		number = h.changes[len(h.changes)-1].Number + 1
	}
	h.changes = append(slices.DeleteFunc(h.changes, func(c change) bool { return c.Message == message }),
		change{bot, remote.MessageChange{Number: number, Message: message, Place: place, At: at, Gone: gone}})
}

// say has a bot, or the owner at the PC, say something.
func (h *hub) say(bot, id, text string, owner bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.place++
	now := time.Now()
	h.said[bot] = append(h.said[bot], remote.Message{ID: id, FromOwner: owner, At: now, Text: text, Place: h.place})
	h.note(bot, id, h.place, now, false)
}

func (h *hub) remove(bot, id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.said[bot] = slices.DeleteFunc(h.said[bot], func(m remote.Message) bool { return m.ID == id })
	h.note(bot, id, 0, time.Time{}, true)
}

func (h *hub) hide(bot string, hidden bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hidden[bot] = hidden
}

func (h *hub) wrote() []remote.Words {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.written)
}

func (h *hub) Shown(context.Context) (remote.Shown, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	shown := remote.Shown{Place: h.place, Run: h.run}
	for _, one := range h.bots {
		shown.All = append(shown.All, one.ID)
		if shown.Names == nil {
			shown.Names = map[string]string{}
		}
		shown.Names[one.ID] = one.Name
		if h.hidden[one.ID] {
			continue
		}
		one.Run, one.Since = h.run, h.since
		shown.Bots = append(shown.Bots, one)
	}
	return shown, h.refuse
}

// rerun is the daemon starting again.
func (h *hub) rerun(run string, since time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.run, h.since = run, since
}

func (h *hub) Waiting(context.Context) ([]remote.Waiting, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	all := slices.Clone(h.waiting)
	for _, one := range h.cards {
		if one.State == "" {
			all = append(all, one)
		}
	}
	return all, h.refuseWaiting
}

func (h *hub) Cards(_ context.Context, bot string) ([]remote.Waiting, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(h.cards), func(c remote.Waiting) bool { return c.Bot != bot }), h.refuse
}

func (h *hub) Answer(ctx context.Context, press remote.Press) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.onAnswer != nil {
		if err := h.onAnswer(press); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	at := slices.IndexFunc(h.cards, func(c remote.Waiting) bool { return c.Key == press.Card && c.Bot == press.Bot })
	if h.cards[at].State != "" || h.cards[at].Digest != press.Digest {
		return remote.ErrCardChanged
	}
	h.pressed = append(h.pressed, press)
	h.settle(at, press)
	return nil
}

// settle answers the card at a place. mu is held.
func (h *hub) settle(at int, press remote.Press) {
	// The hub numbers a card's change as one of the message it is under.
	for _, m := range h.said[h.cards[at].Bot] {
		if m.ID == h.cards[at].Under {
			defer h.note(h.cards[at].Bot, m.ID, m.Place, m.At, false)
		}
	}
	h.cards[at].State, h.cards[at].Press = remote.EntryAnswered, press.ID
	h.cards[at].Answer = &format.EntryAnswer{
		Action: press.Action, Pick: press.Pick, Words: press.Words, At: time.Now().UnixMilli(), Device: press.Device,
	}
}

func (h *hub) Conversations(context.Context) ([]remote.Conversation, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var all []remote.Conversation
	for _, bot := range h.bots {
		if said := h.said[bot.ID]; len(said) > 0 {
			var unread []string
			for _, m := range said {
				if !m.FromOwner && !m.Read {
					unread = append(unread, m.ID)
				}
			}
			all = append(all, remote.Conversation{Bot: bot.ID, Unread: unread})
		}
	}
	return all, h.refuse
}

func (h *hub) Chains(_ context.Context, messages []string) ([]string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(messages), func(id string) bool {
		for _, said := range h.said {
			if slices.ContainsFunc(said, func(m remote.Message) bool { return m.ID == id }) {
				return false
			}
		}
		return true
	}), h.refuse
}

func (h *hub) Changes(_ context.Context, bot string, after int64, limit int) (all []remote.MessageChange, through int64, more bool, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	through = after
	for _, c := range h.changes {
		if c.bot != bot || c.Number <= after {
			continue
		}
		if len(all) == limit {
			return all, through, true, h.refuse
		}
		all, through = append(all, c.MessageChange), c.Number
	}
	return all, through, false, h.refuse
}

func (h *hub) Messages(_ context.Context, bot string, ids []string) ([]remote.Message, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(h.said[bot]), func(m remote.Message) bool { return !slices.Contains(ids, m.ID) }), h.refuse
}

func (h *hub) Write(_ context.Context, words remote.Words) error {
	h.mu.Lock()
	refuse := cmp.Or(h.refuseWrite, h.refuse)
	if h.onWrite != nil {
		refuse = cmp.Or(refuse, h.onWrite(words))
	}
	if refuse == nil {
		h.written = append(h.written, words)
	}
	h.mu.Unlock()
	if refuse == nil {
		h.say(words.Bot, words.Message, words.Text, true)
	}
	return refuse
}

func (h *hub) MarkRead(_ context.Context, bot string, place int64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.said[bot] {
		if m := &h.said[bot][i]; m.Place <= place && !m.Read {
			m.Read = true
			h.note(bot, m.ID, m.Place, m.At, false)
		}
	}
	return h.refuse
}

// viewer is a device whose side the test plays: it seals to the PC and
// opens what the PC seals to it.
type viewer struct {
	other
	t       *testing.T
	g       *garam
	host    *pc
	numbers map[format.Class]int64
	marks   *format.Numbers
	// read is how many of the envelopes garam was given it looked at.
	read int
	// list stands in for the entry its envelopes name.
	list *format.Hash
	at   int64
	// lasts is how long its live words may be taken, a minute where 0.
	lasts time.Duration
}

// view is a viewer of a kind that a has approved.
func view(t *testing.T, g *garam, a *pc, kind format.Kind) *viewer {
	t.Helper()
	return viewAs(t, g, a, kind, format.RoleViewer)
}

func viewAs(t *testing.T, g *garam, a *pc, kind format.Kind, role format.Role) *viewer {
	t.Helper()
	return viewOf(t, g, a, newOtherAs(t, kind, "My "+string(kind), role))
}

func viewOf(t *testing.T, g *garam, a *pc, o other) *viewer {
	t.Helper()
	v := &viewer{other: o, t: t, g: g, host: a, numbers: map[format.Class]int64{}, marks: &format.Numbers{}}
	v.add(t, a)
	return v
}

// seal makes an envelope of a word to the PC.
func (v *viewer) seal(class format.Class, number int64, word format.Word) format.Envelope {
	v.t.Helper()
	v.g.mu.Lock()
	defer v.g.mu.Unlock()
	to := v.host.self(v.t)
	device, _ := v.g.list.Device(to)
	document, err := format.NextKeyDocument(v.g.documents[to], v.g.documents[to], account, device)
	require.NoError(v.t, err)
	key, ok := document.KeyFor(format.SuiteAES)
	require.True(v.t, ok)
	raw, err := word.Bytes()
	require.NoError(v.t, err)
	at := cmp.Or(v.at, time.Now().UnixMilli())
	head := format.Head{
		Account: account, At: at, Class: class, From: v.ID(), To: to, Key: key.Number, Number: number, Suite: format.SuiteAES,
		Until: at + cmp.Or(v.lasts, time.Minute).Milliseconds(),
	}
	switch class {
	case format.ClassKept:
		head.Until = at + 7*24*time.Hour.Milliseconds()
	case format.ClassLatest:
		head.Until = 0
	}
	head.List, _ = v.g.list.Newest()
	if v.list != nil {
		head.List = *v.list
	}
	aes, ok := document.KeyFor(format.SuiteAES)
	require.True(v.t, ok)
	sealed, err := format.Seal(head, raw, aes.Key, v.identity)
	require.NoError(v.t, err)
	return sealed
}

// give has garam carry an envelope to the PC.
func (v *viewer) give(e format.Envelope) {
	v.t.Helper()
	head, err := format.ReadHead(e)
	require.NoError(v.t, err)
	v.g.set(func() { v.g.carry(head, e) })
	synctest.Wait()
}

func (v *viewer) word(name string, data any) format.Word {
	v.t.Helper()
	word, err := format.NewWord(name, nil, data)
	require.NoError(v.t, err)
	word.Received = v.marks.Through
	return word
}

// asks says a live word and answers what came back for it.
func (v *viewer) asks(name string, data any) []format.Word {
	v.t.Helper()
	v.hears()
	v.numbers[format.ClassLive]++
	word := v.word(name, data)
	v.give(v.seal(format.ClassLive, v.numbers[format.ClassLive], word))
	return slices.DeleteFunc(v.hears(), func(w format.Word) bool { return w.Answers == nil || *w.Answers != word.ID })
}

// keeps says a kept word and answers its receipt.
func (v *viewer) keeps(name string, data any) format.ReceiptData {
	v.t.Helper()
	v.hears()
	v.numbers[format.ClassKept]++
	word := v.word(name, data)
	v.give(v.seal(format.ClassKept, v.numbers[format.ClassKept], word))
	return receiptOf(v.t, v.hears(), word.ID)
}

func receiptOf(t *testing.T, words []format.Word, id format.RandomID) format.ReceiptData {
	t.Helper()
	var receipts []format.ReceiptData
	for _, w := range words {
		if w.Name == format.SayReceipt && *w.Answers == id {
			receipts = append(receipts, read[format.ReceiptData](t, w))
		}
	}
	require.Len(t, receipts, 1)
	return receipts[0]
}

func read[T any](t *testing.T, w format.Word) T {
	t.Helper()
	var data T
	require.NoError(t, w.Read(&data))
	return data
}

// names are the words it hears, by name.
func (v *viewer) names() []string {
	v.t.Helper()
	var names []string
	for _, w := range v.hears() {
		names = append(names, w.Name)
	}
	return names
}

// hears opens every envelope that came to it since it last looked.
func (v *viewer) hears() []format.Word {
	v.t.Helper()
	v.g.mu.Lock()
	defer v.g.mu.Unlock()
	recipient := format.Recipient{
		Account: account, Self: v.ID(), List: v.g.list,
		Key:     v.private,
		Numbers: func(format.Hash) *format.Numbers { return v.marks },
	}
	var words []format.Word
	for _, e := range v.g.sent[v.read:] {
		if head, _ := format.ReadHead(e); head.To != v.ID() {
			continue
		}
		taken, err := recipient.Open(e, time.Now().UnixMilli())
		require.NoError(v.t, err)
		word, err := taken.Word()
		v.marks.Apply(taken.Change)
		if err == nil {
			words = append(words, word)
		}
	}
	v.read = len(v.g.sent)
	return words
}

// views asks for the lists.
func (v *viewer) views() format.ViewData {
	v.t.Helper()
	var all format.ViewData
	answers := v.asks(format.SayViewGet, format.ViewGetData{})
	require.NotEmpty(v.t, answers)
	for i, w := range answers {
		page := read[format.ViewData](v.t, w)
		assert.True(v.t, page.Whole)
		assert.EqualValues(v.t, i+1, page.Page)
		assert.EqualValues(v.t, len(answers), page.Pages)
		all.Bots, all.Chats, all.Have = append(all.Bots, page.Bots...), append(all.Chats, page.Chats...), append(all.Have, page.Have...)
		all.Entries, all.EntriesTotal = append(all.Entries, page.Entries...), page.EntriesTotal
		all.Works, all.WorksTotal = append(all.Works, page.Works...), page.WorksTotal
	}
	return all
}

// of is the ID a device knows a bot by, and its chat.
func (v *viewer) of(name string) (bot, chat string) {
	v.t.Helper()
	all := v.views()
	for _, one := range all.Bots {
		if one.Name == name {
			bot = one.ID
		}
	}
	for _, one := range all.Chats {
		if slices.Contains(one.Bots, bot) {
			chat = one.ID
		}
	}
	require.NotEmpty(v.t, bot)
	return bot, chat
}

func (v *viewer) page(data format.ChatGetData) format.ChatPageData {
	v.t.Helper()
	answers := v.asks(format.SayChatGet, data)
	require.Len(v.t, answers, 1)
	require.Equal(v.t, format.SayChatPage, answers[0].Name, "%s", answers[0].Data)
	return read[format.ChatPageData](v.t, answers[0])
}

func (v *viewer) refused(name string, data any) format.Reason {
	v.t.Helper()
	answers := v.asks(name, data)
	require.Len(v.t, answers, 1)
	require.Equal(v.t, format.SayRefused, answers[0].Name, "%s", answers[0].Data)
	return read[format.RefusedData](v.t, answers[0]).Reason
}

func texts(page format.ChatPageData) []string {
	var all []string
	for _, one := range page.Items {
		all = append(all, *one.Text)
	}
	return all
}

// with is around with a PC that is on and a viewer of a kind.
func with(t *testing.T, kind format.Kind, test func(t *testing.T, g *garam, a *pc, v *viewer)) {
	t.Helper()
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		test(t, g, a, view(t, g, a, kind))
	})
}

func TestChats_AreReadWithTheDevicesOwnNumbers(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		for i := range 60 {
			a.hub.say("mira", fmt.Sprintf("M%d", i), fmt.Sprintf("mira %d", i), i%2 == 0)
			a.hub.say("noah", fmt.Sprintf("N%d", i), "noah", false)
		}
		bot, chat := v.of("Mira")
		assert.NotContains(t, strings.ToLower(bot+chat), "mira", "an ID shows nothing")
		latest := v.page(format.ChatGetData{Chat: chat})
		require.Len(t, latest.Items, 50)
		assert.True(t, latest.More)
		assert.EqualValues(t, 60, latest.Change)
		for i, one := range latest.Items {
			assert.EqualValues(t, 60-i, one.Place, "no gap where another chat was")
		}
		assert.Equal(t, "mira 59", *latest.Items[0].Text)
		assert.Equal(t, bot, latest.Items[0].From)
		assert.Equal(t, "owner", latest.Items[1].From)

		older := v.page(format.ChatGetData{Chat: chat, Before: &latest.Items[49].Place})
		assert.Len(t, older.Items, 10)
		assert.False(t, older.More)

		first := v.page(format.ChatGetData{Chat: chat, After: new(int64), Limit: 7})
		assert.Len(t, first.Items, 7)
		assert.True(t, first.More)
		assert.EqualValues(t, 7, first.Change, "what to ask after next")
		assert.Equal(t, "mira 0", *first.Items[0].Text)

		a.hub.remove("mira", "M3")
		a.hub.say("mira", "M60", "new", false)
		changed := v.page(format.ChatGetData{Chat: chat, After: &latest.Change})
		assert.Equal(t, []string{"M3"}, changed.Gone)
		assert.Equal(t, []string{"new"}, texts(changed))
		assert.EqualValues(t, 62, changed.Change)
		a.restart()
		assert.EqualValues(t, 62, v.page(format.ChatGetData{Chat: chat}).Change)
	})
}

func TestChats_ALongTextIsCutAndReadOn(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		long := strings.Repeat("가나다\x01", 20000)
		a.hub.say("mira", "M", long, false)
		_, chat := v.of("Mira")
		item := v.page(format.ChatGetData{Chat: chat}).Items[0]
		assert.LessOrEqual(t, len(*item.Text), 16384)
		assert.EqualValues(t, len(long), item.TextBytes)
		text := *item.Text
		for len(text) < len(long) {
			answers := v.asks(format.SayMessageGet, format.MessageGetData{Chat: chat, Message: "M", From: int64(len(text))})
			require.Len(t, answers, 1)
			part := read[format.MessagePartData](t, answers[0])
			require.NotEmpty(t, part.Text)
			text += part.Text
		}
		assert.Equal(t, long, text)
		assert.Equal(t, format.ReasonWord, v.refused(format.SayMessageGet, format.MessageGetData{Chat: chat, Message: "M", From: 1}), "inside a character")
	})
}

func TestRead_MarksUpToThePlace(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		for i := range 4 {
			a.hub.say("noah", fmt.Sprintf("N%d", i), "x", false)
			a.hub.say("mira", fmt.Sprintf("M%d", i), "x", false)
		}
		_, chat := v.of("Mira")
		assert.Empty(t, v.asks(format.SayChatRead, format.ChatReadData{Chat: chat, Place: 3}))
		assert.EqualValues(t, 1, v.views().Chats[0].Unread)
		assert.EqualValues(t, 4, v.views().Chats[1].Unread)
	})
}

// The owner's words from another device are in the chat once, whatever
// becomes of the answers, and the receipt says so.
func TestWrite_IsDoneOnce(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		word := v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "hello", WrittenAt: 1})
		v.give(v.seal(format.ClassKept, 1, word))
		first := receiptOf(t, v.hears(), word.ID)
		assert.Equal(t, format.OutcomeReceived, first.Outcome)
		from := len(g.sent)
		v.give(v.seal(format.ClassKept, 1, word))
		assert.Contains(t, strings.Join(v.opened(from), ""), first.Message, "while the device may not have it")
		for _, w := range v.hears() {
			assert.NotEqual(t, format.SayReceipt, w.Name, "it is the same receipt")
		}
		word.Received = v.marks.Through
		v.give(v.seal(format.ClassKept, 1, word))
		assert.Equal(t, first, receiptOf(t, v.hears(), word.ID), "and once it had it")
		a.restart()
		v.give(v.seal(format.ClassKept, 1, word))
		require.Len(t, a.hub.wrote(), 1)
		assert.Equal(t, remote.Words{Message: first.Message, Bot: "mira", Text: "hello"}, a.hub.wrote()[0])

		v.numbers[format.ClassKept] = 1
		other := v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "another", WrittenAt: 1})
		v.give(v.seal(format.ClassKept, 1, other))
		for _, w := range v.hears() {
			assert.False(t, w.Answers != nil && *w.Answers == other.ID, "a used number gets no receipt")
		}
		v.give(v.seal(format.ClassKept, 2, word))
		assert.Equal(t, format.ReasonIDUsed, receiptOf(t, v.hears(), word.ID).Reason)
		assert.Len(t, a.hub.wrote(), 1)

		item := v.page(format.ChatGetData{Chat: first.Chat}).Items[0]
		assert.Equal(t, "My phone", item.Device)
		assert.Equal(t, &word.ID, item.SentID)
		_, err := a.db.Exec("UPDATE remote_said SET name = ?", "sk-ant-api03-"+strings.Repeat("Ab3", 30))
		require.NoError(t, err)
		listed := v.page(format.ChatGetData{Chat: first.Chat}).Items
		assert.Equal(t, "[secret]", listed[len(listed)-1].Device)
	})
}

// The app ends, or its database fails, before what a word did is stored.
func TestWrite_NothingIsTakenByHalves(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		_, err := a.db.Exec("CREATE TRIGGER broken BEFORE INSERT ON remote_said BEGIN SELECT RAISE(ABORT, 'broken'); END")
		require.NoError(t, err)
		word := v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "hello", WrittenAt: 1})
		v.give(v.seal(format.ClassKept, 1, word))
		assert.Empty(t, slices.DeleteFunc(v.hears(), func(w format.Word) bool { return w.Name != format.SayReceipt }))
		assert.Empty(t, rows(t, a.db, "remote_used"))
		_, err = a.db.Exec("DROP TRIGGER broken")
		require.NoError(t, err)
		later(time.Minute)
		assert.Equal(t, format.OutcomeReceived, receiptOf(t, v.hears(), word.ID).Outcome)
		assert.Len(t, a.hub.wrote(), 1)
	})
}

// Words wait for a daemon that does not answer and for a number that did
// not come, and begin in their order.
func TestWrite_WaitsForWhatIsMissing(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		first := v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "first", WrittenAt: 1})
		second := v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "second", WrittenAt: 1})
		v.give(v.seal(format.ClassKept, 2, second))
		heard := v.hears()
		assert.Equal(t, format.OutcomeReceived, receiptOf(t, heard, second.ID).Outcome)
		at := slices.IndexFunc(heard, func(w format.Word) bool { return w.Name == format.SayResend })
		require.GreaterOrEqual(t, at, 0)
		assert.Equal(t, []int64{1}, read[format.ResendData](t, heard[at]).Numbers)
		a.restart()
		assert.Empty(t, a.hub.wrote())
		v.give(v.seal(format.ClassKept, 1, first))
		said := []string{}
		for _, w := range a.hub.wrote() {
			said = append(said, w.Text)
		}
		assert.ElementsMatch(t, []string{"first", "second"}, said)

		a.hub.refuseWrite = errorx.New(errorx.KindUnavailable, "away")
		v.numbers[format.ClassKept] = 2
		assert.Equal(t, format.OutcomeReceived, v.keeps(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "third", WrittenAt: 1}).Outcome)
		a.hub.refuseWrite = nil
		a.restart()
		assert.Len(t, a.hub.wrote(), 3)
	})
}

// What the device took back before it began is never done (Section 10.5).
func TestTakeBack_WhatHasNotBegunIsNeverDone(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		takeBack := func(word format.RandomID) format.ReceiptData {
			return v.keeps(format.SayChatTakeBack, format.ChatTakeBackData{Sent: word})
		}
		write := func(text string) format.Word {
			return v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: text, WrittenAt: 1})
		}
		give := func(word format.Word) format.ReceiptData {
			v.hears()
			v.numbers[format.ClassKept]++
			v.give(v.seal(format.ClassKept, v.numbers[format.ClassKept], word))
			return receiptOf(t, v.hears(), word.ID)
		}

		// One that waits for the daemon goes.
		a.hub.refuseWrite = errorx.New(errorx.KindUnavailable, "away")
		waits := write("waits")
		assert.Equal(t, format.OutcomeReceived, give(waits).Outcome)
		assert.Equal(t, format.OutcomeTakenBack, takeBack(waits.ID).Outcome)
		a.hub.refuseWrite = nil
		a.restart()
		assert.Empty(t, a.hub.wrote())

		// One that comes after its taking back is not done, nor is an
		// answer to a card.
		later := write("late")
		assert.Equal(t, format.OutcomeTakenBack, takeBack(later.ID).Outcome)
		press := v.word(format.SayCardAnswer, format.CardAnswerData{Card: "a card"})
		assert.Equal(t, format.OutcomeTakenBack, takeBack(press.ID).Outcome)
		a.restart()
		assert.Equal(t, format.OutcomeTakenBack, give(later).Outcome)
		assert.Equal(t, format.OutcomeTakenBack, give(press).Outcome)
		assert.Empty(t, a.hub.wrote())

		// One that is in its chat is too late to take back.
		begun := write("begun")
		assert.Equal(t, format.OutcomeReceived, give(begun).Outcome)
		require.Len(t, a.hub.wrote(), 1)
		refused := takeBack(begun.ID)
		assert.Equal(t, format.OutcomeRefused, refused.Outcome)
		assert.Equal(t, format.ReasonTooLate, refused.Reason)
	})
}

// A run that ended before it kept that the hub had a word is asked about
// the hub, and a taking back that is kept ends after 8 days.
func TestTakeBack_WhatTheHubTookIsTooLate(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		takeBack := func(word format.RandomID) format.ReceiptData {
			return v.keeps(format.SayChatTakeBack, format.ChatTakeBackData{Sent: word})
		}
		// The hub has the message, though the call that wrote it failed.
		a.hub.onWrite = func(w remote.Words) error {
			a.hub.said[w.Bot] = append(a.hub.said[w.Bot], remote.Message{ID: w.Message, FromOwner: true, At: time.Now(), Text: w.Text, Place: 1})
			return errorx.New(errorx.KindUnavailable, "cut off")
		}
		v.hears()
		v.numbers[format.ClassKept]++
		word := v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "there", WrittenAt: 1})
		v.give(v.seal(format.ClassKept, v.numbers[format.ClassKept], word))
		refused := takeBack(word.ID)
		assert.Equal(t, format.OutcomeRefused, refused.Outcome)
		assert.Equal(t, format.ReasonTooLate, refused.Reason)

		// So is an answer that its card took.
		a.hub.onWrite = nil
		press := format.NewRandomID()
		a.hub.cards = []remote.Waiting{{Key: "c", Kind: "choose", Bot: "mira", State: remote.EntryAnswered, Press: fmt.Sprintf("%s %x", v.ID(), press[:]), At: time.Now()}}
		assert.Equal(t, format.ReasonTooLate, takeBack(press).Reason)

		// Another device's word is none of this one's.
		other := view(t, g, a, format.KindPhone)
		a.hub.refuseWrite = errorx.New(errorx.KindUnavailable, "away")
		a.hub.say("noah", "seen", "seen", false)
		_ = v.keeps(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "mine", WrittenAt: 1})
		v.hears()
		v.numbers[format.ClassKept]++
		mine := v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "kept", WrittenAt: 1})
		v.give(v.seal(format.ClassKept, v.numbers[format.ClassKept], mine))
		assert.Equal(t, format.OutcomeTakenBack, other.keeps(format.SayChatTakeBack, format.ChatTakeBackData{Sent: mine.ID}).Outcome)
		a.hub.refuseWrite = nil
		a.restart()
		assert.Contains(t, textsWritten(a.hub.wrote()), "kept")

		// A taking back is forgotten once no word of its time can come.
		early := format.NewRandomID()
		assert.Equal(t, format.OutcomeTakenBack, takeBack(early).Outcome)
		later(8*24*time.Hour + time.Hour)
		a.restart()
		assert.Equal(t, format.OutcomeTakenBack, takeBack(format.NewRandomID()).Outcome)
		late := v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "long after", WrittenAt: 1})
		late.ID = early
		v.hears()
		v.numbers[format.ClassKept]++
		v.give(v.seal(format.ClassKept, v.numbers[format.ClassKept], late))
		assert.Equal(t, format.OutcomeReceived, receiptOf(t, v.hears(), early).Outcome)
	})
}

func textsWritten(all []remote.Words) []string {
	var texts []string
	for _, one := range all {
		texts = append(texts, one.Text)
	}
	return texts
}

// A number whose word ended is no longer waited for, by its head alone.
func TestEnded_ANumberThatRanOutHoldsNothing(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		lost := v.seal(format.ClassKept, 1, v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "lost", WrittenAt: 1}))
		lost.Ciphertext = nil
		v.numbers[format.ClassKept] = 1
		v.keeps(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "next", WrittenAt: 1})
		g.set(func() { g.ended[a.self(t)] = []format.Envelope{lost} })
		a.restart()
		assert.Empty(t, a.hub.wrote(), "it may still come")
		later(7*24*time.Hour + 6*time.Minute)
		a.restart()
		assert.Len(t, a.hub.wrote(), 1)
	})
}

// A bot that is not shown is one that never was, by its true names too.
func TestHidden_IsAnsweredAsABotThatNeverWas(t *testing.T) {
	const mark = "HIDDENMARK"
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "M0", "hello", false)
		a.hub.say("noah", "SECRETID", mark, false)
		bot, chat := v.of("Noah")
		v.page(format.ChatGetData{Chat: chat})
		_, mira := v.of("Mira")
		a.hub.bots[1].Name = mark
		a.hub.hide("noah", true)
		from := len(g.sent)
		seen := v.views()
		assert.Len(t, seen.Bots, 1)
		assert.Len(t, seen.Chats, 1)
		assert.Len(t, seen.Have, 2)

		for _, ids := range [][2]string{{bot, chat}, {"noah", "noah"}, {"never", "never"}} {
			for _, message := range []string{"SECRETID", "never"} {
				assert.Equal(t, format.ReasonUnknown, v.refused(format.SayChatGet, format.ChatGetData{Chat: ids[1]}))
				assert.Equal(t, format.ReasonUnknown, v.refused(format.SayChatRead, format.ChatReadData{Chat: ids[1], Place: 1}))
				assert.Equal(t, format.ReasonUnknown, v.refused(format.SayMessageGet, format.MessageGetData{Chat: ids[1], Message: message}))
				assert.Equal(t, format.ReasonUnknown, v.refused(format.SayMessageGet, format.MessageGetData{Chat: mira, Message: message}))
				for _, data := range []format.ChatWriteData{{Bot: ids[0], Text: "x"}, {Chat: ids[1], Text: "x"}, {Chat: mira, Text: "x", RepliesTo: message}} {
					assert.Equal(t, format.ReceiptData{Outcome: format.OutcomeRefused, Reason: format.ReasonUnknown}, v.keeps(format.SayChatWrite, data))
				}
			}
		}
		assert.Empty(t, a.hub.wrote())
		for _, raw := range v.opened(from) {
			assert.NotContains(t, raw, mark)
			assert.NotContains(t, raw, "SECRETID")
			assert.NotContains(t, raw, "noah")
		}
		a.hub.hide("noah", false)
		from = len(g.sent)
		again, newChat := v.of(mark)
		assert.NotEqual(t, bot, again, "it is another bot to the devices")
		v.page(format.ChatGetData{Chat: newChat})
		assert.Contains(t, strings.Join(v.opened(from), ""), mark, "control")
	})
}

// opened are the plaintexts of what was sealed to it from an envelope
// on.
func (v *viewer) opened(from int) []string {
	v.t.Helper()
	var all []string
	for _, e := range v.g.sent[from:] {
		if head, _ := format.ReadHead(e); head.To != v.ID() {
			continue
		}
		taken, err := format.Recipient{
			Account: account, Self: v.ID(), List: v.g.list,
			Key:     v.private,
			Numbers: func(format.Hash) *format.Numbers { return nil },
		}.Open(e, time.Now().UnixMilli())
		require.NoError(v.t, err)
		word, err := taken.Word()
		require.NoError(v.t, err)
		raw, err := word.Bytes()
		require.NoError(v.t, err)
		all = append(all, string(raw))
	}
	return all
}

// Where the daemon does not say how it runs the bots, all of them are
// unavailable alike, one that never was too.
func TestShown_AnUnansweredDaemonTellsNothing(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "M", "hello", false)
		bot, chat := v.of("Mira")
		a.hub.refuse = errorx.New(errorx.KindUnavailable, "away")
		assert.Equal(t, format.ReasonUnavailable, v.refused(format.SayViewGet, format.ViewGetData{}))
		for _, ids := range [][2]string{{bot, chat}, {"never", "never"}} {
			assert.Equal(t, format.ReasonUnavailable, v.refused(format.SayChatGet, format.ChatGetData{Chat: ids[1]}))
			v.numbers[format.ClassKept]++
			v.give(v.seal(format.ClassKept, v.numbers[format.ClassKept], v.word(format.SayChatWrite, format.ChatWriteData{Bot: ids[0], Text: "x"})))
			assert.Empty(t, v.hears(), "what is kept waits")
		}
		a.hub.refuse = nil
		again, _ := v.of("Mira")
		assert.Equal(t, bot, again, "nothing was withdrawn")
	})
}

// A receipt that names what is withdrawn is taken back under its number,
// and one that is given again names it no longer.
func TestHidden_ItsReceiptsAreTakenBack(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("noah", "N", "hello", false)
		bot, chat := v.of("Noah")
		word := v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "x"})
		v.give(v.seal(format.ClassKept, 1, word))
		from := len(g.sent)
		a.hub.hide("noah", true)
		a.restart()
		v.give(v.seal(format.ClassKept, 1, word))
		all := v.opened(from)
		assert.NotEmpty(t, slices.DeleteFunc(slices.Clone(all), func(raw string) bool {
			return !strings.Contains(raw, `"`+format.SayTakenBack+`"`)
		}))
		again := false
		for _, raw := range all {
			if strings.Contains(raw, `"`+format.SayErase+`"`) {
				continue
			}
			again = again || strings.Contains(raw, `"`+format.SayReceipt+`"`)
			assert.NotContains(t, raw, chat)
			assert.NotContains(t, raw, a.hub.wrote()[0].Message)
		}
		assert.True(t, again)
	})
}

func TestHidden_IsWithdrawnWithoutBeingAskedFor(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Noah")
		v.hears()
		a.hub.hide("noah", true)
		later(time.Hour)
		heard := v.hears()
		require.Len(t, heard, 1)
		assert.Equal(t, []format.ItemRef{{Kind: "bot", ID: bot}}, slices.DeleteFunc([]format.ItemRef(read[format.EraseData](t, heard[0]).Items), func(one format.ItemRef) bool { return one.Kind != "bot" }))
	})
}

func TestErase_IsSaidUntilItIsDone(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("noah", "N", "hello", false)
		bot, chat := v.of("Noah")
		a.hub.refuseWrite = errorx.New(errorx.KindUnavailable, "away")
		sent := v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "waits", WrittenAt: 1})
		v.give(v.seal(format.ClassKept, 1, sent))
		v.hears()
		a.hub.refuseWrite = nil
		a.hub.hide("noah", true)
		erases := func() []format.EraseData {
			var all []format.EraseData
			for _, w := range v.hears() {
				if w.Name == format.SayErase {
					all = append(all, read[format.EraseData](t, w))
				}
			}
			return all
		}
		a.restart()
		said := erases()
		require.NotEmpty(t, said)
		assert.ElementsMatch(t, []format.ItemRef{{Kind: "bot", ID: bot}, {Kind: "chat", ID: chat}}, said[0].Items)
		assert.Equal(t, []format.RandomID{sent.ID}, said[0].Undelivered, "with what is deleted")
		assert.Empty(t, a.hub.wrote())
		a.restart()
		require.NotEmpty(t, erases(), "at each connection")

		number := v.marks.Latest
		v.numbers[format.ClassKept] = 1
		v.keepsNothing(format.SayErased, format.ErasedData{Number: number - 1})
		a.restart()
		said = erases()
		require.NotEmpty(t, said, "an earlier one was carried out")
		assert.Len(t, said[0].Items, 2)
		number = v.marks.Latest
		v.keepsNothing(format.SayErased, format.ErasedData{Number: number})
		a.restart()
		assert.Empty(t, erases())
	})
}

// keepsNothing says a kept word that gets no receipt.
func (v *viewer) keepsNothing(name string, data any) {
	v.t.Helper()
	v.numbers[format.ClassKept]++
	v.give(v.seal(format.ClassKept, v.numbers[format.ClassKept], v.word(name, data)))
}

func TestReceive_AKeyThatIsGoneIsToldAndSealedAnew(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		word := v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "hello", WrittenAt: 1})
		old := v.seal(format.ClassKept, 1, word)
		later(7*24*time.Hour + time.Hour)
		a.restart()
		fresh := v.seal(format.ClassKept, 2, v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "to the old key", WrittenAt: 1}))
		_ = fresh
		v.at = time.Now().UnixMilli()
		late := v.sealTo(2, 1, word)
		later(9 * 24 * time.Hour)
		v.at = 0
		_, _ = old, late
		gone := v.sealTo(2, 1, word)
		v.give(gone)
		heard := v.hears()
		at := slices.IndexFunc(heard, func(w format.Word) bool {
			return w.Name == format.SayResend && read[format.ResendData](t, w).OldKey > 0
		})
		require.GreaterOrEqual(t, at, 0)
		told := read[format.ResendData](t, heard[at])
		assert.EqualValues(t, 2, told.OldKey)
		assert.Equal(t, g.documents[a.self(t)], *told.KeyDocument)
		assert.Empty(t, a.hub.wrote())
		v.give(v.seal(format.ClassKept, 1, word))
		assert.Len(t, a.hub.wrote(), 1)
	})
}

// sealTo is seal to the key the PC had when it was approved.
func (v *viewer) sealTo(key, number int64, word format.Word) format.Envelope {
	v.t.Helper()
	to := v.host.self(v.t)
	device, _ := v.g.list.Device(to)
	document, err := format.NextKeyDocument(device.KeyDocument, device.KeyDocument, account, device)
	require.NoError(v.t, err)
	raw, err := word.Bytes()
	require.NoError(v.t, err)
	at := time.Now().UnixMilli()
	head := format.Head{
		Account: account, At: at, Class: format.ClassKept, From: v.ID(), To: to, Key: key, Number: number,
		Suite: format.SuiteAES, Until: at + time.Hour.Milliseconds(),
	}
	head.List, _ = v.g.list.Newest()
	aes, ok := document.KeyFor(format.SuiteAES)
	require.True(v.t, ok)
	sealed, err := format.Seal(head, raw, aes.Key, v.identity)
	require.NoError(v.t, err)
	return sealed
}

func TestReceive_AnUnknownEntryStopsAndNamesTheDevice(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		v.list = &format.Hash{1}
		v.give(v.seal(format.ClassLive, 1, v.word(format.SayViewGet, format.ViewGetData{})))
		status := a.status(t)
		assert.Equal(t, remote.StoppedEntry, status.Stopped)
		assert.Equal(t, v.ID(), status.By)
		assert.Zero(t, g.connected())
		a.restart()
		assert.Equal(t, remote.StoppedEntry, a.status(t).Stopped)
		assert.ErrorIs(t, a.Remove(t.Context(), a.self(t)), remote.ErrStopped, "nothing else is done meanwhile")
		require.NoError(t, a.Remove(t.Context(), v.ID()))
		synctest.Wait()
		assert.Empty(t, a.status(t).Stopped)
		assert.True(t, a.status(t).Connected)
	})
}

// From a removal on nothing is opened of the device or sealed to it, and
// each other device is told of it.
func TestRemoved_IsAnsweredNothing(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		second := view(t, g, a, format.KindPhone)
		bot, _ := v.of("Mira")
		last := v.seal(format.ClassKept, 1, v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "late", WrittenAt: 1}))
		second.hears()
		require.NoError(t, a.Remove(t.Context(), v.ID()))
		synctest.Wait()
		from := len(g.sent)
		v.give(last)
		assert.Empty(t, a.hub.wrote())
		for _, e := range g.sent[from+1:] {
			head, _ := format.ReadHead(e)
			assert.NotEqual(t, v.ID(), head.To)
		}
		heard := second.hears()
		at := slices.IndexFunc(heard, func(w format.Word) bool { return w.Name == format.SayListConfirmed })
		require.GreaterOrEqual(t, at, 0)
		newest, _ := g.list.Newest()
		assert.Equal(t, newest, read[format.ListConfirmedData](t, heard[at]).Entry)
	})
}

// What a removed device wrote and what waits for a number that never
// came does not begin by the removal, and nothing is kept of the device.
func TestRemoved_ItsWaitingWordsDoNotBegin(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		v.give(v.seal(format.ClassKept, 2, v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "held", WrittenAt: 1})))
		require.NotEmpty(t, rows(t, a.db, "remote_used"))
		require.NoError(t, a.Remove(t.Context(), v.ID()))
		a.restart()
		assert.Empty(t, a.hub.wrote())
		assert.Empty(t, rows(t, a.db, "remote_used", "remote_chats", "remote_items", "remote_outbox"))
		var kept int
		require.NoError(t, a.db.QueryRow("SELECT count(*) FROM remote_said WHERE body <> ''").Scan(&kept))
		assert.Zero(t, kept)
	})
}

func TestReceive_LiveNumbersHoldAcrossARestart(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		again := v.seal(format.ClassLive, 1, v.word(format.SayViewGet, format.ViewGetData{}))
		v.give(again)
		assert.NotEmpty(t, v.hears())
		a.restart()
		v.hears()
		v.give(again)
		assert.Empty(t, v.hears())
	})
}

func TestSend_TimesAndNumbersRise(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		v.keeps(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "x", WrittenAt: 1})
		a.restart()
		v.views()
		var last int64
		numbers := map[string]string{}
		for _, e := range g.sent {
			head, _ := format.ReadHead(e)
			if head.To != v.ID() {
				continue
			}
			assert.Greater(t, head.At, last)
			last = head.At
			if head.Class != format.ClassKept {
				key := fmt.Sprint(head.Class, head.Number)
				assert.NotContains(t, numbers, key)
				numbers[key] = ""
			}
		}

		// The clock was a year ahead as the last ones were sealed.
		v.hears()
		early := v.word(format.SayViewGet, format.ViewGetData{})
		v.keeps(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "y", WrittenAt: 1})
		_, err := a.db.Exec("UPDATE remote_peers SET sent_at = sent_at + ?", (365 * 24 * time.Hour).Milliseconds())
		require.NoError(t, err)
		_, err = a.db.Exec("UPDATE remote_outbox SET until = until + ?", (365 * 24 * time.Hour).Milliseconds())
		require.NoError(t, err)
		from := len(g.sent)
		v.numbers[format.ClassLive]++
		v.give(v.seal(format.ClassLive, v.numbers[format.ClassLive], early))
		kept := 0
		for _, e := range g.sent[from+1:] {
			head, _ := format.ReadHead(e)
			assert.LessOrEqual(t, head.At, time.Now().UnixMilli()+1000)
			if head.Class == format.ClassKept {
				kept++
				assert.LessOrEqual(t, head.Until, time.Now().Add(7*24*time.Hour+time.Second).UnixMilli())
			}
		}
		assert.NotZero(t, kept, "what was not taken is sealed anew")
	})
}

func TestBrowser_IsServedOnlyWhereThatIsOn(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "M", "hello", false)
		assert.Equal(t, format.ReasonWebOff, v.refused(format.SayViewGet, format.ViewGetData{}))
		assert.Equal(t, format.ReasonWebOff, v.keeps(format.SayChatWrite, format.ChatWriteData{Bot: "x", Text: "x"}).Reason)
		require.NoError(t, a.ServeWeb(t.Context(), true))
		_, chat := v.of("Mira")
		assert.Len(t, v.page(format.ChatGetData{Chat: chat}).Items, 1)

		opened := func() {
			v.numbers[format.ClassLatest]++
			e := v.seal(format.ClassLatest, v.numbers[format.ClassLatest], v.word(format.SayOpened, nil))
			v.give(e)
		}
		later(29 * 24 * time.Hour)
		opened()
		later(29 * 24 * time.Hour)
		a.restart()
		assert.Len(t, v.page(format.ChatGetData{Chat: chat}).Items, 1)
		later(24 * time.Hour)
		a.restart()
		assert.Equal(t, format.ReasonReleased, v.refused(format.SayViewGet, format.ViewGetData{}))
		opened()
		assert.Equal(t, format.ReasonReleased, v.refused(format.SayViewGet, format.ViewGetData{}), "it is not taken back")
	})
}

func TestBrowser_ThatNeverSaidOpenedIsVoidAfter30Days(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		later(30*24*time.Hour - time.Hour)
		assert.NotEmpty(t, v.views().Bots)
		later(time.Hour)
		assert.Equal(t, format.ReasonReleased, v.refused(format.SayViewGet, format.ViewGetData{}))
	})
}

func TestBrowser_IsRefusedWhileTheClocksAreApart(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		g.set(func() { g.skew = -31 * 24 * time.Hour })
		a.restart()
		assert.True(t, a.status(t).ClockWrong)
		assert.Equal(t, format.ReasonClock, v.refused(format.SayViewGet, format.ViewGetData{}))
		g.set(func() { g.skew = 0 })
		a.restart()
		assert.False(t, a.status(t).ClockWrong)
		assert.NotEmpty(t, v.views().Bots)
	})
}

func TestBrowser_IsGivenSoManyMessages(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		for i := range 50 {
			a.hub.say("mira", fmt.Sprint("M", i), "x", false)
		}
		_, chat := v.of("Mira")
		// The list gave the last one.
		given := 1
		ask := func() bool {
			answers := v.asks(format.SayChatGet, format.ChatGetData{Chat: chat, Limit: 49})
			require.Len(t, answers, 1)
			if answers[0].Name == format.SayRefused {
				assert.Equal(t, format.ReasonLimit, read[format.RefusedData](t, answers[0]).Reason)
				return false
			}
			given += len(read[format.ChatPageData](t, answers[0]).Items)
			return true
		}
		all := func() {
			for range 20 {
				if !ask() {
					return
				}
			}
		}
		all()
		require.Equal(t, 500, given)
		later(59 * time.Minute)
		a.restart()
		assert.False(t, ask(), "a restart gives no more")
		later(time.Minute)
		for hour := range 3 {
			all()
			require.Equal(t, 1000+500*hour, given)
			later(time.Hour + time.Second)
		}
		assert.False(t, ask(), "2,000 in 24 hours")
		later(21 * time.Hour)
		assert.True(t, ask())
	})
}

// Nothing is sealed to a browser that did not ask in the last 5 minutes,
// but for what it is to delete.
func TestBrowser_IsSentNothingItDidNotAskFor(t *testing.T) {
	with(t, format.KindBrowser, func(t *testing.T, g *garam, a *pc, v *viewer) {
		require.NoError(t, a.ServeWeb(t.Context(), true))
		bot, _ := v.of("Mira")
		v.keeps(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "x"})
		later(6 * time.Minute)
		v.hears()
		from := v.read
		a.restart()
		v.hears()
		for _, e := range g.sent[from:] {
			head, _ := format.ReadHead(e)
			assert.NotEqual(t, v.ID(), head.To)
		}
		a.hub.hide("mira", true)
		other := view(t, g, a, format.KindPhone)
		other.views()
		all := strings.Join(v.opened(v.read), "\n")
		assert.Contains(t, all, `"`+format.SayTakenBack+`"`, "a receipt that waited names the bot no longer")
		assert.Equal(t, []string{format.SayErase}, v.names())
	})
}

// What has the form of a secret, and what this PC keeps for itself, is
// in nothing that leaves.
func TestWhatLeaves_HoldsNoSecret(t *testing.T) {
	const token = "ghp_0123456789abcdefghijklmnopqrstuvwxyzAB"
	block := "-----BEGIN PRIVATE KEY-----\nMARKINBLOCK\n-----END PRIVATE KEY-----"
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		a.hub.say("mira", "M0", "use "+token+" and\n"+block+"\nthen PLAINMARK", false)
		a.hub.bots[0].Name = "Mira " + token
		bot, chat := v.of("Mira [secret]")
		page := v.page(format.ChatGetData{Chat: chat})
		assert.Equal(t, "use [secret] and\n[secret]\nthen PLAINMARK", *page.Items[0].Text)
		v.asks(format.SayMessageGet, format.MessageGetData{Chat: chat, Message: "M0"})
		v.keeps(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "WRITTENMARK"})
		all := strings.Join(v.opened(0), "\n")
		for _, e := range g.sent {
			all += string(e.Head)
		}
		assert.Contains(t, all, "PLAINMARK", "control")
		assert.NotContains(t, all, token)
		assert.NotContains(t, all, "MARKINBLOCK")
		for ref, value := range a.ring.values {
			raw, err := base64.RawURLEncoding.DecodeString(string(value))
			require.NoError(t, err)
			for _, form := range []string{string(value), base64.StdEncoding.EncodeToString(raw), hex.EncodeToString(raw)} {
				assert.NotContains(t, all, form, ref)
			}
		}
		for _, mark := range []string{"PLAINMARK", "WRITTENMARK", token} {
			assert.NotContains(t, a.log.String(), mark)
		}
	})
}

func TestWords_ThatAreNotServedAreRefused(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayWorkStop, format.WorkStopData{Work: "x"}))
		assert.Equal(t, format.ReasonUnknown, v.refused(format.SayStepsGet, format.StepsGetData{Work: "x"}))
		assert.Equal(t, format.ReasonUnknown, v.keeps(format.SayCardAnswer, format.CardAnswerData{Card: "x", Digest: "x", Action: "decline"}).Reason)
		assert.Equal(t, format.ReasonUnknownWord, v.refused("files.get", nil))
		assert.Equal(t, format.ReasonUnknownWord, v.keeps("files.put", nil).Reason)
		assert.Equal(t, format.ReasonWord, v.refused(format.SayView, format.ViewData{Page: 1, Pages: 1}), "a viewer may not say it")
	})
}

// Which bots leave the PC is decided in one place: package remote asks
// the hub of them in serve alone, and of all else through what it
// answers.
func TestHub_IsReachedThroughWhatIsShownAlone(t *testing.T) {
	files := token.NewFileSet()
	packages, err := parser.ParseDir(files, ".", nil, 0) //nolint:staticcheck // one package without its types
	require.NoError(t, err)
	in := map[string]int{}
	for _, file := range packages["remote"].Files {
		for _, d := range file.Decls {
			f, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if s, ok := n.(*ast.SelectorExpr); ok && s.Sel.Name == "hub" {
					in[f.Name.Name]++
				}
				return true
			})
		}
	}
	assert.Equal(t, map[string]int{
		"serve": 2, "conversations": 1, "changes": 1, "messages": 1, "write": 1, "markRead": 1, "forgetSaid": 1,
		"entries": 1, "waits": 1, "card": 1, "under": 1, "answer": 1,
		"works": 1, "worksOf": 1, "pressed": 1, "stepsOf": 1, "stopWork": 1, "lastChange": 1,
	}, in)
}

// A screen lock takes the keyring along on some PCs: what comes
// meanwhile stays with garam until the keys can be read.
func TestReceive_WhatComesWhileTheKeyringIsLockedIsKept(t *testing.T) {
	with(t, format.KindPhone, func(t *testing.T, g *garam, a *pc, v *viewer) {
		bot, _ := v.of("Mira")
		sealed := v.seal(format.ClassKept, 1, v.word(format.SayChatWrite, format.ChatWriteData{Bot: bot, Text: "while locked", WrittenAt: 1}))
		a.ring.refuseWith(remote.ErrKeyringLocked)

		v.give(sealed)
		later(time.Minute)

		assert.Empty(t, a.hub.wrote())
		g.set(func() { assert.Len(t, g.waiting[a.self(t)], 1, "garam still has it") })

		a.ring.refuseWith(nil)
		later(time.Minute)

		require.Len(t, a.hub.wrote(), 1)
		assert.Equal(t, "while locked", a.hub.wrote()[0].Text)
		g.set(func() { assert.Empty(t, g.waiting[a.self(t)]) })
	})
}
