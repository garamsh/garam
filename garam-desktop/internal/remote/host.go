package remote

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	format "github.com/garamsh/garam/lib/remote"
)

const (
	// pageItems is how many messages a page of a chat has (Section 12),
	// and textBytes how much of each.
	pageItems = 50
	textBytes = 16384
	// previewBytes is how much of a chat's last message a list shows.
	previewBytes = 300
	// changesAtOnce is how many changes are read of the hub at a time.
	changesAtOnce = 500
	// resendEvery is how often a device is sent again what it missed.
	resendEvery = time.Minute
)

// errLater is a word that this PC cannot do yet, as the bots' daemon does
// not answer.
var errLater = errors.New("the word waits")

// keptWord does what a kept word asks and writes its receipt into h. All
// of it is stored at once.
func (s *service) keptWord(ctx context.Context, h *heard, id format.RandomID) error {
	if h.word.Name == format.SayChatWrite || h.word.Name == format.SayCardAnswer {
		// What the device took back is not done, though it comes later
		// (Section 10.5).
		state, err := s.repository.Word(ctx, h.d.Folder, h.from.ID(), id)
		if err != nil {
			return err
		}
		if state.TakenBack {
			return h.receipt(id, format.ReceiptData{Outcome: format.OutcomeTakenBack})
		}
	}
	switch h.word.Name {
	case format.SayErased:
		var data format.ErasedData
		if err := h.word.Read(&data); err != nil {
			return err
		}
		h.took.Erased = data.Number
		return nil
	case format.SayChatWrite:
		answer, err := s.write(ctx, h, id)
		if away(err) {
			h.took.Said = nil
			return errLater
		}
		if err != nil {
			h.took.Said = nil
			answer = format.ReceiptData{Outcome: format.OutcomeRefused, Reason: refusedFor(err)}
		}
		return h.receipt(id, answer)
	case format.SayCardAnswer:
		answer, names, err := s.press(ctx, h, id)
		if away(err) {
			return errLater
		}
		if err != nil {
			answer.Outcome, answer.Reason = format.OutcomeRefused, refusedFor(err)
		}
		if err := h.receipt(id, answer); err != nil {
			return err
		}
		h.took.Receipt.Names = names
		return nil
	case format.SayChatTakeBack:
		return s.takeBackWord(ctx, h, id)
	case format.SayReceipt:
		return s.receiptFar(h)
	case format.SayLetter:
		return h.receipt(id, format.ReceiptData{Outcome: format.OutcomeRefused, Reason: format.ReasonUnavailable})
	}
	return nil
}

// takeBackWord takes back a word of the device's that has not begun:
// one that waits to go into its chat, or one that has not come.
func (s *service) takeBackWord(ctx context.Context, h *heard, id format.RandomID) error {
	var data format.ChatTakeBackData
	if err := h.word.Read(&data); err != nil {
		return h.receipt(id, format.ReceiptData{Outcome: format.OutcomeRefused, Reason: refusedFor(err)})
	}
	state, err := s.repository.Word(ctx, h.d.Folder, h.from.ID(), data.Sent)
	if err != nil {
		return err
	}
	reached, err := s.reached(ctx, h, data.Sent, state)
	if away(err) {
		return errLater
	}
	if err != nil {
		return err
	}
	if reached {
		return h.receipt(id, format.ReceiptData{Outcome: format.OutcomeRefused, Reason: format.ReasonTooLate})
	}
	h.took.TakeBack = &data.Sent
	return h.receipt(id, format.ReceiptData{Outcome: format.OutcomeTakenBack})
}

// reached says whether a word of the device's has begun. A run that ended
// between the hub taking it and this PC keeping that it did left it as one
// that waits, so the hub is asked.
func (s *service) reached(ctx context.Context, h *heard, word format.RandomID, state WordState) (bool, error) {
	switch {
	case state.TakenBack || state.Said == SaidUndelivered:
		return false, nil
	case state.Used && state.Said != SaidWaiting:
		return true, nil
	}
	v, err := s.serve(ctx, h.d)
	if err != nil {
		return false, err
	}
	if state.Said != SaidWaiting {
		// A press that is held goes to its card before its number is used.
		return v.pressed(ctx, pressOf(h.from, word))
	}
	found, err := v.messages(ctx, ChatRef{ID: state.Chat, Bot: state.Bot}, []string{state.Message})
	// Where its bot is shown no more, nothing says that it did not begin.
	if errors.Is(err, ErrNoBot) {
		return true, nil
	}
	return len(found) > 0, err
}

