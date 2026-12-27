package remote

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"time"

	format "github.com/garamsh/garam/lib/remote"
)

// factScope says how far allowing a send for good reaches, which no
// device does.
const factScope = "scope"

// opened names a send that a device looks at.
type opened struct {
	device format.Hash
	card   string
}

// sendValue is what an approval of a send is for: the value that the
// device was given for it, what it was shown and when.
type sendValue struct {
	value   format.Hash
	digest  string
	buttons []string
	at      time.Time
	of      Waiting
}

// over says whether v may be used no more. A clock that went back gives
// it no more time.
func (v sendValue) over(now time.Time) bool { return now.Sub(v.at).Abs() >= format.SendValueLasts }

// sendButtons are those of a send's buttons that a device has.
func sendButtons(one Waiting) []string {
	var buttons []string
	for _, b := range one.Buttons {
		if b.Const == format.ButtonAllowOnce || b.Const == format.ButtonRejectOnce {
			buttons = append(buttons, b.Const)
		}
	}
	return buttons
}

// recipientSpace is the space that a send goes to, nil where one of whom
// it is to is not known to be in the same as the others.
func (v served) recipientSpace(one Waiting) *format.Space {
	var space *format.Space
	for _, id := range one.Also {
		at := slices.IndexFunc(v.bots, func(b Bot) bool { return b.ID == id })
		if at < 0 || v.bots[at].Space == nil || space != nil && *space != *v.bots[at].Space {
			return nil
		}
		space = v.bots[at].Space
	}
	return space
}

