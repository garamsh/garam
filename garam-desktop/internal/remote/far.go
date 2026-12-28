package remote

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// This file is this PC as a device that uses the bots of its owner's other
// PCs. What those say is held in memory alone and asked for anew by a run
// that begins, but for what was said from here and is not yet among a
// chat's items there.

const (
	// askApart is the least time between two requests for the same thing,
	// and askWait how long an answer is awaited before another is made.
	askApart = 2 * time.Second
	askWait  = 10 * time.Second
)

// ErrNoHost is a PC that is not in the list, or runs no bots.
var ErrNoHost = errorx.New(errorx.KindNotFound, "that PC is not one of the list")

// WroteState is how far what was said to another PC is.
type WroteState string

// The states of what was said from here.
const (
	WroteWaiting     WroteState = "waiting"
	WroteReceived    WroteState = "received"
	WroteTakenBack   WroteState = "taken_back"
	WroteRefused     WroteState = "refused"
	WroteUndelivered WroteState = "undelivered"
)

// ErrTooLong is a text that does not fit in one word (Section 10.5).
var ErrTooLong = errorx.New(errorx.KindInvalidArgument, "the text is too long to be sent")

// How much of what another PC says is held, so that one that says too
// much, or never ends, takes no more.
const (
	// mostPages is how many pages one view may have.
	mostPages = 64
	mostBots  = 200
	mostChats = 1000
	// mostListed is the entries, and the works, of the lists (Section 12).
	mostListed = 50
	// mostHeldItems is how many items of one chat are held, the latest.
	mostHeldItems = 2000
	// mostText is how long a message is read on to, in bytes.
	mostText = 1 << 20
	// erasedFor is how long what an erase named is remembered (Section
	// 10.8).
	erasedFor = 8 * 24 * time.Hour
)

// Wrote is what the owner said from this PC to another and that its chat
// there does not show: words, or a press on a card. At is in
// milliseconds.
type Wrote struct {
	ID format.RandomID
	// Host is the PC it was said to, and PC the name it had then.
	Host                        format.Hash
	PC                          string
	Bot, Chat, Card, Pick, Text string
	State                       WroteState
	Reason                      format.Reason
	At                          int64
}

// Answered is what a receipt said of a word of this PC's.
type Answered struct {
	Word    format.RandomID
	Outcome string
	Reason  format.Reason
}

// Far is another PC of the owner's, as it said last.
type Far struct {
	ID   format.Hash
	Name string
	On   bool
	// At is when it said what follows, zero until it answered.
	At      time.Time
	Bots    []format.Bot
	Chats   []format.Chat
	Entries []format.WaitingEntry
	Works   []format.Work
}

// FarChat is a chat of another PC as far as it is held.
type FarChat struct {
	// Items are the oldest first, without a gap up to the latest. Older
	// says that there are more before them.
	Items []format.Item
	Older bool
	Works []format.Work
	// Wrote is what was said from here that Items do not show.
	Wrote []Wrote
}

// far is what is held of one PC.
type far struct {
	on bool
	// number is the last view all pages of which came, nil for none.
	number *int64
	at     int64
	bots   map[string]format.Bot
	chats  map[string]format.Chat
	// entries and works are those of the lists, by their IDs.
	entries map[string]format.WaitingEntry
	works   map[string]format.Work

	// putting is the view being put together.
	putting putting
	// live is the highest live number that came of it, and stale says
	// that a view may have been lost since the whole was asked for.
	live  int64
	stale bool
	// asked is when the whole was asked for and has not come.
	asked time.Time
	read  map[string]*farChat

	// sealed is the time of the envelope each thing held came in, erased
	// that of the erase that named a thing, and erasedAll that of the last
	// that named all (Section 10.8).
	sealed, erased map[format.ItemRef]int64
	erasedAll      int64
}

type putting struct {
	number int64
	whole  bool
	pages  map[int64]bool
	given  map[string]map[string]bool
	gone   []format.ItemRef
}

// farChat is one chat that was opened.
type farChat struct {
	// items are the items by their IDs, a line under its place.
	items map[string]format.Item
	// held is the change up to which every item is held, nil until the
	// latest page came.
	held *int64
	// asked is the chat.get whose answer is awaited, askedOlder that of
	// what is before floor, and behind says that what changed comes page by
	// page.
	asked, askedOlder format.RandomID
	askedAt           time.Time
	behind            bool
	// floor is the lowest place up to which nothing is missing, nil where
	// the chat is held from its first item.
	floor *int64
	// stale says that a page may have been lost.
	stale bool
	works []format.Work
	// sealed is the time of the envelope each item came in.
	sealed map[string]int64
}

