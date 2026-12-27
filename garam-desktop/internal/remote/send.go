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

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// factScope says how far allowing a send for good reaches, which no
// device does.
const factScope = "scope"

// sendWithin is how long a send that a device let go, and telling the
// person of it, may take once begun.
const sendWithin = 30 * time.Second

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
	stands := card.of
	stands.State = EntryAnswered
	stands.Answer = &format.EntryAnswer{Action: "accept", Pick: data.Button, At: s.now().UnixMilli(), Device: h.from.Name}
	var untold *Untold
	if h.from.Kind == format.KindBrowser {
		if err := s.mayApprove(ctx, h); err != nil {
			return err
		}
		if data.Button == format.ButtonAllowOnce {
			untold = &Untold{Browser: h.from.Name, Device: h.from.ID(), Name: v.name(stands.Bot), Send: stands, At: h.took.Now}
		}
		// Before it is done, so that one cut short counts and is told of.
		kept, err := s.repository.Approved(ctx, h.d.Folder, h.from.ID(), h.took.Now, untold)
		if err != nil {
			return err
		}
		if untold != nil {
			untold.ID = kept
		}
	}
	// What goes is told of also where garam ends the connection meanwhile.
	done, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendWithin)
	defer cancel()
	pressed := v.answer(done, Press{
		Card: stands.Key, Bot: stands.Bot, Digest: stands.Digest, Action: stands.Answer.Action, Pick: data.Button,
		Device: h.from.Name, ID: pressOf(h.from, id),
	})
	if untold != nil {
		s.settleSend(done, h.d, v, *untold, pressed)
	}
	if pressed != nil {
		return pressed
	}
	return s.say(ctx, h.d, h.from.ID(), format.SaySendResult, &id, format.SendResultData{Entry: v.entry(stands).given(h.from)})
}

// settleSend tells the person of a send that a browser let go, by what
// came of it. Nothing of it fails the answer: what is not told now is
// told later.
func (s *service) settleSend(ctx context.Context, d device, v served, one Untold, pressed error) {
	var err error
	switch {
	case pressed == nil:
		err = s.tellOfSend(ctx, d, v, one)
	case errors.Is(pressed, ErrCardChanged), errors.Is(pressed, ErrAnswerHere), errors.Is(pressed, ErrNoBot), errors.Is(pressed, format.ErrWord):
		// It did not go.
		err = s.repository.DropUntold(ctx, one.ID)
	default:
		err = s.tellUntold(ctx, d, v)
	}
	if err != nil {
		s.log.WarnContext(ctx, "the person is told later of a send that a browser approved", "err", err)
	}
}

// tellUntold tells the person of each send that they were not told of.
// One that still waits here did not go. change is held.
func (s *service) tellUntold(ctx context.Context, d device, v served) error {
	all, err := s.repository.Untold(ctx, d.Folder)
	if err != nil || len(all) == 0 {
		return err
	}
	waits, err := v.waits(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, one := range all {
		if waits[one.Send.Key] {
			err = s.repository.DropUntold(ctx, one.ID)
		} else {
			err = s.tellOfSend(ctx, d, v, one)
		}
		// One that fails keeps none of the others from being told.
		failed = errors.Join(failed, err)
	}
	return failed
}

// tellOfSend tells the person, at this PC and on their phones, that a
// browser had a send go (Section 10.7). The phones are told of it only
// where they may know of the card now. It is kept, and told at this PC
// again, until this PC could raise it.
func (s *service) tellOfSend(ctx context.Context, d device, v served, one Untold) error {
	recipient := ""
	for _, f := range one.Send.Facts {
		if f.Name == "name" {
			recipient = f.Value
		}
	}
	unraised := s.notices.SendApproved(ctx, SendApproved{
		Browser: one.Browser, Device: one.Device, Bot: one.Name, Recipient: recipient, At: time.UnixMilli(one.At),
	})
	if unraised != nil {
		unraised = errorx.Wrap(unraised, "tell the person at this PC")
	}
	if !s.phonesTold[one.ID] {
		if err := s.tellPhonesOfSend(ctx, d, v, one); err != nil {
			return errors.Join(unraised, err)
		}
		s.phonesTold[one.ID] = true
	}
	if unraised != nil {
		return unraised
	}
	delete(s.phonesTold, one.ID)
	return s.repository.DropUntold(ctx, one.ID)
}

func (s *service) tellPhonesOfSend(ctx context.Context, d device, v served, one Untold) error {
	cards, err := v.told(ctx, []Waiting{one.Send})
	if err != nil {
		return err
	}
	for _, card := range cards {
		entry := card.data
		if text, whole := cut(entry.Text, previewBytes); !whole {
			entry.TextBytes = max(entry.TextBytes, int64(len(entry.Text)))
			entry.Text = text
		}
		if err := s.tellPhones(ctx, d, format.NewsData{
			About: "browser", Device: &one.Device, Bot: entry.Bot, Name: conceal(one.Name), Chat: entry.Chat, Entry: &entry, At: one.At,
		}, one.Send.Also); err != nil {
			return err
		}
	}
	return nil
}