// sendDigest is the digest of a send, which is of the space it goes to
// too.
func (v served) sendDigest(one Waiting) string {
	of, _ := json.Marshal(struct {
		Digest string
		Space  *format.Space
	}{one.Digest, v.recipientSpace(one)})
	sum := sha256.Sum256(of)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// shown is the whole of what a send would send, and false where a device
// cannot be given that as it is.
func (v served) shown(card entry) (format.SendValueData, bool) {
	data := format.SendValueData{
		Card: card.data.ID, Digest: card.data.Digest, RecipientSpace: v.recipientSpace(card.of), Text: card.of.Text,
		Buttons: sendButtons(card.of),
	}
	if card.of.Title != "" {
		data.Facts = append(data.Facts, format.Fact{Name: "title", Value: card.of.Title})
	}
	for _, f := range card.of.Facts {
		switch f.Name {
		case factScope:
		case "name":
			data.Recipient = f.Value
		default:
			data.Facts = append(data.Facts, f)
		}
	}
	whole := conceal(data.Text) == data.Text && conceal(data.Recipient) == data.Recipient
	for _, f := range data.Facts {
		whole = whole && conceal(f.Value) == f.Value
	}
	return data, whole && fits(data)
}

// openSend gives a device the whole of a held send and the value that its
// approval is for (Section 10.6).
func (s *service) openSend(ctx context.Context, h *heard, id format.RandomID) error {
	v, err := s.serve(ctx, h.d)
	if err != nil {
		return err
	}
	var data format.SendOpenData
	if err := h.word.Read(&data); err != nil {
		return err
	}
	card, err := v.card(ctx, data.Card)
	if err != nil {
		return err
	}
	if err := maySend(card, h.from); err != nil {
		return err
	}
	if err := s.mayApprove(ctx, h); err != nil {
		return err
	}
	// It is whole, as one that is not is answered here alone.
	shown, _ := v.shown(card)
	now := s.now()
	for one, given := range s.values {
		if given.over(now) {
			delete(s.values, one)
		}
	}
	_, _ = rand.Read(shown.Value[:])
	s.values[opened{h.from.ID(), shown.Card}] = sendValue{shown.Value, shown.Digest, shown.Buttons, now, card.of}
	return s.say(ctx, h.d, h.from.ID(), format.SaySendValue, &id, shown)
}

// maySend refuses a card that is no held send which that device approves
// now.
func maySend(card entry, device format.Device) error {
	switch {
	case card.of.Kind != kindSend:
		return ErrAnswerHere
	case card.data.State != EntryOpen:
		return ErrCardChanged
	case !card.given(device).Here:
		return ErrAnswerHere
	}
	return nil
}

// mayApprove is errLimit for a browser that approved as many sends as it
// may in a day.
func (s *service) mayApprove(ctx context.Context, h *heard) error {
	if h.from.Kind != format.KindBrowser {
		return nil
	}
	took, err := s.repository.Approvals(ctx, h.d.Folder, h.from.ID(), h.took.Now-24*time.Hour.Milliseconds())
	if err == nil && took >= format.BrowserSends {
		err = errLimit
	}
	return err
}

// answerSend lets a held send go or refuses it, as a device approved for
// the value that it was given.
func (s *service) answerSend(ctx context.Context, h *heard, id format.RandomID) error {
	var data format.SendAnswerData
	if err := h.word.Read(&data); err != nil {
		return err
	}
	// Spent before anything is checked, so that it is tried once whatever
	// comes of it.
	at := opened{h.from.ID(), data.Card}
	given, ok := s.values[at]
	delete(s.values, at)
	if !ok || given.over(s.now()) || given.value != data.Value {
		return refusal{format.ReasonValue}
	}
	v, err := s.serve(ctx, h.d)
	if err != nil {
		return err
	}
	card, err := v.card(ctx, data.Card)
	if errors.Is(err, ErrNoBot) {
		// Decided meanwhile, or of what the device may know of no more.
		if still, err := v.told(ctx, []Waiting{given.of}); err != nil || len(still) > 0 {
			return cmp.Or(err, error(ErrCardChanged))
		}
	}
	if err != nil {
		return err
	}
	if err := maySend(card, h.from); err != nil {
		return err
	}
	if card.data.Digest != given.digest || data.Digest != given.digest {
		return ErrCardChanged
	}
	approval := format.SendApproval{
		Account: h.d.Account, Button: data.Button, Card: card.data.ID, Device: h.from.ID(), Digest: card.data.Digest,
		Host: h.d.Device, Value: given.value,
	}
	if !slices.Contains(given.buttons, data.Button) || approval.Check(h.from, data.Approval) != nil {
		return refusal{format.ReasonApproval}
	}
	browser := h.from.Kind == format.KindBrowser
	if browser {
		if err := s.mayApprove(ctx, h); err != nil {
			return err
		}
		// Before it is done, so that one cut short counts.
		if err := s.repository.Approved(ctx, h.d.Folder, h.from.ID(), h.took.Now); err != nil {
			return err
		}
	}
	press := Press{
		Card: card.of.Key, Bot: card.of.Bot, Digest: card.of.Digest, Action: "accept", Pick: data.Button,
		Device: h.from.Name, ID: pressOf(h.from, id),
	}
	if err := v.answer(ctx, press); err != nil {
		return err
	}
	card.of.State = EntryAnswered
	card.of.Answer = &format.EntryAnswer{Action: press.Action, Pick: press.Pick, At: s.now().UnixMilli(), Device: press.Device}
	stands := v.entry(card.of)
	if browser && data.Button == format.ButtonAllowOnce {
		s.tellOfSend(ctx, h, v, stands)
	}
	return s.say(ctx, h.d, h.from.ID(), format.SaySendResult, &id, format.SendResultData{Entry: stands.given(h.from)})
}

// tellOfSend tells the person, at this PC and on their phones, that a
// browser had a send go (Section 10.7). The send is done, so nothing of
// it fails here.
func (s *service) tellOfSend(ctx context.Context, h *heard, v served, card entry) {
	recipient := ""
	for _, f := range card.data.Facts {
		if f.Name == "name" {
			recipient = f.Value
		}
	}
	browser, bot := h.from.ID(), v.name(card.of.Bot)
	if err := s.notices.SendApproved(ctx, SendApproved{
		Browser: h.from.Name, Device: browser, Bot: bot, Recipient: recipient, At: s.now(),
	}); err != nil {
		s.log.WarnContext(ctx, "the person was not told at this PC of a send that a browser approved", "err", err)
	}
	entry := card.data
	if text, whole := cut(entry.Text, previewBytes); !whole {
		entry.TextBytes = max(entry.TextBytes, int64(len(entry.Text)))
		entry.Text = text
	}
	if err := s.tellPhones(ctx, h.d, format.NewsData{
		About: "browser", Device: &browser, Bot: entry.Bot, Name: conceal(bot), Chat: entry.Chat, Entry: &entry, At: h.took.Now,
	}, card.of.Also); err != nil {
		s.log.WarnContext(ctx, "the phones were not told of a send that a browser approved", "err", err)
	}
}