func newFar() *far {
	return &far{
		bots: map[string]format.Bot{}, chats: map[string]format.Chat{}, entries: map[string]format.WaitingEntry{},
		works: map[string]format.Work{}, read: map[string]*farChat{},
		sealed: map[format.ItemRef]int64{}, erased: map[format.ItemRef]int64{},
	}
}

// hosts are the PCs of the list that this one asks.
func (d device) hosts() map[format.Hash]format.Device {
	hosts := map[format.Hash]format.Device{}
	self, ok := d.self()
	if !ok || !self.Role.Views() {
		return hosts
	}
	for _, id := range d.list.Devices() {
		if one, ok := d.list.Reachable(id); ok && id != d.Device && one.Kind == format.KindPC && one.Role.Hosts() {
			hosts[id] = one
		}
	}
	return hosts
}

func (s *service) far(id format.Hash) *far {
	if s.fars[id] == nil {
		s.fars[id] = newFar()
	}
	return s.fars[id]
}

// hosting is the PC this one is, with the host of id. change is held.
func (s *service) hosting(ctx context.Context, id format.Hash) (device, *far, error) {
	d, err := s.viewing(ctx)
	if err != nil {
		return device{}, nil, err
	}
	if _, ok := d.hosts()[id]; !ok {
		delete(s.fars, id)
		return device{}, nil, ErrNoHost
	}
	return d, s.far(id), nil
}

// viewing is the device this PC is, for what it holds of other PCs. That
// is forgotten where remote use ends, and kept where it could only not be
// read for now. change is held.
func (s *service) viewing(ctx context.Context) (device, error) {
	d, err := s.active(ctx)
	if none(err) || errors.Is(err, ErrStopped) || errors.Is(err, ErrSignedOut) {
		clear(s.fars)
	}
	return d, err
}

// Fars implements Service.
func (s *service) Fars(ctx context.Context) ([]Far, error) {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.viewing(ctx)
	if err != nil {
		return nil, err
	}
	hosts := d.hosts()
	maps.DeleteFunc(s.fars, func(id format.Hash, _ *far) bool { _, ok := hosts[id]; return !ok })
	var all []Far
	for _, id := range d.list.Devices() {
		of, ok := hosts[id]
		if !ok {
			continue
		}
		held := s.far(id)
		one := Far{
			ID: id, Name: of.Name, On: held.on,
			Bots:    sorted(held.bots, func(a, b format.Bot) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) }),
			Chats:   sorted(held.chats, func(a, b format.Chat) int { return cmp.Compare(a.ID, b.ID) }),
			Entries: sorted(held.entries, func(a, b format.WaitingEntry) int { return cmp.Or(cmp.Compare(b.At, a.At), cmp.Compare(a.ID, b.ID)) }),
			Works: sorted(held.works, func(a, b format.Work) int {
				return cmp.Or(cmp.Compare(b.StartedAt, a.StartedAt), cmp.Compare(a.ID, b.ID))
			}),
		}
		if held.number != nil {
			one.At = time.UnixMilli(held.at)
		}
		all = append(all, one)
	}
	return all, nil
}

func sorted[T any](all map[string]T, by func(a, b T) int) []T {
	return slices.SortedFunc(maps.Values(all), by)
}

// ShowFars implements Service.
func (s *service) ShowFars(ctx context.Context) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.viewing(ctx)
	if err != nil {
		return err
	}
	s.shown = s.now()
	for id := range d.hosts() {
		held := s.far(id)
		if held.number == nil || held.stale {
			s.askFar(ctx, d, id, held)
		}
		if err := s.say(ctx, d, id, format.SayViewOpen, nil, format.ViewGetData{After: held.number}); err != nil {
			return err
		}
	}
	return nil
}

// askFar asks a PC for the whole of its lists, unless that was asked for
// a moment ago or is awaited.
func (s *service) askFar(ctx context.Context, d device, id format.Hash, held *far) {
	wait := askApart
	if held.number == nil {
		wait = askWait
	}
	if !held.asked.IsZero() && s.now().Sub(held.asked).Abs() < wait {
		return
	}
	held.asked, held.stale = s.now(), false
	if err := s.say(ctx, d, id, format.SayViewGet, nil, format.ViewGetData{}); err != nil {
		s.log.InfoContext(ctx, "another PC was not asked for its lists", "of", id, "err", err)
	}
}

