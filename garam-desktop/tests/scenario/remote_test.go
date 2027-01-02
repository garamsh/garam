package scenario_test

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	remotesqlite "github.com/garamsh/garam/garam-desktop/internal/remote/sqlite"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

const remoteAccount = "grn:user/ada"

// relay is garam between one PC and one phone: it keeps and carries, and
// notes every byte it was given.
type relay struct {
	mu        sync.Mutex
	list      *format.List
	documents map[format.Hash]format.Signed
	approval  *remote.Carried
	// stream is the PC's connection, nil while it holds none.
	stream chan remote.Event
	// waiting is what the PC is still to take.
	waiting []format.Envelope
	// sent is every envelope, in the order they came.
	sent []format.Envelope
	// seen is every byte of every call that carries some.
	seen  []byte
	calls int
}

func newRelay() *relay { return &relay{documents: map[format.Hash]format.Signed{}} }

func (r *relay) did(carried ...[]byte) {
	r.calls++
	for _, b := range carried {
		r.seen = append(append(r.seen, b...), 0)
	}
}

func (r *relay) at() *remote.Place {
	if r.list == nil {
		return nil
	}
	hash, sequence := r.list.Newest()
	return &remote.Place{ID: r.list.ID(), Hash: hash, Sequence: sequence}
}

func (r *relay) tell(e remote.Event) {
	if r.stream != nil {
		r.stream <- e
	}
}

// listed takes the key documents of the devices the list has now.
func (r *relay) listed() {
	for _, id := range r.list.Devices() {
		if _, ok := r.documents[id]; !ok {
			device, _ := r.list.Device(id)
			r.documents[id] = device.KeyDocument
		}
	}
}

func (r *relay) Standing(context.Context) (remote.Standing, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did()
	return remote.Standing{Account: remoteAccount, Session: "pc", List: r.at()}, nil
}

func (r *relay) SignInAgain(context.Context, string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did()
	return nil
}

func (r *relay) Begin(_ context.Context, entry format.Signed, _ *format.Hash) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did(entry.Document)
	list, err := format.ReadList(remoteAccount, []format.Signed{entry})
	if err != nil {
		return err
	}
	r.list = list
	r.listed()
	return nil
}

func (r *relay) Entries(_ context.Context, _ format.Hash, after int64) ([]format.Signed, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did()
	return r.list.Entries()[after:], nil
}

func (r *relay) Append(_ context.Context, _ format.Hash, entry format.Signed) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did(entry.Document)
	if err := r.list.Append(entry); err != nil {
		return err
	}
	r.listed()
	r.tell(remote.Event{Moved: r.at()})
	return nil
}

func (r *relay) Known(context.Context) ([]remote.Known, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did()
	var all []remote.Known
	for _, id := range r.list.Devices() {
		all = append(all, remote.Known{Device: id, Document: r.documents[id]})
	}
	return all, nil
}

func (r *relay) Publish(_ context.Context, id format.Hash, document format.Signed) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did(document.Document)
	r.documents[id] = document
	return nil
}

func (r *relay) Claim(_ context.Context, _ format.Hash, claim format.Signed) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did(claim.Document)
	return nil
}

func (r *relay) Follow(ctx context.Context, _ format.Hash, on func(remote.Event) error) error {
	stream := make(chan remote.Event, 1024)
	r.mu.Lock()
	r.did()
	r.stream = stream
	stream <- remote.Event{Moved: r.at()}
	for _, e := range r.waiting {
		stream <- remote.Event{Envelope: &e}
	}
	stream <- remote.Event{Ready: &remote.Ready{Now: time.Now(), Kept: map[format.Hash]int64{}}}
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.stream == stream {
			r.stream = nil
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case e := <-stream:
			if err := on(e); err != nil {
				return err
			}
		}
	}
}

func (r *relay) Send(_ context.Context, e format.Envelope, _ bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did(e.Head, e.Ciphertext)
	r.sent = append(r.sent, e)
	return nil
}

func (r *relay) Taken(_ context.Context, _ format.Hash, taken []remote.Name) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did()
	for _, name := range taken {
		r.waiting = slices.DeleteFunc(r.waiting, func(e format.Envelope) bool {
			head, err := format.ReadHead(e)
			return err == nil && head.Class == name.Class && head.Number == name.Number
		})
	}
	return nil
}

