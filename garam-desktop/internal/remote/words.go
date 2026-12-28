package remote

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// askAgain is how many missing numbers a device is asked for at once.
const askAgain = 200

// heard is one envelope that was opened, on its way to be stored.
type heard struct {
	d    device
	from format.Device
	head format.Head
	word format.Word
	took Took
}

// receive opens an envelope, stores what it did and then answers it
// (Sections 8.4 and 9). With an error of ours nothing was stored, the
// connection ends, and garam gives the envelope again. acts is false
// until all that waited has come.
func (s *service) receive(ctx context.Context, e format.Envelope, acts bool) error {
	s.change.Lock()
	defer s.change.Unlock()
	if err := s.receiveOne(ctx, e, acts, acts); err != nil {
		return err
	}
	return s.answerHeld(ctx)
}

// heldMost is how many words are held of one device. One beyond is not
// taken, so that garam keeps it.
const heldMost = 64

// heldWord is a kept word that was not taken yet, an answer to a card or
// one that this PC cannot do now: garam keeps it, and gives it again on
// the next connection.
type heldWord struct {
	heldNumber
	envelope format.Envelope
}

// heldNumber names a held word.
type heldNumber struct {
	from   format.Hash
	number int64
}

// holds counts the words that are held of a device.
func (s *service) holds(from format.Hash) (held int) {
	for _, one := range s.held {
		if one.from == from {
			held++
		}
	}
	return held
}

// hold keeps a word until all that waited has come, and then until each
// number before its own has (Section 9.5) and this PC can do it.
func (s *service) hold(ctx context.Context, h *heard, e format.Envelope, acts bool) error {
	is := heldNumber{h.head.From, h.head.Number}
	s.held = slices.DeleteFunc(s.held, func(one heldWord) bool { return one.heldNumber == is })
	if s.holds(h.head.From) >= heldMost {
		s.beyond[h.head.From] = max(s.beyond[h.head.From], h.head.Number)
		s.log.WarnContext(ctx, "a word is left at garam, since many of its device wait", "from", h.head.From, "number", h.head.Number)
		return nil
	}
	s.held = append(s.held, heldWord{is, e})
	if !acts {
		return nil
	}
	return s.askMissing(ctx, h.d, h.head.From, h.head.Number-1)
}

// answerHeld takes the held words that nothing stands before any more,
// each once. change is held.
func (s *service) answerHeld(ctx context.Context) error {
	tried := map[heldNumber]bool{}
	for at := 0; s.settled && at < len(s.held); {
		d, err := s.active(ctx)
		if err != nil {
			return err
		}
		one := s.held[at]
		if tried[one.heldNumber] {
			at++
			continue
		}
		peer, err := s.repository.Peer(ctx, d.Folder, one.from)
		if err != nil {
			return err
		}
		if _, ok := d.list.Reachable(one.from); ok && peer.Marks.Through < one.number-1 {
			at++
			continue
		}
		s.held = slices.Delete(s.held, at, at+1)
		tried[one.heldNumber] = true
		if err := s.receiveOne(ctx, one.envelope, true, true); err != nil {
			return err
		}
		if last := s.beyond[one.from]; last > 0 && s.holds(one.from) == 0 {
			delete(s.beyond, one.from)
			if err := s.askMissing(ctx, d, one.from, last); err != nil {
				return err
			}
		}
		at = 0
	}
	return nil
}