// write takes the owner's words to one of their chats. They are in the
// receipt's transaction, and go into the chat after it.
func (s *service) write(ctx context.Context, h *heard, id format.RandomID) (format.ReceiptData, error) {
	v, err := s.serve(ctx, h.d)
	if err != nil {
		return format.ReceiptData{}, err
	}
	var data format.ChatWriteData
	if err := h.word.Read(&data); err != nil {
		return format.ReceiptData{}, err
	}
	of, err := v.addressed(data.Bot, data.Chat)
	if err != nil {
		return format.ReceiptData{}, err
	}
	if strings.TrimSpace(data.Text) == "" {
		return format.ReceiptData{}, format.ErrWord
	}
	if data.RepliesTo != "" {
		if _, err := s.told(ctx, h, v, of, data.RepliesTo); err != nil {
			return format.ReceiptData{}, err
		}
	}
	message := newMessage()
	h.took.Said = &Said{
		Words:  Words{Message: message, Chat: of.ID, Bot: of.Bot, Text: data.Text, RepliesTo: data.RepliesTo},
		Device: h.from.ID(), Name: h.from.Name, Number: h.head.Number, Word: id,
	}
	return format.ReceiptData{Outcome: format.OutcomeReceived, Chat: v.names.Chat[of.ID], Message: message}, nil
}

// pressOf names one press on a device by the word that has it.
func pressOf(from format.Device, id format.RandomID) string {
	return fmt.Sprintf("%s %x", from.ID(), id[:])
}

// press answers a card as the device says, and tells how the card then
// stands, also where the answer is refused as the card is another by now.
// An answer that was given and whose receipt was not stored comes again
// and is told by its press. names are the bots that the answer tells of
// besides the card's own.
func (s *service) press(ctx context.Context, h *heard, id format.RandomID) (answer format.ReceiptData, names []string, err error) {
	v, err := s.serve(ctx, h.d)
	if err != nil {
		return format.ReceiptData{}, nil, err
	}
	var data format.CardAnswerData
	if err := h.word.Read(&data); err != nil {
		return format.ReceiptData{}, nil, err
	}
	card, err := v.card(ctx, data.Card)
	if err != nil {
		return format.ReceiptData{}, nil, err
	}
	press := Press{
		Card: card.of.Key, Bot: card.of.Bot, Digest: data.Digest, Action: data.Action, Pick: data.Pick, Words: data.Words,
		Device: h.from.Name, ID: pressOf(h.from, id),
	}
	// The chat and the names have a receipt that still waits taken back
	// with each bot it tells of.
	stands := func(card entry, err error) (format.ReceiptData, []string, error) {
		return format.ReceiptData{Outcome: format.OutcomeReceived, Chat: v.names.Chat[card.of.Chat], Entry: &card.data}, card.of.Also, err
	}
	switch {
	case !slices.Contains(answered, card.of.Kind):
		return format.ReceiptData{}, nil, ErrAnswerHere
	case card.of.Press == press.ID:
		return stands(card, nil)
	case card.data.State != EntryOpen || card.data.Digest != data.Digest:
		return stands(card, ErrCardChanged)
	case !card.data.Here:
		return format.ReceiptData{}, nil, ErrAnswerHere
	}
	refused := v.answer(ctx, press)
	if refused != nil && !errors.Is(refused, ErrCardChanged) {
		return format.ReceiptData{}, nil, refused
	}
	if card, err = v.card(ctx, data.Card); err != nil {
		return format.ReceiptData{Outcome: format.OutcomeReceived}, nil, refused
	}
	return stands(card, refused)
}

// told is a message of a chat that the device was told of.
func (s *service) told(ctx context.Context, h *heard, v served, of ChatRef, message string) (Message, error) {
	items, err := s.repository.Items(ctx, h.d.Folder, h.from.ID(), of.ID, ItemQuery{Message: message, Limit: 1})
	if err != nil {
		return Message{}, err
	}
	if len(items) == 0 {
		return Message{}, ErrNoBot
	}
	found, err := v.messages(ctx, of, []string{message})
	if err != nil {
		return Message{}, err
	}
	one, ok := found[message]
	if !ok {
		return Message{}, ErrNoBot
	}
	return one, nil
}

