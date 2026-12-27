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
}

// entries are what waits for the owner that a device may be told of,
// the latest first. One that is of, or to, a bot the device may not know
// of is as one that is not there.
func (v served) entries(ctx context.Context) ([]entry, error) {
	all, err := v.hub.Waiting(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(all, func(a, b Waiting) int { return cmp.Compare(b.At.UnixMilli(), a.At.UnixMilli()) })
	var told []entry
	for _, one := range all {
		if v.has(one.Bot) != nil || slices.ContainsFunc(one.Also, func(bot string) bool { return v.hidden[bot] }) {
			continue
		}
		told = append(told, v.entry(one))
	}
	return told, nil
}

// entry is one as a device is given it. No device answers it.
func (v served) entry(one Waiting) entry {
	data := format.WaitingEntry{
		ID: v.entryID(one), Kind: one.Kind, Bot: v.names.Bot[one.Bot], At: one.At.UnixMilli(),
		State: "open",
	}
	if at := slices.IndexFunc(v.bots, func(b Bot) bool { return b.ID == one.Bot }); at >= 0 {
		data.Space = v.bots[at].Space
	}
	if one.InChat {
		data.Chat = v.names.Chat[one.Bot]
	}
	data.Title, _ = cut(conceal(one.Title), entryTitleBytes)
	text := conceal(one.Text)
	var whole bool
	if data.Text, whole = cut(text, entryTextBytes); !whole {
		data.TextBytes = int64(len(text))
	}
	short := func(s string) string {
		s, _ = cut(conceal(s), entryFactBytes)
		return s
	}
	for _, b := range one.Buttons[:min(len(one.Buttons), entryFacts)] {
		data.Buttons = append(data.Buttons, format.Button{Const: b.Const, Title: short(b.Title), Note: short(b.Note)})
	}
	for _, f := range one.Facts[:min(len(one.Facts), entryFacts)] {
		data.Facts = append(data.Facts, format.Fact{Name: f.Name, Value: short(f.Value), Of: f.Of})
	}
	if !fits(data) {
		data.Buttons, data.Facts = nil, nil
	}
	kind := "card"
	if one.Kind == "task" {
		kind = "task"
	}
	return entry{kind: kind, data: data}
}

// entryID is the ID a device knows a waiting thing by. It is drawn from
// the random name of its bot, so it shows no order and no count, is the
// same at each view and ends with that name.
func (v served) entryID(one Waiting) string {
	sum := hmac.New(sha256.New, []byte(v.names.Bot[one.Bot]))
	sum.Write([]byte(one.Key))
	return base64.RawURLEncoding.EncodeToString(sum.Sum(nil)[:16])
}