// receiveOne is receive with change held. judges says that it is known
// what waited: before that nothing but an opened is taken of a browser,
// since that opened may be what keeps it (Section 5.7).
func (s *service) receiveOne(ctx context.Context, e format.Envelope, acts, judges bool) error {
	d, err := s.active(ctx)
	if err != nil {
		return err
	}
	taken, refused, err := s.open(ctx, d, e)
	if errors.Is(refused, format.ErrListUnknown) {
		// The sender may have an entry that this PC was not told of yet.
		if err := s.catchUp(ctx, &d); err != nil {
			return err
		}
		if taken, refused, err = s.open(ctx, d, e); errors.Is(refused, format.ErrListUnknown) {
			return s.stopBy(ctx, e)
		}
	}
	if err != nil {
		return err
	}
	if refused != nil {
		return s.unopened(ctx, d, e, refused)
	}
	from, _ := d.list.Device(taken.Head.From)
	h := &heard{d: d, from: from, head: taken.Head, took: Took{
		From: taken.Head.From, Change: taken.Change, Now: s.now().UnixMilli(),
	}}
	if h.head.Class == format.ClassKept {
		h.took.Number = h.head.Number
	}
	var refusal error
	h.word, refusal = taken.Word()
	if from.Kind == format.KindBrowser && !judges && h.word.Name != format.SayOpened {
		s.deferred = append(s.deferred, e)
		return nil
	}
	if refusal == nil {
		refusal = s.serves(ctx, h, judges)
	}
	if refusal == nil && h.word.Name == format.SayCardAnswer && (!acts || h.took.Change.Marks.Through < h.head.Number) {
		return s.hold(ctx, h, e, acts)
	}
	if h.head.Class != format.ClassKept {
		if err := s.repository.Take(ctx, d.Folder, h.took); err != nil {
			return err
		}
		s.took(ctx, d, h.head)
		return s.answer(ctx, h, taken.ID, refusal)
	}
	err = s.keepWord(ctx, h, taken.ID, refusal, acts)
	if errors.Is(err, errLater) {
		s.log.InfoContext(ctx, "a word from another device waits", "word", h.word.Name)
		return s.hold(ctx, h, e, acts)
	}
	return err
}

// keepWord stores a kept word with its receipt, and gives the receipt.
func (s *service) keepWord(ctx context.Context, h *heard, id *format.RandomID, refusal error, acts bool) error {
	switch {
	case errors.Is(refusal, format.ErrAgain):
		given, err := s.repository.Receipt(ctx, h.d.Folder, h.head.From, h.head.Number)
		if err != nil {
			return err
		}
		waiting, err := s.repository.Outbox(ctx, h.d.Folder, h.head.From)
		if err != nil {
			return err
		}
		waits := func(q Queued) bool {
			return q.Number > h.took.Change.Marks.Received && q.Answers != nil && *q.Answers == *given.Answers
		}
		if given == nil {
			break
		}
		if at := slices.IndexFunc(waiting, waits); at >= 0 {
			// Asked for once more, it is sent once more.
			delete(s.sent, wordTo(h.head.From, waiting[at]))
		} else {
			given.ID = format.NewRandomID()
			h.took.Receipt = given
			h.took.Number = 0
		}
	case refusal != nil && id != nil:
		err := h.receipt(*id, format.ReceiptData{Outcome: format.OutcomeRefused, Reason: refusedFor(refusal)})
		if err != nil {
			return err
		}
	case refusal == nil:
		if err := s.keptWord(ctx, h, *id); err != nil {
			return err
		}
	}
	if err := s.repository.Take(ctx, h.d.Folder, h.took); err != nil {
		return err
	}
	s.took(ctx, h.d, h.head)
	if err := s.flush(ctx, h.d, h.head.From); err != nil {
		return err
	}
	if h.took.Receipt == nil {
		if err := s.say(ctx, h.d, h.head.From, format.SayAck, nil, nil); err != nil {
			return err
		}
	}
	if !acts {
		return nil
	}
	if err := s.askMissing(ctx, h.d, h.head.From, 0); err != nil {
		return err
	}
	return s.beginSaid(ctx, h.d, "")
}

// receipt has h answered by a receipt.
func (h *heard) receipt(id format.RandomID, data format.ReceiptData) error {
	raw, err := json.Marshal(data)
	h.took.Receipt = &Queued{ID: format.NewRandomID(), Name: format.SayReceipt, Answers: &id, Data: raw}
	return err
}