// answer does what a live or latest word asks. A request that is not
// served is answered with why, and what is not this PC's to answer with
// nothing.
func (s *service) answer(ctx context.Context, h *heard, id *format.RandomID, refused error) error {
	if refused == nil {
		refused = s.request(ctx, h, *id)
	}
	if refused == nil || id == nil {
		return nil
	}
	if self, _ := h.d.self(); !self.Role.Hosts() || !h.from.Role.Views() {
		return nil
	}
	reason := refusedFor(refused)
	if reason == format.ReasonUnavailable {
		s.log.InfoContext(ctx, "a device's request was not answered", "word", h.word.Name, "err", refused)
	}
	return s.say(ctx, h.d, h.from.ID(), format.SayRefused, id, format.RefusedData{Reason: reason})
}

func (s *service) request(ctx context.Context, h *heard, id format.RandomID) error {
	if h.from.Kind == format.KindPC {
		if err := s.heardFar(ctx, h); err != nil {
			return err
		}
	}
	switch h.word.Name {
	case format.SayErase:
		return s.eraseFar(ctx, h)
	case format.SayAck:
		return nil
	case format.SayResend:
		return s.resend(ctx, h)
	case format.SayViewGet:
		_, err := s.view(ctx, h, &id, nil)
		return err
	case format.SayViewOpen:
		return s.openView(ctx, h, id)
	case format.SayChatGet:
		_, _, err := s.page(ctx, h, id)
		return err
	case format.SayChatOpen:
		return s.openChat(ctx, h, id)
	case format.SayChatRead:
		return s.read(ctx, h)
	case format.SayMessageGet:
		return s.part(ctx, h, id)
	case format.SaySendOpen:
		return s.openSend(ctx, h, id)
	case format.SaySendAnswer:
		return s.answerSend(ctx, h, id)
	case format.SayStepsGet:
		return s.steps(ctx, h, id)
	case format.SayWorkStop:
		return s.stop(ctx, h, id)
	}
	return nil
}

// resend seals again what a device misses. To a newer key, where it gives
// one, goes the last word to delete too, since the device may have been
// sent that for the key it no longer has (Section 9.4).
func (s *service) resend(ctx context.Context, h *heard) error {
	var data format.ResendData
	if err := h.word.Read(&data); err != nil {
		return err
	}
	fresh := false
	if data.KeyDocument != nil {
		held := h.d.document(h.from.ID(), h.from)
		next, err := format.NextKeyDocument(held, *data.KeyDocument, h.d.Account, h.from)
		if err != nil {
			s.log.WarnContext(ctx, "a device's key document was refused", "device", h.from.ID(), "err", err)
			return nil
		}
		one := Document{Device: h.from.ID(), Signed: *data.KeyDocument, Published: true}
		if err := s.repository.KeepDocument(ctx, h.d.Folder, one); err != nil {
			return err
		}
		fresh = !bytes.Equal(held.Document, data.KeyDocument.Document)
		h.d.documents[one.Device] = one
		_, key, err := format.ChooseKey(h.from, next)
		if err != nil {
			return err
		}
		if key.Number == data.OldKey {
			// Sealed to it once more, it would be asked for once more.
			s.log.WarnContext(ctx, "a device lacks its newest key", "device", h.from.ID())
			return nil
		}
	}
	// Each asks for much work, and nothing is lost where it is asked for
	// again: a connection sends all of it.
	if now := s.now(); fresh || now.Sub(s.resent[h.from.ID()]).Abs() >= resendEvery {
		s.resent[h.from.ID()] = now
		s.again(h.from.ID(), data.Numbers)
	}
	if data.KeyDocument != nil {
		peer, err := s.repository.Peer(ctx, h.d.Folder, h.from.ID())
		if err != nil {
			return err
		}
		if peer.Erase > 0 {
			if err := s.erase(ctx, h.d, h.from.ID()); err != nil {
				return err
			}
		}
	}
	return s.flush(ctx, h.d, h.from.ID())
}