// FollowAsks carries no request: this PC's remote use is turned on at it.
func (r *relay) FollowAsks(ctx context.Context, _ func(remote.Asked) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (r *relay) Answer(context.Context, string, remote.Answer) error { return nil }

func (r *relay) BeginApproval(_ context.Context, id format.RandomID, _ format.Kind, way format.Way, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did()
	r.approval = &remote.Carried{ID: id, Way: way}
	return nil
}

func (r *relay) OpenApproval(context.Context) (remote.Carried, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did()
	if r.approval == nil {
		return remote.Carried{}, remote.ErrNoApproval
	}
	return *r.approval, nil
}

func (r *relay) GiveOffer(_ context.Context, _ format.RandomID, part remote.Part, offer format.Signed) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did(offer.Document)
	if part == remote.PartNewOffer {
		r.approval.NewOffer = &offer
	} else {
		r.approval.ListedOffer = &offer
	}
	return nil
}

func (r *relay) GiveHash(_ context.Context, _ format.RandomID, part remote.Part, hash format.Hash) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did()
	if part == remote.PartCommitment {
		r.approval.Commitment = &hash
	} else {
		r.approval.Proof = &hash
	}
	return nil
}

func (r *relay) EndApproval(context.Context, format.RandomID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.did()
	r.approval = nil
	return nil
}

// secrets is the Secret Service that keeps the PC's device keys.
type secrets struct {
	mu     sync.Mutex
	values map[string]remote.Secret
}

func (s *secrets) Available(context.Context) error { return nil }
func (s *secrets) Unlock(context.Context) error    { return nil }

func (s *secrets) Get(_ context.Context, ref string) (remote.Secret, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.values[ref]
	if !ok {
		return "", errorx.New(errorx.KindNotFound, "the keyring holds nothing by that name")
	}
	return v, nil
}

func (s *secrets) Set(_ context.Context, ref string, v remote.Secret) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[ref] = v
	return nil
}

func (s *secrets) Delete(_ context.Context, ref string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.values, ref)
	return nil
}

// confirmed is a person who gives their password every time.
type confirmed struct{}

func (confirmed) Confirm(context.Context, remote.Act) error { return nil }

// phone is a phone over lib/remote, as the app on one is.
type phone struct {
	t         *testing.T
	r         *relay
	device    format.Device
	identity  *ecdsa.PrivateKey
	receiving *ecdh.PrivateKey
	numbers   map[format.Class]int64
	marks     *format.Numbers
	// read is how many of the envelopes it looked at.
	read int
	// heard is every word it opened.
	heard []format.Word
}

func newPhone(t *testing.T, r *relay) *phone {
	t.Helper()
	key := func() (*ecdsa.PrivateKey, []byte) {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		point, err := k.PublicKey.Bytes()
		require.NoError(t, err)
		return k, point
	}
	identity, identityPoint := key()
	_, approvalPoint := key()
	receiving, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	p := &phone{
		t: t, r: r, identity: identity, receiving: receiving, numbers: map[format.Class]int64{}, marks: &format.Numbers{},
		device: format.Device{
			IdentityKey: identityPoint, Kind: format.KindPhone, Name: "My phone", Role: format.RoleViewer,
			Suites:      []int64{format.SuiteAES},
			ApprovalKey: &format.ApprovalKey{Alg: format.AlgorithmP256, Key: approvalPoint},
		},
	}
	document, err := format.KeyDocument{
		Account: remoteAccount, At: time.Now().UnixMilli(), Device: p.device.ID(), Sequence: 1,
		Keys: []format.ReceivingKey{{Key: receiving.PublicKey().Bytes(), Number: 1, Suites: []int64{format.SuiteAES}}},
	}.Sign(identity)
	require.NoError(t, err)
	p.device.KeyDocument = document
	return p
}

// pcDevice is the list's one device that is not the phone.
func (p *phone) pcDevice() format.Hash {
	for _, id := range p.r.list.Devices() {
		if id != p.device.ID() {
			return id
		}
	}
	p.t.Fatal("no PC is listed")
	return format.Hash{}
}

// say seals a word to the PC and has garam carry it.
func (p *phone) say(class format.Class, name string, data any) format.RandomID {
	p.t.Helper()
	word, err := format.NewWord(name, nil, data)
	require.NoError(p.t, err)
	word.Received = p.marks.Through
	raw, err := word.Bytes()
	require.NoError(p.t, err)
	p.r.mu.Lock()
	defer p.r.mu.Unlock()
	to := p.pcDevice()
	device, _ := p.r.list.Device(to)
	document, err := format.NextKeyDocument(p.r.documents[to], p.r.documents[to], remoteAccount, device)
	require.NoError(p.t, err)
	key, ok := document.KeyFor(format.SuiteAES)
	require.True(p.t, ok)
	p.numbers[class]++
	at := time.Now().UnixMilli()
	head := format.Head{
		Account: remoteAccount, At: at, Class: class, From: p.device.ID(), To: to, Key: key.Number,
		Number: p.numbers[class], Suite: format.SuiteAES, Until: at + time.Hour.Milliseconds(),
	}
	if class == format.ClassLive {
		head.Until = at + time.Minute.Milliseconds()
	}
	head.List, _ = p.r.list.Newest()
	envelope, err := format.Seal(head, raw, key.Key, p.identity)
	require.NoError(p.t, err)
	p.r.seen = append(append(p.r.seen, envelope.Head...), envelope.Ciphertext...)
	if class == format.ClassKept {
		p.r.waiting = append(p.r.waiting, envelope)
	}
	p.r.tell(remote.Event{Envelope: &envelope})
	return word.ID
}