// open opens e as the last list and numbers have it. refused is why the
// format refuses it, and err what this PC could not read.
func (s *service) open(ctx context.Context, d device, e format.Envelope) (taken format.Taken, refused, err error) {
	if err := s.on(ctx); err != nil {
		return format.Taken{}, nil, err
	}
	r := s.recipient(ctx, d, &err)
	taken, refused = r.Open(e, s.now().UnixMilli())
	return taken, refused, err
}

// recipient is this PC as the format opens for it. A numbers row or a
// key that cannot be read sets failed.
func (s *service) recipient(ctx context.Context, d device, failed *error) format.Recipient {
	return format.Recipient{
		Account: d.Account, Self: d.Device, List: d.list,
		Key: func(number, suite int64) *ecdh.PrivateKey {
			key, err := s.receivingKey(ctx, d, number, suite)
			if err != nil {
				*failed = errors.Join(*failed, err)
			}
			return key
		},
		Numbers: func(from format.Hash) *format.Numbers {
			peer, err := s.repository.Peer(ctx, d.Folder, from)
			if err == nil {
				var rows []format.Row
				if rows, err = s.repository.Used(ctx, d.Folder, from); err == nil {
					return format.ReadNumbers(peer.Marks, rows)
				}
			}
			*failed = errors.Join(*failed, err)
			return nil
		},
	}
}

// receivingKey is the private half of the key number for suite, nil
// where that number has none for it or its time is over (Section 4.3).
func (s *service) receivingKey(ctx context.Context, d device, number, suite int64) (*ecdh.PrivateKey, error) {
	at := slices.IndexFunc(d.receiving, func(r Receiving) bool { return r.Number == number })
	kind := slices.IndexFunc(receivingKinds, func(k receivingKind) bool { return k.suite == suite })
	if at < 0 || kind < 0 || s.keyOver(d.receiving[at]) {
		return nil, nil
	}
	value, err := s.keyring.Get(ctx, receivingRef(d.Folder, receivingKinds[kind].name, number))
	if errors.Is(err, ErrKeyGone) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	raw, err := base64.RawURLEncoding.DecodeString(string(value))
	if err != nil {
		return nil, nil
	}
	key, err := receivingKinds[kind].curve.NewPrivateKey(raw)
	if err != nil {
		return nil, nil
	}
	return key, nil
}

// unopened is what is done with an envelope the format refused, which
// used no number.
func (s *service) unopened(ctx context.Context, d device, e format.Envelope, refused error) error {
	head, err := format.ReadHead(e)
	if err != nil {
		s.log.WarnContext(ctx, "an envelope was refused", "err", refused)
		return nil
	}
	s.log.WarnContext(ctx, "an envelope was refused", "from", head.From, "class", head.Class, "number", head.Number, "err", refused)
	switch {
	case errors.Is(refused, format.ErrClock):
		// It stays at garam until the clocks agree.
		return nil
	case errors.Is(refused, format.ErrKey):
		self, _ := d.self()
		document := d.document(d.Device, self)
		return s.say(ctx, d, head.From, format.SayResend, nil, format.ResendData{OldKey: head.Key, KeyDocument: &document})
	}
	s.took(ctx, d, head)
	return nil
}

// stopBy stops remote use, since a listed device knows an entry that
// garam does not give out (Section 8.4, check 6).
func (s *service) stopBy(ctx context.Context, e format.Envelope) error {
	head, err := format.ReadHead(e)
	if err != nil {
		return err
	}
	if err := s.repository.StopBy(ctx, head.From); err != nil {
		return err
	}
	return ErrStopped
}

// receiveEnded takes the head of a word whose time was over before this
// PC got it, so that its number is no longer waited for.
func (s *service) receiveEnded(ctx context.Context, e format.Envelope) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.active(ctx)
	if err != nil {
		return err
	}
	var failed error
	r := s.recipient(ctx, d, &failed)
	head, change, refused := r.Ended(e, s.now().UnixMilli())
	if failed != nil {
		return failed
	}
	if refused != nil {
		s.log.WarnContext(ctx, "the head of an envelope that ended was refused", "err", refused)
		return nil
	}
	if err := s.repository.Take(ctx, d.Folder, Took{From: head.From, Change: change}); err != nil {
		return err
	}
	s.took(ctx, d, head)
	return s.answerHeld(ctx)
}