// present takes that another device came to garam or left it.
func (s *service) present(ctx context.Context, p Presence) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.active(ctx)
	if none(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, ok := d.hosts()[p.Device]; !ok {
		return nil
	}
	held := s.far(p.Device)
	if held.on == p.On {
		return nil
	}
	held.on = p.On
	if p.On {
		// What it said meanwhile was lost.
		held.forgetNumber()
		s.askFar(ctx, d, p.Device, held)
		// A list that shows is said again, so that changes come from now on.
		if !s.shown.IsZero() && s.now().Sub(s.shown).Abs() < openFor {
			if err := s.say(ctx, d, p.Device, format.SayViewOpen, nil, format.ViewGetData{}); err != nil {
				return err
			}
		}
		if err := s.flush(ctx, d, p.Device); err != nil {
			return err
		}
	}
	s.farChanged()
	return nil
}

func (h *far) forgetNumber() {
	h.number, h.asked, h.live, h.stale = nil, time.Time{}, 0, false
	h.putting = putting{}
	for _, one := range h.read {
		one.stale, one.askedAt = true, time.Time{}
	}
}

func (s *service) farChanged() {
	if s.changed != nil {
		s.changed()
	}
}

// heardFar takes a live word of a PC this one asks. A gap in their numbers
// is how a lost view shows.
func (s *service) heardFar(ctx context.Context, h *heard) error {
	id := h.from.ID()
	if _, ok := h.d.hosts()[id]; !ok {
		return nil
	}
	held := s.far(id)
	var view format.ViewData
	if h.word.Name == format.SayView {
		if err := h.word.Read(&view); err != nil {
			return err
		}
	}
	if h.head.Class == format.ClassLive {
		last, number := held.live, h.head.Number
		held.live = max(last, number)
		// A whole view from its first page holds what was lost before it.
		if (h.word.Name != format.SayView || !view.Whole || view.Page != 1) && last > 0 && number > last+1 {
			held.stale = true
			for _, one := range held.read {
				one.stale, one.askedAt = true, time.Time{}
			}
			s.askFar(ctx, h.d, id, held)
		}
	}
	switch h.word.Name {
	case format.SayView:
		if view.Whole {
			held.asked = time.Time{}
		}
		if held.take(view, h.head.At) {
			s.farChanged()
		}
	case format.SayChatPage:
		var page format.ChatPageData
		if err := h.word.Read(&page); err != nil {
			return err
		}
		s.tookPage(ctx, h, held, page)
		s.farChanged()
	case format.SayMessagePart:
		var part format.MessagePartData
		if err := h.word.Read(&part); err != nil {
			return err
		}
		if chat := held.read[part.Chat]; chat != nil && !held.gone(h.head.At, "message", part.Message) && s.takePart(ctx, h.d, id, chat, part) {
			s.farChanged()
		}
	}
	return nil
}

// gone says whether an erase named a thing that was sealed at sealed.
func (h *far) gone(sealed int64, kind, id string) bool {
	at, named := h.erased[format.ItemRef{Kind: kind, ID: id}]
	return sealed <= h.erasedAll || named && sealed <= at
}

func (h *far) entryGone(sealed int64, one format.WaitingEntry) bool {
	return h.gone(sealed, "card", one.ID) || h.gone(sealed, "task", one.ID) || h.gone(sealed, "meeting", one.ID) ||
		h.gone(sealed, "bot", one.Bot) || h.gone(sealed, "chat", one.Chat)
}

// put keeps one thing of a list, and no new one past twice the limit, so
// that a view that never ends takes no more.
func put[T any](h *far, held map[string]T, kind, id string, one T, limit int, sealed int64) {
	if _, ok := held[id]; !ok && len(held) >= 2*limit {
		return
	}
	held[id] = one
	h.sealed[format.ItemRef{Kind: kind, ID: id}] = sealed
}

// keepTo drops what is past the limit, the last by the order first.
func keepTo[T any](held map[string]T, limit int, order func(a, b T) int) {
	if len(held) <= limit {
		return
	}
	ids := slices.SortedFunc(maps.Keys(held), func(a, b string) int { return cmp.Or(order(held[a], held[b]), cmp.Compare(a, b)) })
	for _, id := range ids[limit:] {
		delete(held, id)
	}
}

