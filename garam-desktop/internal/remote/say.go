package remote

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	format "github.com/garamsh/garam/lib/remote"
)

const (
	// liveFor is how long a live word may be taken (Section 8.5).
	liveFor = 2 * time.Minute
	// browserAsked is how long after a browser's request something may be
	// sealed to it (Section 10.7).
	browserAsked = 5 * time.Minute
	// mostUndelivered is how many words one erase names (Section 10.8).
	mostUndelivered = 1000
)

// say sends a live word to a device, once. One that garam does not take
// is dropped, since the device asks again.
func (s *service) say(ctx context.Context, d device, to format.Hash, name string, answers *format.RandomID, data any) error {
	word, err := format.NewWord(name, answers, data)
	if err != nil {
		return err
	}
	return s.sayWord(ctx, d, to, word)
}

// sayWord is say of a word that was made already.
func (s *service) sayWord(ctx context.Context, d device, to format.Hash, word format.Word) error {
	number, at, again, err := s.repository.Stamp(ctx, d.Folder, to, format.ClassLive, s.now().UnixMilli())
	if err != nil {
		return err
	}
	if err := s.send(ctx, d, to, format.Head{
		Class: format.ClassLive, Number: number, At: at, Until: at + liveFor.Milliseconds(),
	}, word); err != nil {
		s.log.InfoContext(ctx, "a word to a device was not sent", "to", to, "word", word.Name, "err", err)
	}
	if again {
		return s.sealAnew(ctx, d, to, at)
	}
	return nil
}

// sentWord is a kept word that garam took on this connection. The name is
// part of it, since a word may be taken back under its number.
type sentWord struct {
	to     format.Hash
	number int64
	name   string
}

func wordTo(to format.Hash, q Queued) sentWord { return sentWord{to, q.Number, q.Name} }

// again has a device sent once more what garam took for it: the kept
// words of numbers, or all of them.
func (s *service) again(to format.Hash, numbers []int64) {
	maps.DeleteFunc(s.sent, func(one sentWord, _ bool) bool {
		return one.to == to && (numbers == nil || slices.Contains(numbers, one.number))
	})
}

// flush sends every kept word that a device does not have, sealed to its
// newest key, but for those garam took on this connection. They stay
// until it says that it has them.
func (s *service) flush(ctx context.Context, d device, to format.Hash) error {
	now := s.now().UnixMilli()
	if err := s.repository.Expire(ctx, d.Folder, to, now-format.ClockTolerance.Milliseconds()); err != nil {
		return err
	}
	waiting, err := s.repository.Outbox(ctx, d.Folder, to)
	if err != nil {
		return err
	}
	for _, q := range waiting {
		if s.sent[wordTo(to, q)] {
			continue
		}
		_, at, again, err := s.repository.Stamp(ctx, d.Folder, to, format.ClassKept, s.now().UnixMilli())
		if err != nil {
			return err
		}
		if again {
			return s.sealAnew(ctx, d, to, at)
		}
		if q.Until == 0 {
			q.Until = at + sentFor.Milliseconds()
			if err := s.repository.Ends(ctx, d.Folder, to, q.Number, q.Until); err != nil {
				return err
			}
		}
		if q.Until <= at {
			continue
		}
		word := format.Word{Name: q.Name, ID: q.ID, Answers: q.Answers, Data: []byte(q.Data)}
		err = s.send(ctx, d, to, format.Head{
			Class: format.ClassKept, Number: q.Number, At: at, Until: q.Until,
		}, word)
		switch {
		case errors.Is(err, format.ErrSize):
			// It will never fit, and holds up none of those after it.
			s.log.WarnContext(ctx, "a word too long to be sent was dropped", "to", to, "word", q.Name)
			if err := s.repository.Unsendable(ctx, d.Folder, to, q.ID); err != nil {
				return err
			}
			s.farChanged()
		case errors.Is(err, errAside):
			// The next may be one that a browser is told all the same.
		case err != nil:
			s.log.InfoContext(ctx, "a word waits here for a device", "to", to, "word", q.Name, "err", err)
			return nil
		default:
			s.sent[wordTo(to, q)] = true
		}
	}
	return nil
}