// hears opens what came for the phone since it last looked.
func (p *phone) hears() {
	p.t.Helper()
	p.r.mu.Lock()
	defer p.r.mu.Unlock()
	recipient := format.Recipient{
		Account: remoteAccount, Self: p.device.ID(), List: p.r.list,
		Key:     func(int64, int64) *ecdh.PrivateKey { return p.receiving },
		Numbers: func(format.Hash) *format.Numbers { return p.marks },
	}
	for _, e := range p.r.sent[p.read:] {
		if head, err := format.ReadHead(e); err != nil || head.To != p.device.ID() {
			continue
		}
		taken, err := recipient.Open(e, time.Now().UnixMilli())
		require.NoError(p.t, err)
		word, err := taken.Word()
		p.marks.Apply(taken.Change)
		if err == nil {
			p.heard = append(p.heard, word)
		}
	}
	p.read = len(p.r.sent)
}

// answered waits for the word name that answers id.
func (p *phone) answered(id format.RandomID, name string) format.Word {
	p.t.Helper()
	var found format.Word
	require.Eventually(p.t, func() bool {
		p.hears()
		for _, w := range p.heard {
			if w.Name == name && w.Answers != nil && *w.Answers == id {
				found = w
				return true
			}
		}
		return false
	}, 20*time.Second, 20*time.Millisecond, "the PC answered %s", name)
	return found
}

func readWord[T any](t *testing.T, w format.Word) T {
	t.Helper()
	var data T
	require.NoError(t, w.Read(&data))
	return data
}

// views asks for the lists.
func (p *phone) views() format.ViewData {
	p.t.Helper()
	return readWord[format.ViewData](p.t, p.answered(p.say(format.ClassLive, format.SayViewGet, format.ViewGetData{}), format.SayView))
}

func (p *phone) receipt(id format.RandomID) format.ReceiptData {
	p.t.Helper()
	return readWord[format.ReceiptData](p.t, p.answered(id, format.SayReceipt))
}