// view gives all that a device may keep of the bots and their chats, in
// answer to answers. One that answers nothing is not sent where it would
// say what the view of the digest last said. It returns its digest.
func (s *service) view(ctx context.Context, h *heard, answers *format.RandomID, last []byte) ([]byte, error) {
	v, err := s.serve(ctx, h.d)
	if err != nil {
		return nil, err
	}
	chats, err := v.conversations(ctx)
	if err != nil {
		return nil, err
	}
	var parts []func(*format.ViewData)
	add := func(part func(*format.ViewData)) { parts = append(parts, part) }
	have := func(kind, id string) {
		add(func(p *format.ViewData) { p.Have = append(p.Have, format.ItemRef{Kind: kind, ID: id}) })
	}
	// Counted as told of them from now on.
	told, err := s.follows(ctx, h, v, v.chats...)
	if err != nil {
		return nil, err
	}
	for _, bot := range v.bots {
		state := bot.State
		for _, work := range bot.Works {
			// A work of what stays on this PC is none to the device.
			knows, err := s.repository.ToldOf(ctx, h.d.Folder, h.from.ID(), work.Chat, []string{work.Message})
			if err != nil {
				return nil, err
			}
			if knows[work.Message] {
				state = "working"
			}
		}
		one := format.Bot{ID: v.names.Bot[bot.ID], Name: conceal(bot.Name), Look: bot.Look, State: state, Space: bot.Space}
		add(func(p *format.ViewData) { p.Bots = append(p.Bots, one) })
		have("bot", one.ID)
	}
	for _, chat := range chats {
		of := ChatRef{ID: chat.Chat, Bot: chat.Bot}
		last, err := s.preview(ctx, h, v, of)
		if err != nil {
			return nil, err
		}
		unread, err := s.repository.ToldOf(ctx, h.d.Folder, h.from.ID(), chat.Chat, chat.Unread)
		if err != nil {
			return nil, err
		}
		// A name says what was said in the chat, so it is told where the
		// bot was shown as it was given, and names no hidden bot.
		title := chat.Name
		if title != "" && (!madeShown(v.names.Spans[chat.Bot], chat.NamedAt, v.at) || v.namesHidden(title)) {
			title = ""
		}
		if title == "" {
			title = v.name(chat.Bot)
		}
		one := format.Chat{
			ID: v.names.Chat[chat.Chat], Title: conceal(title), Bots: []string{v.names.Bot[chat.Bot]},
			Further: chat.Chat != chat.Bot,
			Change:  told[chat.Chat].Change, Unread: int64(len(unread)), Archived: chat.Archived, Last: last,
		}
		add(func(p *format.ViewData) { p.Chats = append(p.Chats, one) })
		have("chat", one.ID)
	}
	entries, err := v.entries(ctx)
	if err != nil {
		return nil, err
	}
	total := int64(len(entries))
	for i, one := range entries {
		// A chat that the view does not list is none to the device.
		if !slices.ContainsFunc(chats, func(c Conversation) bool { return v.names.Chat[c.Chat] == one.data.Chat }) {
			one.data.Chat = ""
		}
		if i < mostEntries {
			given := one.given(h.from)
			add(func(p *format.ViewData) { p.Entries = append(p.Entries, given) })
		}
		// Also one that is not given now may be kept from before.
		have(one.kind, one.data.ID)
	}
	works, err := s.inHand(ctx, h, v, chats)
	if err != nil {
		return nil, err
	}
	worksTotal := int64(len(works))
	for i, one := range works {
		if i < mostWorks {
			add(func(p *format.ViewData) { p.Works = append(p.Works, one) })
		}
		have("work", one.ID)
	}
	pages := viewPages(parts)
	said, err := json.Marshal(pages)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(said)
	if answers == nil && bytes.Equal(sum[:], last) {
		return last, nil
	}
	number := s.rising()
	for i, page := range pages {
		page.Number, page.Whole, page.At = number, true, h.took.Now
		page.Page, page.Pages = int64(i+1), int64(len(pages))
		page.EntriesTotal, page.WorksTotal = &total, &worksTotal
		if err := s.say(ctx, h.d, h.from.ID(), format.SayView, answers, page); err != nil {
			return nil, err
		}
	}
	return sum[:], nil
}

// preview is the beginning of the last message of a chat that the device
// was told of, nil for none.
func (s *service) preview(ctx context.Context, h *heard, v served, of ChatRef) (*format.Preview, error) {
	id, err := s.last(ctx, h, of.ID, nil)
	if errors.Is(err, ErrNoBot) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	found, err := v.messages(ctx, of, []string{id})
	if err != nil {
		return nil, err
	}
	message, there := found[id]
	if !there {
		return nil, nil
	}
	text, _ := cut(conceal(message.Text), previewBytes)
	return &format.Preview{Text: text, At: message.At.UnixMilli()}, nil
}