// sealAnew sends again what the clock had sealed for a time to come: the
// kept words, which now end by the right clock, and the last erase
// (Section 8.5).
func (s *service) sealAnew(ctx context.Context, d device, to format.Hash, at int64) error {
	if err := s.repository.Renew(ctx, d.Folder, to, at+sentFor.Milliseconds()); err != nil {
		return err
	}
	s.again(to, nil)
	peer, err := s.repository.Peer(ctx, d.Folder, to)
	if err != nil {
		return err
	}
	if peer.Erase > 0 {
		if err := s.erase(ctx, d, to); err != nil {
			return err
		}
	}
	return s.flush(ctx, d, to)
}

// errAside is a browser that is sent nothing now.
var errAside = errors.New("nothing is sealed to this browser now")

// mayHear says whether a browser is told a word now (Sections 5.7 and
// 10.7). One that is served no more hears that and nothing else, and one
// of a PC that serves none also what it is to delete, and how to ask in a
// way that is read.
func mayHear(word format.Word, peer Peer, web bool, now time.Time) bool {
	var why struct{ Reason format.Reason }
	if word.Name == format.SayRefused || word.Name == format.SayReceipt {
		if json.Unmarshal(word.Data, &why) != nil {
			return false
		}
	}
	atAnyTime := word.Name == format.SayErase || word.Name == format.SayTakenBack
	asked := now.Sub(time.UnixMilli(peer.AskedAt)).Abs() <= browserAsked
	switch {
	case peer.Void:
		return asked && why.Reason == format.ReasonReleased
	case !web && !atAnyTime:
		return asked && (why.Reason == format.ReasonWebOff || why.Reason == format.ReasonClock ||
			word.Name == format.SayResend || word.Name == format.SayAck)
	}
	return atAnyTime || asked
}

// send seals a word to a device's newest key and gives it to garam.
func (s *service) send(ctx context.Context, d device, to format.Hash, head format.Head, word format.Word) error {
	if err := s.on(ctx); err != nil {
		return err
	}
	device, ok := d.list.Reachable(to)
	if !ok {
		return format.ErrDeviceUnknown
	}
	peer, err := s.repository.Peer(ctx, d.Folder, to)
	if err != nil {
		return err
	}
	if device.Kind == format.KindBrowser {
		use, err := s.repository.Use(ctx)
		if err != nil {
			return err
		}
		if !mayHear(word, peer, use.Web, s.now()) {
			return errAside
		}
	}
	held := d.document(to, device)
	document, err := format.NextKeyDocument(held, held, d.Account, device)
	if err != nil {
		return err
	}
	suite, key, err := format.ChooseKey(device, document)
	if err != nil {
		return err
	}
	word.Received, word.Oldest = peer.Marks.Through, peer.Oldest
	raw, err := word.Bytes()
	if err != nil {
		return err
	}
	identity, err := s.identity(ctx, d.Own)
	if err != nil {
		return err
	}
	head.Account, head.From, head.To = d.Account, d.Device, to
	head.List, _ = d.list.Newest()
	head.Suite, head.Key = suite, key.Number
	sealed, err := format.Seal(head, raw, key.Key, identity)
	if err != nil {
		return err
	}
	// A push says one fixed sentence and nothing of the word (Section
	// 10.9).
	return s.relay.Send(ctx, sealed, word.Name == format.SayNews && device.Kind == format.KindPhone)
}