// take takes one page of a view that came sealed at sealed. It answers
// false for one of a view older than what is held, and for one that does
// not yet end it.
func (h *far) take(data format.ViewData, sealed int64) bool {
	if sealed <= h.erasedAll || data.Pages < 1 || data.Pages > mostPages || data.Page < 1 || data.Page > data.Pages ||
		h.number != nil && data.Number < *h.number && data.At <= h.at {
		return false
	}
	p := &h.putting
	if p.pages == nil || data.Number != p.number || data.Whole != p.whole {
		*p = putting{number: data.Number, whole: data.Whole, pages: map[int64]bool{}, given: map[string]map[string]bool{}}
	}
	give := func(kind, id string) {
		if p.given[kind] == nil {
			p.given[kind] = map[string]bool{}
		}
		p.given[kind][id] = true
	}
	for _, one := range data.Bots {
		give("bot", one.ID)
		if !h.gone(sealed, "bot", one.ID) {
			put(h, h.bots, "bot", one.ID, one, mostBots, sealed)
		}
	}
	for _, one := range data.Chats {
		give("chat", one.ID)
		if !h.gone(sealed, "chat", one.ID) && !slices.ContainsFunc(one.Bots, func(bot string) bool { return h.gone(sealed, "bot", bot) }) {
			put(h, h.chats, "chat", one.ID, one, mostChats, sealed)
		}
	}
	for _, one := range data.Entries {
		give("entry", one.ID)
		if !h.entryGone(sealed, one) {
			put(h, h.entries, "entry", one.ID, one, mostListed, sealed)
		}
	}
	for _, one := range data.Works {
		give("work", one.ID)
		if !h.gone(sealed, "work", one.ID) && !h.gone(sealed, "bot", one.Bot) && !h.gone(sealed, "chat", one.Chat) {
			put(h, h.works, "work", one.ID, one, mostListed, sealed)
		}
	}
	if !p.pages[data.Page] {
		p.gone = append(p.gone, data.Gone[:min(len(data.Gone), mostChats)]...)
		p.pages[data.Page] = true
	}
	// A view with a page missing deletes nothing.
	if int64(len(p.pages)) < data.Pages {
		return false
	}
	if data.Whole {
		maps.DeleteFunc(h.bots, func(id string, _ format.Bot) bool { return !p.given["bot"][id] })
		maps.DeleteFunc(h.chats, func(id string, _ format.Chat) bool { return !p.given["chat"][id] })
		maps.DeleteFunc(h.entries, func(id string, _ format.WaitingEntry) bool { return !p.given["entry"][id] })
		maps.DeleteFunc(h.works, func(id string, _ format.Work) bool { return !p.given["work"][id] })
	}
	for _, one := range p.gone {
		h.drop(one, sealed)
	}
	keepTo(h.bots, mostBots, func(a, b format.Bot) int { return cmp.Compare(a.Name, b.Name) })
	keepTo(h.chats, mostChats, func(a, b format.Chat) int { return cmp.Compare(a.ID, b.ID) })
	keepTo(h.entries, mostListed, func(a, b format.WaitingEntry) int { return cmp.Compare(b.At, a.At) })
	keepTo(h.works, mostListed, func(a, b format.Work) int { return cmp.Compare(b.StartedAt, a.StartedAt) })
	maps.DeleteFunc(h.sealed, func(of format.ItemRef, _ int64) bool {
		var held bool
		switch of.Kind {
		case "bot":
			_, held = h.bots[of.ID]
		case "chat":
			_, held = h.chats[of.ID]
		case "work":
			_, held = h.works[of.ID]
		default:
			_, held = h.entries[of.ID]
		}
		return !held
	})
	number := data.Number
	h.number, h.at = &number, data.At
	h.putting = putting{}
	return true
}

// drop deletes one thing and what is only of it, but for what was sealed
// after at.
func (h *far) drop(one format.ItemRef, at int64) {
	older := func(kind, id string) bool { return h.sealed[format.ItemRef{Kind: kind, ID: id}] <= at }
	entries := func(of func(format.WaitingEntry) bool) {
		maps.DeleteFunc(h.entries, func(id string, e format.WaitingEntry) bool { return of(e) && older("entry", id) })
	}
	works := func(of func(format.Work) bool) {
		maps.DeleteFunc(h.works, func(id string, w format.Work) bool { return of(w) && older("work", id) })
	}
	switch one.Kind {
	case "bot":
		for id, chat := range h.chats {
			if slices.Contains(chat.Bots, one.ID) {
				h.drop(format.ItemRef{Kind: "chat", ID: id}, at)
			}
		}
		if older("bot", one.ID) {
			delete(h.bots, one.ID)
		}
		entries(func(e format.WaitingEntry) bool { return e.Bot == one.ID })
		works(func(w format.Work) bool { return w.Bot == one.ID })
	case "chat":
		if older("chat", one.ID) {
			delete(h.chats, one.ID)
		}
		if chat := h.read[one.ID]; chat != nil {
			maps.DeleteFunc(chat.items, func(key string, _ format.Item) bool { return chat.sealed[key] <= at })
			if len(chat.items) == 0 && older("chat", one.ID) {
				delete(h.read, one.ID)
			}
		}
		entries(func(e format.WaitingEntry) bool { return e.Chat == one.ID })
		works(func(w format.Work) bool { return w.Chat == one.ID })
	case "message":
		for _, chat := range h.read {
			if chat.sealed[one.ID] <= at {
				delete(chat.items, one.ID)
			}
		}
	case "work":
		if older("work", one.ID) {
			delete(h.works, one.ID)
		}
	default:
		if older("entry", one.ID) {
			delete(h.entries, one.ID)
		}
	}
}

