package remote

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"slices"

	format "github.com/garamsh/garam/lib/remote"
)

const (
	// mostEntries is how many entries a view gives (Section 10.4).
	mostEntries = 50
	// entryTitleBytes, entryTextBytes and entryFactBytes are what an
	// entry has of a text.
	entryTitleBytes = 256
	entryTextBytes  = 4096
	entryFactBytes  = 1024
	// entryFacts is how many facts and buttons an entry has.
	entryFacts = 16
)

// entry is one thing that waits, as a device is given it.
type entry struct {
	kind string
	data format.WaitingEntry
	of   Waiting
}

// The states of an entry.
const (
	EntryOpen      = "open"
	EntryAnswered  = "answered"
	EntryWithdrawn = "withdrawn"
)

// entries are what waits for the owner that a device may be told of,
// the latest first. One that is of, or to, a bot the device may not
// know of is as one that is not there.
func (v served) entries(ctx context.Context) ([]entry, error) {
	all, err := v.hub.Waiting(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(all, func(a, b Waiting) int { return cmp.Compare(b.At.UnixMilli(), a.At.UnixMilli()) })
	return v.told(ctx, all)
}

// waits are the Keys of all that waits for the owner on this PC, also of
// what no device may be told of.
func (v served) waits(ctx context.Context) (map[string]bool, error) {
	all, err := v.hub.Waiting(ctx)
	keys := make(map[string]bool, len(all))
	for _, one := range all {
		keys[one.Key] = true
	}
	return keys, err
}

// told are the entries of those of all that a device may be told of.
func (v served) told(ctx context.Context, all []Waiting) ([]entry, error) {
	turns := map[ChatRef][]string{}
	all = slices.DeleteFunc(all, func(one Waiting) bool {
		if v.has(one.Bot) != nil || slices.ContainsFunc(one.Also, func(bot string) bool { return v.hidden[bot] }) {
			return true
		}
		if one.Turn != "" {
			of := ChatRef{ID: one.Chat, Bot: one.Bot}
			turns[of] = append(turns[of], one.Turn)
		}
		return false
	})
	shown := map[string]bool{}
	for of, ids := range turns {
		found, err := v.messages(ctx, of, ids)
		if err != nil {
			return nil, err
		}
		for id, m := range found {
			is, _ := stands(v.names.Spans[of.Bot], m.Place, m.At, v.at)
			shown[id] = is == standsShown
		}
	}
	var told []entry
	for _, one := range all {
		if (one.Turn == "" || shown[one.Turn]) && v.madeShown(one) {
			told = append(told, v.entry(one))
		}
	}
	return told, nil
}

// madeShown says whether each bot whose words one has was shown as it
// made them.
func (v served) madeShown(one Waiting) bool {
	made := one.Made
	if made == nil {
		made = []Made{{Bot: one.Bot, At: one.At}}
	}
	return !slices.ContainsFunc(made, func(m Made) bool { return !madeShown(v.names.Spans[m.Bot], m.At, v.at) })
}

// card is the entry that a device knows by an ID, also one that waits no
// more.
func (v served) card(ctx context.Context, id string) (entry, error) {
	is := func(one entry) bool { return one.data.ID == id }
	open, err := v.entries(ctx)
	if err != nil {
		return entry{}, err
	}
	if at := slices.IndexFunc(open, is); at >= 0 {
		return open[at], nil
	}
	for _, chat := range v.chats {
		all, err := v.hub.Cards(ctx, chat.ID)
		if err != nil {
			return entry{}, err
		}
		cards, err := v.told(ctx, all)
		if err != nil {
			return entry{}, err
		}
		if at := slices.IndexFunc(cards, is); at >= 0 {
			return cards[at], nil
		}
	}
	return entry{}, ErrNoBot
}

// answered are the kinds of card that a device answers with a word of
// its own (Section 10.5).
var answered = []string{"choose", "contact"}

// kindSend is a held send, which a device approves (Section 10.6).
const kindSend = "send"

// given is the entry as that device is given it: one without an approval
// key approves no send.
func (one entry) given(to format.Device) format.WaitingEntry {
	data := one.data
	data.Here = data.Here && (one.of.Kind != kindSend || to.ApprovalKey != nil)
	return data
}

// entry is one as a device is given it. The device answers it where it
// was given the whole, with nothing of it cut or concealed.
func (v served) entry(one Waiting) entry {
	data := format.WaitingEntry{
		ID: v.entryID(one), Kind: one.Kind, Bot: v.names.Bot[one.Bot], At: one.At.UnixMilli(),
		State: cmp.Or(one.State, EntryOpen),
	}
	if at := slices.IndexFunc(v.bots, func(b Bot) bool { return b.ID == one.Bot }); at >= 0 {
		data.Space = v.bots[at].Space
	}
	data.Chat = v.names.Chat[one.Chat]
	all := len(one.Buttons) <= entryFacts && len(one.Facts) <= entryFacts
	short := func(s string, size int) string {
		text, whole := cut(conceal(s), size)
		all = all && whole && text == s
		return text
	}
	data.Title = short(one.Title, entryTitleBytes)
	text := conceal(one.Text)
	if data.Text = short(one.Text, entryTextBytes); len(data.Text) < len(text) {
		data.TextBytes = int64(len(text))
	}
	for _, b := range one.Buttons[:min(len(one.Buttons), entryFacts)] {
		data.Buttons = append(data.Buttons, format.Button{Const: b.Const, Title: short(b.Title, entryFactBytes), Note: short(b.Note, entryFactBytes)})
	}
	for _, f := range one.Facts[:min(len(one.Facts), entryFacts)] {
		data.Facts = append(data.Facts, format.Fact{Name: f.Name, Value: short(f.Value, entryFactBytes), Of: f.Of})
	}
	if whole := data; one.Kind == kindSend && data.TextBytes > 0 {
		// One that is cut is not approved on a device.
		if whole.Text, whole.TextBytes = text, 0; fits(whole) {
			data = whole
		}
	}
	if !fits(data) {
		data.Buttons, data.Facts, all = nil, nil, false
	}
	made := entry{kind: "card", of: one}
	switch {
	case one.Digest == "":
	case one.Kind == kindSend:
		data.Digest = v.sendDigest(one)
		made.data = data
		_, all = v.shown(made)
		data.Here = all && data.TextBytes == 0 && data.State == EntryOpen
	case slices.Contains(answered, one.Kind):
		data.Digest = one.Digest
		data.Here = all && data.State == EntryOpen
	}
	if one.Answer != nil {
		given := *one.Answer
		given.Words, given.Device = conceal(given.Words), conceal(given.Device)
		data.Answer = &given
	}
	if one.Kind == "task" {
		made.kind = "task"
	}
	made.data = data
	return made
}

// entryID is the ID a device knows a waiting thing by. It is drawn from
// the random name of its bot, so it shows no order and no count, is the
// same at each view and ends with that name.
func (v served) entryID(one Waiting) string {
	sum := hmac.New(sha256.New, []byte(v.names.Bot[one.Bot]))
	sum.Write([]byte(one.Key))
	return base64.RawURLEncoding.EncodeToString(sum.Sum(nil)[:16])
}