// took has garam delete an envelope. Where that fails garam gives it
// again, and it is told from a new one by its number.
func (s *service) took(ctx context.Context, d device, head format.Head) {
	name := Name{From: head.From, Class: head.Class, Number: head.Number}
	if head.CiphertextHash != nil {
		name.CiphertextHash = *head.CiphertextHash
	}
	if err := s.relay.Taken(ctx, d.Device, []Name{name}); err != nil {
		s.log.InfoContext(ctx, "garam was not told that an envelope was taken", "err", err)
	}
}

// arrived does what waited for all that was at garam: the words that came
// begin, and each device is given what waits for it.
func (s *service) arrived(ctx context.Context, ready Ready) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.active(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	apart := now.Sub(ready.Now).Abs() > format.ClockTolerance
	if !apart {
		if err := s.repository.Agreed(ctx, now.UnixMilli()); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.apart = apart
	s.mu.Unlock()
	deferred := s.deferred
	s.deferred, s.settled = nil, true
	for _, e := range deferred {
		if err := s.receiveOne(ctx, e, false, true); err != nil {
			return err
		}
	}
	if d, err = s.active(ctx); err != nil {
		return err
	}
	self, _ := d.self()
	if self.Role.Hosts() {
		s.withdraw(ctx, d)
	}
	for _, id := range d.list.Devices() {
		if _, ok := d.list.Reachable(id); !ok || id == d.Device {
			continue
		}
		if err := s.askMissing(ctx, d, id, ready.Kept[id]); err != nil {
			return err
		}
		if err := s.flush(ctx, d, id); err != nil {
			return err
		}
		if _, ok := d.hosts()[id]; ok {
			// What it said while this PC was away was lost.
			held := s.far(id)
			held.forgetNumber()
			s.askFar(ctx, d, id, held)
		}
		peer, err := s.repository.Peer(ctx, d.Folder, id)
		if err != nil {
			return err
		}
		if peer.Erase > 0 || peer.Unsaid {
			if err := s.erase(ctx, d, id); err != nil {
				return err
			}
		}
	}
	if !self.Role.Hosts() {
		return nil
	}
	if err := s.beginSaid(ctx, d, ""); err != nil {
		return err
	}
	return s.answerHeld(ctx)
}

// withdraw has the devices delete what they are no longer served, also
// where none of them asks for anything, and tells of the sends that the
// person was not told of. change is held.
func (s *service) withdraw(ctx context.Context, d device) {
	v, err := s.serve(ctx, d)
	if err != nil {
		if ctx.Err() == nil {
			s.log.InfoContext(ctx, "it is not known now which bots the devices are served", "err", err)
		}
		return
	}
	if err := s.tellUntold(ctx, d, v); err != nil && ctx.Err() == nil {
		s.log.WarnContext(ctx, "the person is told later of a send that a browser approved", "err", err)
	}
}

// askMissing asks a device for the kept numbers that did not come, up to
// the last one garam has.
func (s *service) askMissing(ctx context.Context, d device, id format.Hash, last int64) error {
	peer, err := s.repository.Peer(ctx, d.Folder, id)
	if err != nil {
		return err
	}
	rows, err := s.repository.Used(ctx, d.Folder, id)
	if err != nil {
		return err
	}
	peer.Marks.Known = max(peer.Marks.Known, last)
	missing := slices.DeleteFunc(format.ReadNumbers(peer.Marks, rows).Missing(askAgain), func(number int64) bool {
		return slices.ContainsFunc(s.held, func(one heldWord) bool { return one.heldNumber == heldNumber{id, number} })
	})
	if len(missing) == 0 {
		return nil
	}
	return s.say(ctx, d, id, format.SayResend, nil, format.ResendData{Numbers: missing})
}

// beginSaid puts the words that came from other devices into their
// chats. Those that a missing number stands before wait for it (Section
// 9.5), but for the message that the owner said to begin.
func (s *service) beginSaid(ctx context.Context, d device, message string) error {
	waiting, err := s.repository.Said(ctx, SaidWaiting)
	if err != nil || len(waiting) == 0 {
		return err
	}
	v, err := s.serve(ctx, d)
	if err != nil {
		s.log.InfoContext(ctx, "words from another device wait", "err", err)
		return nil
	}
	use, err := s.repository.Use(ctx)
	if err != nil {
		return err
	}
	held := map[string]bool{}
	for _, said := range waiting {
		peer, err := s.repository.Peer(ctx, d.Folder, said.Device)
		if err != nil {
			return err
		}
		from, ok := d.list.Reachable(said.Device)
		if !ok || from.Kind == format.KindBrowser && (peer.Void || !use.Web) {
			// Nothing begins for a device that was removed, least of all what
			// waited for a number that can no longer come, and nothing for a
			// browser that is served no more.
			s.log.WarnContext(ctx, "words from a device that is served no more are not begun", "device", said.Device)
			if err := s.repository.SetSaid(ctx, said.Message, SaidUndelivered); err != nil {
				return err
			}
			continue
		}
		if peer.Marks.Through < said.Number && said.Message != message {
			continue
		}
		if held[said.Bot] {
			continue
		}
		err = v.write(ctx, said.Words)
		state := SaidBegun
		switch {
		case err != nil && unsure(err):
			s.log.InfoContext(ctx, "words from another device wait", "err", err)
			held[said.Bot] = true
			continue
		case err != nil:
			s.log.WarnContext(ctx, "words from another device were not taken", "err", err)
			state = SaidUndelivered
		}
		if err := s.repository.SetSaid(ctx, said.Message, state); err != nil {
			return err
		}
	}
	return s.eraseAll(ctx, d)
}

// Waiting implements Service.
func (s *service) Waiting(ctx context.Context) ([]Said, error) {
	if _, err := s.load(ctx); none(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return s.repository.Said(ctx, SaidWaiting)
}

// BeginWaiting implements Service.
func (s *service) BeginWaiting(ctx context.Context, message string) error {
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.active(ctx)
	if err != nil {
		return err
	}
	return s.beginSaid(ctx, d, message)
}

// forgetSaid forgets the words of which nothing more can come: those that
// began, once the hub has no message of what they began, and those that
// will not, once there is no device to tell. change is held.
func (s *service) forgetSaid(ctx context.Context) {
	began, err := s.repository.Began(ctx)
	if err == nil {
		if began, err = s.hub.Chains(ctx, began); err == nil {
			err = s.repository.Drop(ctx, began)
		}
	}
	if err != nil {
		s.log.InfoContext(ctx, "words from other devices are not forgotten yet", "err", err)
		return
	}
	s.dropped = s.now()
}

// sentFor is how long a kept word may be taken (Section 8.5).
const sentFor = 7 * 24 * time.Hour

// newMessage is an ID for a message of the hub's.
func newMessage() string { return rand.Text() }

// refusedFor is the reason the format refused a word with.
func refusedFor(err error) format.Reason {
	switch {
	case errors.Is(err, format.ErrUnknownWord):
		return format.ReasonUnknownWord
	case errors.Is(err, format.ErrIDUsed):
		return format.ReasonIDUsed
	case errors.Is(err, format.ErrWord):
		return format.ReasonWord
	}
	var asked refusal
	if errors.As(err, &asked) {
		return asked.reason
	}
	return reasonOf(err)
}

// refusal refuses a word for a reason the device is told.
type refusal struct{ reason format.Reason }

func (r refusal) Error() string { return "the word is refused: " + string(r.reason) }

var errLimit = errorx.New(errorx.KindResourceExhausted, "the browser was given as much as it may have now")