func (v served) name(bot string) string {
	at := slices.IndexFunc(v.bots, func(b Bot) bool { return b.ID == bot })
	if at < 0 {
		return ""
	}
	return v.bots[at].Name
}

// viewPages puts parts into as few pages as hold them.
func viewPages(parts []func(*format.ViewData)) []format.ViewData {
	pages := []format.ViewData{{}}
	for _, part := range parts {
		last := &pages[len(pages)-1]
		grown := *last
		part(&grown)
		if !fits(grown) && (len(last.Bots) > 0 || len(last.Chats) > 0 || len(last.Entries) > 0 || len(last.Works) > 0 || len(last.Have) > 0) {
			var next format.ViewData
			part(&next)
			pages = append(pages, next)
			continue
		}
		*last = grown
	}
	return pages
}

// rising is a number above every one it gave before, also before a
// restart: it follows the clock. change is held.
func (s *service) rising() int64 {
	s.numbered = max(s.numbered+1, s.now().UnixMilli())
	return s.numbered
}

// room is what is left of a word for its data beside its frame.
const room = format.MaxWord - 1024

func fits(data any) bool {
	raw, err := json.Marshal(data)
	return err == nil && len(raw) <= room
}

// follows gives a device its own numbers of what changed in each chat,
// and answers how far they reach, by the chat's ID.
func (s *service) follows(ctx context.Context, h *heard, v served, chats ...ChatRef) (map[string]Told, error) {
	folder, to := h.d.Folder, h.from.ID()
	ids := make([]string, len(chats))
	for i, of := range chats {
		ids[i] = of.ID
	}
	told, err := s.repository.Chats(ctx, folder, to, ids)
	if err != nil {
		return nil, err
	}
	// Chats are kept together, some changes at a time.
	var pending []Numbering
	held, changed := 0, false
	keep := func() error {
		if len(pending) == 0 {
			return nil
		}
		err := s.repository.Number(ctx, folder, to, pending)
		pending, held, changed = nil, 0, true
		return err
	}
	for _, of := range chats {
		var all []MessageChange
		through := told[of.ID].Through
		for more := true; more; {
			var changes []MessageChange
			changes, through, more, err = v.changes(ctx, of, through, changesAtOnce)
			if err != nil {
				return nil, err
			}
			all = append(all, changes...)
		}
		if through == told[of.ID].Through {
			continue
		}
		// The new ones take their places in the order of the hub's. How far
		// they reach is kept with the last of them: one that is numbered
		// already keeps its place.
		slices.SortStableFunc(all, func(a, b MessageChange) int { return cmp.Compare(a.Place, b.Place) })
		for len(all) > changesAtOnce {
			pending = append(pending, Numbering{Chat: of.ID, Changes: all[:changesAtOnce]})
			all = all[changesAtOnce:]
			if err := keep(); err != nil {
				return nil, err
			}
		}
		pending = append(pending, Numbering{Chat: of.ID, Changes: all, Through: through})
		if held += len(all); held >= changesAtOnce {
			if err := keep(); err != nil {
				return nil, err
			}
		}
	}
	if err := keep(); err != nil || !changed {
		return told, err
	}
	return s.repository.Chats(ctx, folder, to, ids)
}

// page answers a page of a chat, and says which chat it was.
func (s *service) page(ctx context.Context, h *heard, id format.RandomID) (format.ChatPageData, ChatRef, error) {
	v, err := s.serve(ctx, h.d)
	if err != nil {
		return format.ChatPageData{}, ChatRef{}, err
	}
	var data format.ChatGetData
	if err := h.word.Read(&data); err != nil {
		return format.ChatPageData{}, ChatRef{}, err
	}
	of, err := v.addressed("", data.Chat)
	if err != nil {
		return format.ChatPageData{}, ChatRef{}, err
	}
	page, err := s.pageOf(ctx, h, v, of, data)
	if err != nil {
		return format.ChatPageData{}, ChatRef{}, err
	}
	if data.After != nil {
		if err := s.repository.Heard(ctx, h.d.Folder, h.from.ID(), of.ID, *data.After); err != nil {
			return format.ChatPageData{}, ChatRef{}, err
		}
	}
	return page, of, s.say(ctx, h.d, h.from.ID(), format.SayChatPage, &id, page)
}