// erase tells a device what it is to delete, under a new number, until
// it says that it did (Section 10.8).
func (s *service) erase(ctx context.Context, d device, to format.Hash) error {
	number, at, again, err := s.repository.Stamp(ctx, d.Folder, to, format.ClassLatest, s.now().UnixMilli())
	if err != nil {
		return err
	}
	all, err := s.repository.Erase(ctx, d.Folder, to, number)
	if err != nil {
		return err
	}
	data := format.EraseData{Items: all.Items, Undelivered: all.Undelivered[:min(len(all.Undelivered), mostUndelivered)]}
	word, err := format.NewWord(format.SayErase, nil, data)
	if err != nil {
		return err
	}
	if _, err := word.Bytes(); errors.Is(err, format.ErrSize) {
		data.Items, data.All = nil, true
		if word, err = format.NewWord(format.SayErase, nil, data); err != nil {
			return err
		}
	}
	if err := s.send(ctx, d, to, format.Head{Class: format.ClassLatest, Number: number, At: at}, word); err != nil {
		s.log.InfoContext(ctx, "a device was not told what to delete yet", "to", to, "err", err)
	}
	if again {
		if err := s.repository.Renew(ctx, d.Folder, to, at+sentFor.Milliseconds()); err != nil {
			return err
		}
		s.again(to, nil)
		return s.flush(ctx, d, to)
	}
	return nil
}

// eraseAll tells each device what it was not yet told to delete.
func (s *service) eraseAll(ctx context.Context, d device) error {
	for _, id := range d.list.Devices() {
		if _, ok := d.list.Reachable(id); !ok || id == d.Device {
			continue
		}
		peer, err := s.repository.Peer(ctx, d.Folder, id)
		if err != nil {
			return err
		}
		if peer.Unsaid {
			if err := s.erase(ctx, d, id); err != nil {
				return err
			}
			// A receipt of what is withdrawn was taken back.
			if err := s.flush(ctx, d, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// tellPhones gives each phone of the list a kept news and has it woken
// (Section 10.9). names are the bots it tells of besides that of its chat.
func (s *service) tellPhones(ctx context.Context, d device, news format.NewsData, names []string) error {
	return s.tell(ctx, d, news, names, nil)
}

// tell is tellPhones that also records, in one change with the words,
// that the browser met a limit, where met is one. Sending comes after:
// a phone that is not sent to now is given the word later, as any kept
// one is.
func (s *service) tell(ctx context.Context, d device, news format.NewsData, names []string, met *format.Hash) error {
	data, err := json.Marshal(news)
	if err != nil {
		return err
	}
	words := map[format.Hash]Queued{}
	for _, id := range d.list.Devices() {
		if phone, ok := d.list.Reachable(id); ok && phone.Kind == format.KindPhone && id != d.Device {
			words[id] = Queued{ID: format.NewRandomID(), Name: format.SayNews, Data: data, Names: names}
		}
	}
	if err := s.repository.Tell(ctx, d.Folder, words, met, news.At); err != nil {
		return err
	}
	for id := range words {
		if err := s.flush(ctx, d, id); err != nil {
			s.log.WarnContext(ctx, "a news waits here for a phone", "to", id, "err", err)
		}
	}
	return nil
}

// confirmList tells each device that this PC acts by the entries that
// removed another (Section 5.4).
func (s *service) confirmList(ctx context.Context, d device, entries []Entry) error {
	self, _ := d.self()
	if !self.Role.Hosts() {
		return nil
	}
	for _, entry := range entries {
		of, err := entry.read()
		if err != nil {
			return err
		}
		if of.Op != format.OpRemove {
			continue
		}
		data, err := json.Marshal(format.ListConfirmedData{Entry: entryHash(entry.Signed)})
		if err != nil {
			return err
		}
		for _, id := range d.list.Devices() {
			if _, ok := d.list.Reachable(id); !ok || id == d.Device {
				continue
			}
			if err := s.repository.Queue(ctx, d.Folder, id, Queued{ID: format.NewRandomID(), Name: format.SayListConfirmed, Data: data}); err != nil {
				return err
			}
			if err := s.flush(ctx, d, id); err != nil {
				return err
			}
		}
	}
	return nil
}