// erase does what an erase sealed at at says of what is held, and
// remembers it for what comes late.
func (h *far) erase(data format.EraseData, at int64) {
	maps.DeleteFunc(h.erased, func(_ format.ItemRef, then int64) bool { return at-then > erasedFor.Milliseconds() })
	items := data.Items
	if data.All {
		h.erasedAll = max(h.erasedAll, at)
		items = nil
		for id := range h.chats {
			items = append(items, format.ItemRef{Kind: "chat", ID: id})
		}
		for id := range h.read {
			items = append(items, format.ItemRef{Kind: "chat", ID: id})
		}
		for id := range h.bots {
			items = append(items, format.ItemRef{Kind: "bot", ID: id})
		}
		for id := range h.entries {
			items = append(items, format.ItemRef{Kind: "card", ID: id})
		}
		for id := range h.works {
			items = append(items, format.ItemRef{Kind: "work", ID: id})
		}
		// The next list is asked for whole. Whether that PC is on stays.
		h.number, h.asked, h.stale, h.putting = nil, time.Time{}, false, putting{}
	}
	for _, one := range items {
		if !data.All {
			h.erased[one] = max(h.erased[one], at)
		}
		h.drop(one, at)
	}
}

func itemKey(one format.Item) string {
	if one.ID != "" {
		return one.ID
	}
	return "line " + strconv.FormatInt(one.Place, 10)
}

// tookPage takes a chat.page.
func (s *service) tookPage(ctx context.Context, h *heard, held *far, page format.ChatPageData) {
	chat := held.read[page.Chat]
	if chat == nil || held.gone(h.head.At, "chat", page.Chat) {
		return
	}
	if chat.sealed == nil {
		chat.sealed = map[string]int64{}
	}
	var mine []format.RandomID
	for _, item := range page.Items[:min(len(page.Items), pageItems)] {
		if held.gone(h.head.At, "message", item.ID) {
			continue
		}
		key := itemKey(item)
		old, ok := chat.items[key]
		if !ok || old.Change <= item.Change {
			// What was read on of a text that did not change stays.
			if ok && old.Text != nil && item.Text != nil && old.TextBytes == item.TextBytes && len(*old.Text) > len(*item.Text) && (*old.Text)[:len(*item.Text)] == *item.Text {
				item.Text = old.Text
			}
			chat.items[key], chat.sealed[key] = item, h.head.At
		}
		if item.SentID != nil {
			mine = append(mine, *item.SentID)
		}
	}
	for _, id := range page.Gone[:min(len(page.Gone), pageItems)] {
		delete(chat.items, id)
	}
	chat.works = page.Works[:min(len(page.Works), mostListed)]
	if len(mine) > 0 {
		if err := s.repository.Shown(ctx, h.d.Folder, h.from.ID(), mine); err != nil {
			s.log.WarnContext(ctx, "what another PC shows is still kept here", "err", err)
		}
	}
	answers := func(id format.RandomID) bool { return h.word.Answers != nil && *h.word.Answers == id }
	switch {
	case answers(chat.askedOlder):
		chat.askedOlder = format.RandomID{}
		chat.reach(page)
	case answers(chat.asked):
		chat.asked, chat.askedAt = format.RandomID{}, time.Time{}
		// More of a latest page is what came before it.
		if chat.behind && page.More {
			// The host names the change of the last one, also of one that is
			// gone.
			change := page.Change
			chat.held = &change
			s.getFar(ctx, h.d, h.from.ID(), page.Chat, chat)
			return
		}
		if !chat.behind {
			chat.reach(page)
		}
		chat.behind, chat.stale = false, false
		change := page.Change
		chat.held = &change
	// Past a page that may be lost nothing more counts as held.
	case chat.held != nil && !chat.behind && !chat.stale && page.Change > *chat.held:
		change := page.Change
		chat.held = &change
	}
	chat.trim()
}