// TestRemote_APhoneIsApprovedReadsWritesAndAnswers is one PC put
// together as the app puts it, and a phone over lib/remote, with a relay
// between them that can read nothing they say.
func TestRemote_APhoneIsApprovedReadsWritesAndAnswers(t *testing.T) {
	// The wall's time, as the app tells it: what a device is served is
	// what was said since the PC knew the bot runs isolated.
	s := beginWith(t, func(p *app.HubParts) { p.Now = time.Now })
	ctx := t.Context()
	bot, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{
		Name: "quillbot", Role: "Writer", SOUL: "You write.", Harness: "claude-code",
	})
	require.NoError(t, err)
	s.serve(t)

	r := newRelay()
	service := app.NewRemoteDevices(s.hub, app.RemoteDevicesParts{
		Repository: remotesqlite.New(s.db),
		Keyring:    &secrets{values: map[string]remote.Secret{}},
		Relay:      r,
		Confirmer:  confirmed{},
		Daemon:     place.New(nil),
		Speech:     app.NewSpeech(nil, ""),
		Person:     func() (string, error) { return remoteAccount, nil },
		LookEvery:  100 * time.Millisecond,
	})
	running, stop := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		service.Run(running)
	}()
	t.Cleanup(func() {
		stop()
		<-ended
	})

	// Off until the person turns it on: garam is asked nothing.
	time.Sleep(500 * time.Millisecond)
	r.mu.Lock()
	require.Zero(t, r.calls, "a PC with remote use off asked garam")
	r.mu.Unlock()

	require.NoError(t, service.TurnOn(ctx, remote.Begin{Name: "Studio PC", Role: format.RoleBoth}))

	// The phone scans the code the PC shows, and the person confirms.
	p := newPhone(t, r)
	shown, err := service.Approve(ctx, format.KindPhone, format.WayQR)
	require.NoError(t, err)
	scanned, err := format.AsNew{Account: remoteAccount, Device: p.device, Identity: p.identity}.Scan(shown.Code, time.Now())
	require.NoError(t, err)
	var carried remote.Carried
	require.Eventually(t, func() bool {
		carried, err = r.OpenApproval(ctx)
		return err == nil && carried.ListedOffer != nil
	}, 20*time.Second, 20*time.Millisecond, "the PC gave its offer")
	offer, proof, _, err := scanned.Offer(*carried.ListedOffer, time.Now())
	require.NoError(t, err)
	require.NoError(t, r.GiveOffer(ctx, carried.ID, remote.PartNewOffer, offer))
	require.NoError(t, r.GiveHash(ctx, carried.ID, remote.PartProof, proof))
	require.Eventually(t, func() bool { return service.Approval().Step == remote.StepConfirm },
		20*time.Second, 20*time.Millisecond, "the PC has the phone's offer")
	_, err = service.ConfirmApproval(ctx, service.Approval().ID)
	require.NoError(t, err)

	// The lists.
	var view format.ViewData
	require.Eventually(t, func() bool {
		view = p.views()
		return len(view.Bots) == 1
	}, 20*time.Second, 100*time.Millisecond, "the PC serves its bot")
	assert.Equal(t, "quillbot", view.Bots[0].Name)

	// Said on the PC, with a file.
	_, err = s.hub.Messages.Send(ctx, message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: bot.ID, Body: "Read the ledger please.",
		Files: []message.Upload{{Name: "ledger-2026.csv", Type: "text/csv", Data: []byte("a,b\n1,2\n")}},
	})
	require.NoError(t, err)
	s.wake(t, bot.ID)

	// What the person writes on the phone, and the chat as it reads it.
	written := p.say(format.ClassKept, format.SayChatWrite, format.ChatWriteData{
		Bot: view.Bots[0].ID, Text: "Now sum the second column.", WrittenAt: time.Now().UnixMilli(),
	})
	receipt := p.receipt(written)
	require.Equal(t, format.OutcomeReceived, receipt.Outcome, "%s", receipt.Reason)
	page := readWord[format.ChatPageData](t, p.answered(
		p.say(format.ClassLive, format.SayChatGet, format.ChatGetData{Chat: receipt.Chat}), format.SayChatPage))
	var texts []string
	var files int64
	for _, item := range page.Items {
		if item.Text != nil {
			texts = append(texts, *item.Text)
		}
		files += item.Files
	}
	assert.Contains(t, texts, "Read the ledger please.")
	assert.Contains(t, texts, "Now sum the second column.")
	assert.Equal(t, int64(1), files, "the phone is told of the file, and never its name")
	require.Eventually(t, func() bool {
		conversation, err := s.hub.Messages.Conversation(ctx, participant.OwnerID, bot.ID)
		require.NoError(t, err)
		return slices.ContainsFunc(conversation, func(e message.Entry) bool { return e.Body == "Now sum the second column." })
	}, 20*time.Second, 20*time.Millisecond, "the PC keeps what the phone wrote")

	// The bot asks, and the person answers on the phone.
	asked := s.call(t, bot.ID, hubtool.AskInChat, map[string]any{
		"kind": "choose", "question": "Which currency?",
		"choices": []map[string]string{{"label": "Won"}, {"label": "Euro"}},
	})
	require.False(t, asked.IsError, text(t, asked))
	var card format.WaitingEntry
	require.Eventually(t, func() bool {
		at := slices.IndexFunc(p.views().Entries, func(e format.WaitingEntry) bool { return e.Text == "Which currency?" })
		if at < 0 {
			return false
		}
		card = p.views().Entries[at]
		return true
	}, 30*time.Second, 200*time.Millisecond, "the card waits on the phone")
	require.True(t, card.Here)
	require.Len(t, card.Buttons, 2)
	pressed := p.receipt(p.say(format.ClassKept, format.SayCardAnswer, format.CardAnswerData{
		Card: card.ID, Digest: card.Digest, Action: "accept", Pick: card.Buttons[1].Const,
	}))
	require.Equal(t, format.OutcomeReceived, pressed.Outcome, "%s", pressed.Reason)
	require.Eventually(t, func() bool {
		cards, err := s.hub.Cards.OpenCards(ctx)
		require.NoError(t, err)
		return len(cards) == 0
	}, 20*time.Second, 20*time.Millisecond, "the card is answered on the PC")

	// garam carried all of it and read none of it.
	r.mu.Lock()
	defer r.mu.Unlock()
	seen := string(r.seen)
	require.Contains(t, seen, "Studio PC", "the search finds what garam is told: a device's name")
	for _, secret := range []string{
		"quillbot", "Read the ledger please.", "Now sum the second column.", "ledger-2026.csv", "Which currency?", "Euro",
	} {
		assert.NotContains(t, seen, secret)
	}
}