// pageOf puts a page of a chat together.
func (s *service) pageOf(ctx context.Context, h *heard, v served, of ChatRef, data format.ChatGetData) (format.ChatPageData, error) {
	limit := pageItems
	if data.Limit > 0 {
		limit = int(min(data.Limit, pageItems))
	}
	kept, err := s.follows(ctx, h, v, of)
	if err != nil {
		return format.ChatPageData{}, err
	}
	told := kept[of.ID]
	items, err := s.repository.Items(ctx, h.d.Folder, h.from.ID(), of.ID, ItemQuery{After: data.After, Before: data.Before, Limit: limit + 1})
	if err != nil {
		return format.ChatPageData{}, err
	}
	page := format.ChatPageData{Chat: data.Chat, Change: told.Change}
	if len(items) > limit {
		items, page.More = items[:limit], true
	}
	ids := make([]string, len(items))
	for i, one := range items {
		ids[i] = one.Message
	}
	found, err := v.messages(ctx, of, ids)
	if err != nil {
		return format.ChatPageData{}, err
	}
	works, inHand, err := s.worksOfChat(ctx, h, v, of, data.Chat, ids)
	if err != nil {
		return format.ChatPageData{}, err
	}
	page.Works = inHand
	away, err := s.repository.SaidIn(ctx, ids)
	if err != nil {
		return format.ChatPageData{}, err
	}
	answered := make([]string, 0, len(found))
	for _, one := range found {
		answered = append(answered, one.RepliesTo)
	}
	knows, err := s.repository.ToldOf(ctx, h.d.Folder, h.from.ID(), of.ID, answered)
	if err != nil {
		return format.ChatPageData{}, err
	}
	cards, sends, err := v.under(ctx, of.ID, ids)
	if err != nil {
		return format.ChatPageData{}, err
	}
	last := int64(0)
	for _, one := range items {
		grown := page
		message, there := found[one.Message]
		switch {
		case one.Line:
			grown.Items = append(slices.Clone(page.Items), format.Item{Place: one.Place, Change: one.Change, Line: format.StaysOnHost})
		case one.Gone:
			grown.Gone = append(slices.Clone(page.Gone), one.Message)
		case there:
			if !knows[message.RepliesTo] {
				message.RepliesTo = ""
			}
			item := h.item(v, of.Bot, one, message, away, works)
			if card, ok := cards[message.ID]; ok {
				data := card.given(h.from)
				item = carded(item, &data)
			}
			if sends[message.ID] {
				item = sendWaiting(item)
			}
			for size := textBytes; ; size /= 2 {
				grown.Items = append(slices.Clone(page.Items), item(size))
				if len(page.Items)+len(page.Gone) > 0 || size < 64 || fits(grown) {
					break
				}
			}
		}
		if len(page.Items)+len(page.Gone) == 0 {
			grown = bared(grown)
		}
		if !fits(grown) {
			page.More = true
			break
		}
		page, last = grown, one.Change
	}
	if data.After != nil && page.More {
		page.Change = last
	}
	return page, nil
}

// item is a message as the device is given it, with its text cut to a
// size.
func (h *heard) item(v served, bot string, told ToldItem, m Message, away map[string]Said, works map[string]format.Work) func(size int) format.Item {
	text := conceal(m.Text)
	one := format.Item{
		Place: told.Place, Change: told.Change, ID: m.ID, From: v.names.Bot[bot],
		At: m.At.UnixMilli(), RepliesTo: m.RepliesTo, Files: int64(m.Files), State: m.State,
	}
	if m.FromOwner {
		one.From = "owner"
	}
	if work, ok := works[m.ID]; ok {
		one.Work = &work
	}
	if said, ok := away[m.ID]; ok {
		one.Device = conceal(said.Name)
		if said.Device == h.from.ID() {
			one.SentID = &said.Word
		}
	}
	return func(size int) format.Item {
		item := one
		short, whole := cut(text, size)
		item.Text = &short
		if !whole {
			item.TextBytes = int64(len(text))
		}
		return item
	}
}

// carded is item with card under its words.
func carded(item func(int) format.Item, card *format.WaitingEntry) func(int) format.Item {
	return func(size int) format.Item {
		one := item(size)
		one.Card = card
		return one
	}
}