// trim drops the earliest items past the most that are held.
func (c *farChat) trim() {
	if len(c.items) <= mostHeldItems {
		return
	}
	keys := slices.SortedFunc(maps.Keys(c.items), func(a, b string) int { return cmp.Compare(c.items[b].Place, c.items[a].Place) })
	for _, key := range keys[mostHeldItems:] {
		delete(c.items, key)
		delete(c.sealed, key)
	}
	low := c.items[keys[mostHeldItems-1]].Place
	c.floor = &low
}

// reach takes how far back a latest or an older page reaches.
func (c *farChat) reach(page format.ChatPageData) {
	c.floor = nil
	if !page.More || len(page.Items) == 0 {
		return
	}
	low := slices.MinFunc(page.Items, func(a, b format.Item) int { return cmp.Compare(a.Place, b.Place) }).Place
	c.floor = &low
}

// takePart puts a part of a cut text at its end, and asks for the next.
func (s *service) takePart(ctx context.Context, d device, to format.Hash, chat *farChat, part format.MessagePartData) bool {
	item, ok := chat.items[part.Message]
	// One that does not go on where the held text ends is dropped.
	if !ok || item.Text == nil || int64(len(*item.Text)) != part.From || part.Text == "" ||
		part.From+int64(len(part.Text)) > min(item.TextBytes, mostText) {
		return false
	}
	text := *item.Text + part.Text
	item.Text = &text
	chat.items[part.Message] = item
	if int64(len(text)) < min(item.TextBytes, mostText) {
		s.getRest(ctx, d, to, part.Chat, item)
	}
	return true
}

func (s *service) getRest(ctx context.Context, d device, to format.Hash, chat string, item format.Item) {
	data := format.MessageGetData{Chat: chat, Message: item.ID, From: int64(len(*item.Text))}
	if err := s.say(ctx, d, to, format.SayMessageGet, nil, data); err != nil {
		s.log.InfoContext(ctx, "the rest of a text was not asked for", "err", err)
	}
}

// getFar asks for what of a chat changed, or for its latest page.
func (s *service) getFar(ctx context.Context, d device, to format.Hash, id string, chat *farChat) {
	if !chat.askedAt.IsZero() && s.now().Sub(chat.askedAt).Abs() < askWait {
		return
	}
	word, err := format.NewWord(format.SayChatGet, nil, format.ChatGetData{Chat: id, After: chat.held})
	if err != nil {
		s.log.WarnContext(ctx, "a chat of another PC was not asked for", "err", err)
		return
	}
	chat.asked, chat.askedAt, chat.behind = word.ID, s.now(), chat.held != nil
	if err := s.sayWord(ctx, d, to, word); err != nil {
		s.log.InfoContext(ctx, "a chat of another PC was not asked for", "err", err)
	}
}

// OpenFar implements Service.
func (s *service) OpenFar(ctx context.Context, host format.Hash, id, bot string) (FarChat, error) {
	s.change.Lock()
	defer s.change.Unlock()
	d, held, err := s.hosting(ctx, host)
	if err != nil {
		return FarChat{}, err
	}
	// A chat not begun has nothing to ask for.
	if id == "" {
		return s.farChatOf(ctx, d, host, id, bot, &farChat{})
	}
	chat := held.read[id]
	if chat == nil {
		chat = &farChat{items: map[string]format.Item{}}
		held.read[id] = chat
	}
	if chat.held == nil || chat.stale {
		s.getFar(ctx, d, host, id, chat)
	}
	if err := s.say(ctx, d, host, format.SayChatOpen, nil, format.ChatOpenData{Chat: id, After: chat.held}); err != nil {
		return FarChat{}, err
	}
	return s.farChatOf(ctx, d, host, id, bot, chat)
}

// Held implements Service.
func (s *service) Held(ctx context.Context, host format.Hash, id, bot string) (FarChat, error) {
	s.change.Lock()
	defer s.change.Unlock()
	d, held, err := s.hosting(ctx, host)
	if err != nil {
		return FarChat{}, err
	}
	chat := held.read[id]
	if chat == nil {
		chat = &farChat{}
	}
	return s.farChatOf(ctx, d, host, id, bot, chat)
}

// farChatOf is the chat id of the bot bot, "" for one not begun.
func (s *service) farChatOf(ctx context.Context, d device, host format.Hash, id, bot string, chat *farChat) (FarChat, error) {
	out := FarChat{Older: chat.floor != nil && len(chat.items) < mostHeldItems, Works: slices.Clone(chat.works)}
	shown := map[format.RandomID]bool{}
	for _, one := range chat.items {
		if one.SentID != nil {
			shown[*one.SentID] = true
		}
		if chat.floor == nil || one.Place >= *chat.floor {
			out.Items = append(out.Items, one)
		}
	}
	slices.SortFunc(out.Items, func(a, b format.Item) int { return cmp.Compare(a.Place, b.Place) })
	wrote, err := s.wrote(ctx, d, host)
	if err != nil {
		return FarChat{}, err
	}
	for _, one := range wrote {
		// One that began a chat names its bot alone, and is of that bot's.
		of := id != "" && one.Chat == id || one.Chat == "" && one.Bot != "" && one.Bot == bot
		if !shown[one.ID] && of {
			out.Wrote = append(out.Wrote, one)
		}
	}
	return out, nil
}

// wrote is what was said to a PC, after what waited too long is set
// apart.
func (s *service) wrote(ctx context.Context, d device, host format.Hash) ([]Wrote, error) {
	if err := s.age(ctx); err != nil {
		return nil, err
	}
	return s.repository.Wrote(ctx, d.Folder, host)
}

// age sets apart what no PC took in its time and deletes what was kept
// long enough.
func (s *service) age(ctx context.Context) error {
	return s.repository.Age(ctx, s.now().UnixMilli(), sentFor)
}

// Lost implements Service.
func (s *service) Lost(ctx context.Context) ([]Wrote, error) {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.viewing(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.age(ctx); err != nil {
		return nil, err
	}
	all, err := s.repository.Lost(ctx, d.Folder)
	if err != nil {
		return nil, err
	}
	hosts := d.hosts()
	return slices.DeleteFunc(all, func(one Wrote) bool {
		held := s.fars[one.Host]
		if _, ok := hosts[one.Host]; !ok || held == nil {
			return false
		}
		// One whose chat or bot still shows is said there.
		if one.Chat != "" {
			_, there := held.chats[one.Chat]
			return there
		}
		_, there := held.bots[one.Bot]
		return there
	}), nil
}

// ForgetLost implements Service.
func (s *service) ForgetLost(ctx context.Context, id format.RandomID) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.viewing(ctx)
	if err != nil {
		return err
	}
	if err := s.repository.ForgetLost(ctx, d.Folder, id); err != nil {
		return err
	}
	s.farChanged()
	return nil
}

// OlderFar implements Service.
func (s *service) OlderFar(ctx context.Context, host format.Hash, id string) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, held, err := s.hosting(ctx, host)
	if err != nil {
		return err
	}
	chat := held.read[id]
	if chat == nil || chat.floor == nil {
		return nil
	}
	word, err := format.NewWord(format.SayChatGet, nil, format.ChatGetData{Chat: id, Before: chat.floor})
	if err != nil {
		return err
	}
	chat.askedOlder = word.ID
	return s.sayWord(ctx, d, host, word)
}

// RestFar implements Service.
func (s *service) RestFar(ctx context.Context, host format.Hash, id, message string) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, held, err := s.hosting(ctx, host)
	if err != nil {
		return err
	}
	if chat := held.read[id]; chat != nil {
		if item, ok := chat.items[message]; ok && item.Text != nil && int64(len(*item.Text)) < item.TextBytes {
			s.getRest(ctx, d, host, id, item)
		}
	}
	return nil
}

// ReadFar implements Service.
func (s *service) ReadFar(ctx context.Context, host format.Hash, id string, place int64) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, _, err := s.hosting(ctx, host)
	if err != nil {
		return err
	}
	return s.say(ctx, d, host, format.SayChatRead, nil, format.ChatReadData{Chat: id, Place: place})
}

// WriteFar implements Service.
func (s *service) WriteFar(ctx context.Context, host format.Hash, chat, bot, text string) (format.RandomID, error) {
	// A chat that is begun has no ID yet, and is named by its bot.
	data := format.ChatWriteData{Chat: chat, Text: text, WrittenAt: s.now().UnixMilli()}
	if chat == "" {
		data.Bot = bot
	}
	return s.writeFar(ctx, host, format.SayChatWrite, data, Wrote{Bot: data.Bot, Chat: chat, Text: text, At: data.WrittenAt})
}