// bared is a page of one message with its card's buttons and facts left
// out where the two do not fit in one word: a card that is not whole has
// no button.
func bared(page format.ChatPageData) format.ChatPageData {
	if fits(page) || len(page.Items) != 1 || page.Items[0].Card == nil {
		return page
	}
	card := *page.Items[0].Card
	card.Buttons, card.Facts, card.Here = nil, nil, false
	page.Items = []format.Item{page.Items[0]}
	page.Items[0].Card = &card
	return page
}

// sendWaiting is item with a send that waits under it.
func sendWaiting(item func(int) format.Item) func(int) format.Item {
	return func(size int) format.Item {
		one := item(size)
		one.SendWaits = true
		return one
	}
}

// under are the cards of a chat that are shown under one of
// ids, one to a message: a message's item carries one, so the one that
// waits stands before those that were answered, and then the latest. A
// send is no such card: sends are the messages under which one waits.
func (v served) under(ctx context.Context, chat string, ids []string) (under map[string]entry, sends map[string]bool, err error) {
	open, err := v.entries(ctx)
	if err != nil {
		return nil, nil, err
	}
	all, err := v.hub.Cards(ctx, chat)
	if err != nil {
		return nil, nil, err
	}
	past, err := v.told(ctx, all)
	if err != nil {
		return nil, nil, err
	}
	waits := func(one entry) bool { return one.data.State == EntryOpen }
	under, sends = map[string]entry{}, map[string]bool{}
	for _, one := range append(open, past...) {
		at := one.of.Under
		if at == "" || one.of.Chat != chat || !slices.Contains(ids, at) {
			continue
		}
		if one.of.Kind == kindSend {
			sends[at] = sends[at] || waits(one)
			continue
		}
		had, ok := under[at]
		if !ok || waits(one) && !waits(had) || waits(one) == waits(had) && one.data.At > had.data.At {
			under[at] = one
		}
	}
	return under, sends, nil
}

// cut is the beginning of text of at most size bytes, at a character,
// and says whether that is all of it.
func cut(text string, size int) (string, bool) {
	if len(text) <= size {
		return text, true
	}
	for size > 0 && !utf8.RuneStart(text[size]) {
		size--
	}
	return text[:size], false
}

// part answers a message's text from a byte on.
func (s *service) part(ctx context.Context, h *heard, id format.RandomID) error {
	v, err := s.serve(ctx, h.d)
	if err != nil {
		return err
	}
	var data format.MessageGetData
	if err := h.word.Read(&data); err != nil {
		return err
	}
	of, err := v.addressed("", data.Chat)
	if err != nil {
		return err
	}
	message, err := s.told(ctx, h, v, of, data.Message)
	if err != nil {
		return err
	}
	text := conceal(message.Text)
	if data.From < 0 || data.From > int64(len(text)) || data.From < int64(len(text)) && !utf8.RuneStart(text[data.From]) {
		return format.ErrWord
	}
	answer := format.MessagePartData{Chat: data.Chat, Message: data.Message, From: data.From, TextBytes: int64(len(text))}
	for size := room; ; size /= 2 {
		if answer.Text, _ = cut(text[data.From:], size); fits(answer) {
			break
		}
	}
	return s.say(ctx, h.d, h.from.ID(), format.SayMessagePart, &id, answer)
}

// read marks a chat read up to the place the device names, as the hub
// has it.
func (s *service) read(ctx context.Context, h *heard) error {
	v, err := s.serve(ctx, h.d)
	if err != nil {
		return err
	}
	var data format.ChatReadData
	if err := h.word.Read(&data); err != nil {
		return err
	}
	of, err := v.addressed("", data.Chat)
	if err != nil {
		return err
	}
	before := data.Place + 1
	last, err := s.last(ctx, h, of.ID, &before)
	if err != nil {
		return err
	}
	message, err := s.told(ctx, h, v, of, last)
	if err != nil {
		return err
	}
	return v.markRead(ctx, of, message.Place)
}

// last is the last message of a chat that the device was told of, before
// a place where there is one, and ErrNoBot where there is none.
func (s *service) last(ctx context.Context, h *heard, chat string, before *int64) (string, error) {
	for {
		items, err := s.repository.Items(ctx, h.d.Folder, h.from.ID(), chat, ItemQuery{Before: before, Limit: pageItems})
		if err != nil {
			return "", err
		}
		for _, one := range items {
			if !one.Line {
				return one.Message, nil
			}
			before = &one.Place
		}
		if len(items) == 0 {
			return "", ErrNoBot
		}
	}
}