// AnswerFar implements Service.
func (s *service) AnswerFar(ctx context.Context, host format.Hash, card, digest, pick string) error {
	var chat string
	s.change.Lock()
	if held := s.fars[host]; held != nil {
		chat = held.entries[card].Chat
	}
	s.change.Unlock()
	data := format.CardAnswerData{Card: card, Digest: digest, Action: "accept", Pick: pick}
	_, err := s.writeFar(ctx, host, format.SayCardAnswer, data, Wrote{Chat: chat, Card: card, Pick: pick, At: s.now().UnixMilli()})
	return err
}

func (s *service) writeFar(ctx context.Context, host format.Hash, name string, data any, w Wrote) (format.RandomID, error) {
	s.change.Lock()
	defer s.change.Unlock()
	d, _, err := s.hosting(ctx, host)
	if err != nil {
		return format.RandomID{}, err
	}
	word, err := format.NewWord(name, nil, data)
	if err != nil {
		return format.RandomID{}, err
	}
	// Room is left for the two numbers each word carries as it is sent.
	sized := word
	sized.Received, sized.Oldest = math.MaxInt64, math.MaxInt64
	if _, err := sized.Bytes(); errors.Is(err, format.ErrSize) {
		return format.RandomID{}, ErrTooLong
	}
	w.ID, w.PC = word.ID, d.hosts()[host].Name
	// It ends by when it was written, not by when it is first sent.
	queued := Queued{ID: word.ID, Name: name, Data: json.RawMessage(word.Data), Until: w.At + sentFor.Milliseconds()}
	if err := s.repository.Write(ctx, d.Folder, host, queued, w); err != nil {
		return format.RandomID{}, err
	}
	s.farChanged()
	return word.ID, s.flush(ctx, d, host)
}

// TakeBackFar implements Service.
func (s *service) TakeBackFar(ctx context.Context, host format.Hash, of format.RandomID) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, _, err := s.hosting(ctx, host)
	if err != nil {
		return err
	}
	word, err := format.NewWord(format.SayChatTakeBack, nil, format.ChatTakeBackData{Sent: of})
	if err != nil {
		return err
	}
	wrote, err := s.wrote(ctx, d, host)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(wrote, func(w Wrote) bool { return w.ID == of })
	if i < 0 || wrote[i].State != WroteWaiting {
		return nil
	}
	queued := Queued{ID: word.ID, Name: format.SayChatTakeBack, Data: json.RawMessage(word.Data), Until: wrote[i].At + sentFor.Milliseconds()}
	if err := s.repository.WriteTakeBack(ctx, d.Folder, host, queued, of); err != nil {
		return err
	}
	return s.flush(ctx, d, host)
}

// eraseFar deletes what a PC says it serves this one no more, and tells it
// so.
func (s *service) eraseFar(ctx context.Context, h *heard) error {
	id := h.from.ID()
	if _, ok := h.d.hosts()[id]; !ok {
		return nil
	}
	var data format.EraseData
	if err := h.word.Read(&data); err != nil {
		return err
	}
	// The words are set apart before anything is deleted (Section 10.8).
	if err := s.repository.Undelivered(ctx, h.d.Folder, id, data.Undelivered); err != nil {
		return err
	}
	s.far(id).erase(data, h.head.At)
	raw, err := json.Marshal(format.ErasedData{Number: h.head.Number})
	if err != nil {
		return errorx.Wrap(err, "write what was deleted", errorx.KindInternal)
	}
	if err := s.repository.Queue(ctx, h.d.Folder, id, Queued{ID: format.NewRandomID(), Name: format.SayErased, Data: raw}); err != nil {
		return err
	}
	s.farChanged()
	return s.flush(ctx, h.d, id)
}

// receiptFar is what a PC says became of a word of this one's.
func (s *service) receiptFar(h *heard) error {
	id := h.from.ID()
	if _, ok := h.d.hosts()[id]; !ok || h.word.Answers == nil {
		return nil
	}
	var data format.ReceiptData
	if err := h.word.Read(&data); err != nil {
		return err
	}
	h.took.Answered = &Answered{Word: *h.word.Answers, Outcome: data.Outcome, Reason: data.Reason}
	// The card as it now stands, ahead of the next view.
	if held := s.fars[id]; held != nil && data.Entry != nil {
		if _, ok := held.entries[data.Entry.ID]; ok {
			held.entries[data.Entry.ID] = *data.Entry
		}
	}
	s.farChanged()
	return nil
}
