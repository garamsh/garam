package remote_test

import (
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

type envelopeCase struct {
	Name string      `json:"name"`
	To   remote.Hash `json:"to"`
	// Now is the recipient's clock.
	Now int64 `json:"now"`
	// Highest is the highest number taken of the sender and class. Of
	// kept, all up to it are used or have ended, and their rows are gone.
	Highest  int64           `json:"highest,omitempty"`
	Envelope remote.Envelope `json:"envelope"`
	// Word is the word as it was sealed. It is there for a word that is
	// refused once it was opened, too.
	Word    string `json:"word,omitempty"`
	Refused string `json:"refused,omitempty"`
}

type envelopeVectors struct {
	Account string `json:"account"`
	// Keys are the private receiving keys, by device and number.
	Keys    map[string]map[int64]remote.Bytes `json:"keys"`
	Entries []remote.Signed                   `json:"entries"`
	Leaving remote.Signed                     `json:"leaving"`
	Cases   []envelopeCase                    `json:"cases"`
	// Ended are heads whose ciphertext garam deleted.
	Ended []envelopeCase `json:"ended"`
}

const day = 24 * 60 * minute

// private is the receiving key of that number, nil where the key
// document in the device's entry has none under it for suite.
func (f envelopeVectors) private(t *testing.T, of remote.Hash, number, suite int64) *ecdh.PrivateKey {
	t.Helper()
	l, err := remote.ReadList(f.Account, f.Entries, nil)
	require.NoError(t, err)
	device, ok := l.Device(of)
	require.True(t, ok)
	document, err := remote.NextKeyDocument(device.KeyDocument, device.KeyDocument, f.Account, device)
	require.NoError(t, err)
	for _, key := range document.Keys {
		if key.Number != number || !slices.Contains(key.Suites, suite) {
			continue
		}
		curve := ecdh.X25519()
		if suite == remote.SuiteAES {
			curve = ecdh.P256()
		}
		private, err := curve.NewPrivateKey(f.Keys[of.String()][number])
		require.NoError(t, err)
		return private
	}
	return nil
}

// head is a head from one actor to another that nothing is wrong with.
func head(from, to actor, list *remote.List, class remote.Class) remote.Head {
	newest, _ := list.Newest()
	until := map[remote.Class]int64{remote.ClassKept: 7 * day, remote.ClassLive: 2 * minute, remote.ClassLatest: 30 * day}
	return remote.Head{
		Account: account, At: now, Class: class, From: from.id(), Key: 1, List: newest, Number: 1,
		Suite: to.device.Suites[0], To: to.id(), Until: now + until[class], V: 1,
	}
}

func say(t *testing.T, name string, data any) string {
	t.Helper()
	word, err := remote.NewWord(name, nil, data)
	require.NoError(t, err)
	b, err := word.Bytes()
	require.NoError(t, err)
	return string(b)
}

// sealBody seals any body, as the specification writes it and not by
// the package's own code.
func sealBody(t *testing.T, h remote.Head, body []byte, from, to actor) remote.Envelope {
	t.Helper()
	h.Enc, h.CiphertextHash = nil, nil
	document, err := remote.Encode(h)
	require.NoError(t, err)
	key, err := hpke.NewDHKEMPublicKey(to.receiving(h.Suite).PublicKey())
	require.NoError(t, err)
	cipher := hpke.ChaCha20Poly1305()
	if h.Suite == 2 {
		cipher = hpke.AES256GCM()
	}
	enc, sender, err := hpke.NewSender(key, hpke.HKDFSHA256(), cipher, append([]byte("remote-devices/v1/seal\x00"), document...))
	require.NoError(t, err)
	ciphertext, err := sender.Seal(nil, body)
	require.NoError(t, err)
	hash := remote.Hash(sha256.Sum256(ciphertext))
	h.Enc, h.CiphertextHash = enc, &hash
	document, err = remote.Encode(h)
	require.NoError(t, err)
	signed := signRaw(t, "envelope", document, from.identity)
	return remote.Envelope{Head: signed.Document, Signature: signed.Signature, Ciphertext: ciphertext}
}

func body(size int, word string) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(word)))
	return append(append(b, word...), make([]byte, size-4-len(word))...)
}

func TestOpen_Vectors(t *testing.T) {
	c := newCast(t, 8)
	l := listed(t, c.pc, c.laptop, c.phone, c.browser)
	otherPhone := newActor(t, remote.KindPhone, remote.RoleViewer, "Second phone", []int64{1})
	future := newActor(t, remote.KindPhone, remote.RoleViewer, "Newer phone", []int64{1, 9})
	gone := newActor(t, remote.KindPhone, remote.RoleViewer, "Removed phone", []int64{1})
	left := newActor(t, remote.KindBrowser, remote.RoleViewer, "Left browser", []int64{2})
	take := func(entry remote.Signed, err error) {
		require.NoError(t, err)
		require.NoError(t, l.Take(entry))
	}
	take(l.SignAddUnchecked(otherPhone.device, now, c.pc.id(), c.pc.approval))
	take(l.SignAddUnchecked(future.device, now, c.pc.id(), c.pc.approval))
	take(l.SignAddUnchecked(gone.device, now, c.pc.id(), c.pc.approval))
	take(l.SignRemove(gone.id(), now, c.pc.id(), c.pc.approval))
	take(l.SignAddUnchecked(left.device, now, c.pc.id(), c.pc.approval))
	entry, _ := l.Newest()
	leaving, err := remote.Leaving{Account: account, Device: left.id(), Entry: entry}.Sign(left.identity)
	require.NoError(t, err)

	made := envelopeVectors{Account: account, Entries: l.Entries(), Leaving: leaving, Keys: map[string]map[int64]remote.Bytes{}}
	for _, one := range []actor{c.pc, c.laptop, c.phone, c.browser, otherPhone, future} {
		own := map[int64]remote.Bytes{}
		for _, key := range one.device.Suites {
			own[one.number(key)] = one.private(one.number(key)).Bytes()
		}
		made.Keys[one.id().String()] = own
	}
	add := func(name string, to actor, e remote.Envelope, word, refused string, change ...func(*envelopeCase)) {
		one := envelopeCase{Name: name, To: to.id(), Now: now, Envelope: e, Word: word, Refused: refused}
		for _, f := range change {
			f(&one)
		}
		made.Cases = append(made.Cases, one)
	}
	seal := func(h remote.Head, word string, from, to actor) remote.Envelope {
		e, err := remote.Seal(h, []byte(word), to.receiving(h.Suite).PublicKey().Bytes(), from.identity)
		require.NoError(t, err)
		return e
	}
	at := func(clock int64) func(*envelopeCase) { return func(one *envelopeCase) { one.Now = clock } }

	ask := say(t, remote.SayViewGet, remote.ViewGetData{})
	write := say(t, remote.SayChatWrite, remote.ChatWriteData{Bot: "b1", Text: "안녕 👋", WrittenAt: now})
	live := head(c.phone, c.pc, l, remote.ClassLive)
	kept := head(c.phone, c.pc, l, remote.ClassKept)
	good := seal(live, ask, c.phone, c.pc)
	add("a phone asks", c.pc, good, ask, "")
	add("a phone writes", c.pc, seal(kept, write, c.phone, c.pc), write, "")
	byBrowser := head(c.browser, c.pc, l, remote.ClassLive)
	byBrowser.Suite, byBrowser.Key = 2, c.pc.number(2)
	add("a browser asks, by suite 2", c.pc, seal(byBrowser, ask, c.browser, c.pc), ask, "")
	asked := remote.NewRandomID()
	no, err := remote.NewWord(remote.SayRefused, &asked, remote.RefusedData{Reason: remote.ReasonUnknown})
	require.NoError(t, err)
	noBytes, err := no.Bytes()
	require.NoError(t, err)
	refusal := string(noBytes)
	add("a host answers a phone", c.phone, seal(head(c.pc, c.phone, l, remote.ClassLive), refusal, c.pc, c.phone), refusal, "")
	add("a host answers a browser, by suite 2", c.browser, seal(head(c.pc, c.browser, l, remote.ClassLive), refusal, c.pc, c.browser), refusal, "")
	otherCurve := byBrowser
	otherCurve.Key = c.pc.number(1)
	add("by suite 2 to the key number of suite 1", c.pc, seal(otherCurve, ask, c.browser, c.pc), ask, "key")
	offCurve := seal(byBrowser, ask, c.browser, c.pc)
	sent, err := remote.ReadHead(offCurve)
	require.NoError(t, err)
	was, err := remote.Bytes(sent.Enc).MarshalText()
	require.NoError(t, err)
	wrong, err := remote.Bytes(append([]byte{4}, make([]byte, 64)...)).MarshalText()
	require.NoError(t, err)
	add("by suite 2 with an enc that is not on the curve", c.pc, rehead(t, offCurve, c.browser, string(was), string(wrong)), ask, "open")
	letter := say(t, remote.SayLetter, remote.LetterData{Bot: "b1", Name: "Ada", To: "b2", Text: "Hello"})
	add("a letter between two computers", c.laptop, seal(head(c.pc, c.laptop, l, remote.ClassKept), letter, c.pc, c.laptop), letter, "")
	erase := say(t, remote.SayErase, remote.EraseData{Items: []remote.ItemRef{{Kind: "chat", ID: "c1"}}})
	endless := head(c.pc, c.phone, l, remote.ClassLatest)
	endless.Until = 0
	add("a word to delete, without an end, a year later", c.phone, seal(endless, erase, c.pc, c.phone), erase, "", at(now+365*day))
	older := live
	older.List = l.ID()
	add("a sender that knows an older entry", c.pc, seal(older, ask, c.phone, c.pc), ask, "")
	for _, size := range []int{1020, 1021, 4092, 16380, 65532} {
		long := strings.TrimSuffix(ask, "}") + strings.Repeat(" ", size-len(ask)) + "}"
		add("a word of "+itoa(size)+" bytes", c.pc, seal(live, long, c.phone, c.pc), long, "")
	}

	// The sizes and the form.
	cut := good
	cut.Ciphertext = cut.Ciphertext[:len(cut.Ciphertext)-1]
	add("a ciphertext of no known size", c.pc, cut, "", "size")
	headless := good
	plain := live
	document, err := remote.Encode(plain)
	require.NoError(t, err)
	signed := signRaw(t, "envelope", document, c.phone.identity)
	headless.Head, headless.Signature = signed.Document, signed.Signature
	add("a head without its last two members", c.pc, headless, "", "form")
	rewrite := func(oldNew ...string) remote.Envelope {
		return rehead(t, good, c.phone, oldNew...)
	}
	add("a head of version 2", c.pc, rewrite(`"v":1`, `"v":2`), "", "version")
	add("a head with another member", c.pc, rewrite(`"v":1`, `"v":1,"x":1`), "", "form")

	read, err := remote.ReadHead(good)
	require.NoError(t, err)
	_, err = remote.ReadHead(cut)
	requireRefused(t, "size", err)
	add("a head without the ciphertext's hash", c.pc, rewrite(`"ciphertextHash":"`+read.CiphertextHash.String()+`",`, ""), "", "form")
	add("a head without the encapsulated key", c.pc, rewrite(`"enc":"`+string(must(t, read.Enc))+`",`, ""), "", "form")

	// Who and to whom.
	add("for another device", c.laptop, good, "", "recipient")
	add("of another account", c.pc, rewrite("user/1000", "user/1001"), "", "recipient")
	stranger := newActor(t, remote.KindPhone, remote.RoleViewer, "Stranger", []int64{1})
	add("from a device that is not listed", c.pc, seal(head(stranger, c.pc, l, remote.ClassLive), ask, stranger, c.pc), "", "sender")
	add("from a device that was removed", c.pc, seal(head(gone, c.pc, l, remote.ClassLive), ask, gone, c.pc), "", "sender")
	byLeft := head(left, c.pc, l, remote.ClassLive)
	byLeft.Suite = 2
	add("from a browser that left", c.pc, seal(byLeft, ask, left, c.pc), "", "sender")
	add("between two phones", otherPhone, seal(head(c.phone, otherPhone, l, remote.ClassLive), ask, c.phone, otherPhone), "", "role")
	forged := good
	forged.Signature = signRaw(t, "envelope", good.Head, c.laptop.identity).Signature
	add("signed by another device", c.pc, forged, "", "signature")
	forged.Signature = signRaw(t, "session", good.Head, c.phone.identity).Signature
	add("signed for another purpose", c.pc, forged, "", "signature")
	unknown := live
	unknown.List = stranger.id()
	add("naming an entry this device does not have", c.pc, seal(unknown, ask, c.phone, c.pc), "", "list_unknown")
	suite := head(c.pc, c.phone, l, remote.ClassLive)
	suite.Suite = 2
	add("of a suite the recipient's entry does not name", c.phone, seal(suite, refusal, c.pc, c.phone), "", "suite")
	add("of a suite nobody knows", c.pc, rewrite(`"suite":1`, `"suite":7`), "", "suite")
	add("of a suite the recipient's entry names and this version has not", future, rehead(t, seal(head(c.pc, future, l, remote.ClassLive), refusal, c.pc, future), c.pc, `"suite":1`, `"suite":9`), "", "suite")
	changed := good
	changed.Ciphertext = append([]byte(nil), good.Ciphertext...)
	changed.Ciphertext[0] ^= 1
	add("a changed ciphertext", c.pc, changed, "", "ciphertext")

	// Times and numbers.
	timed := func(name, refused string, class remote.Class, clock int64, change func(*remote.Head)) {
		h := head(c.phone, c.pc, l, class)
		change(&h)
		word := map[remote.Class]string{remote.ClassKept: write, remote.ClassLive: ask}[class]
		if word == "" {
			word = ask
		}
		if refused != "" {
			add(name, c.pc, seal(h, word, c.phone, c.pc), "", refused, at(clock))
			return
		}
		add(name, c.pc, seal(h, word, c.phone, c.pc), word, "", at(clock))
	}
	same := func(*remote.Head) {}
	timed("5 minutes ahead of the recipient", "", remote.ClassLive, now-5*minute, same)
	timed("more than 5 minutes ahead", "clock", remote.ClassLive, now-5*minute-1, same)
	timed("5 minutes after its end", "", remote.ClassKept, now+7*day+5*minute, same)
	timed("more than 5 minutes after its end", "ended", remote.ClassKept, now+7*day+5*minute+1, same)
	timed("a kept one of more than 7 days", "class", remote.ClassKept, now, func(h *remote.Head) { h.Until++ })
	timed("a live one of more than 2 minutes", "class", remote.ClassLive, now, func(h *remote.Head) { h.Until++ })
	timed("a latest one of more than 30 days", "class", remote.ClassLatest, now, func(h *remote.Head) { h.Until++ })
	timed("a kept one without an end", "class", remote.ClassKept, now, func(h *remote.Head) { h.Until = 0 })
	timed("one that ends as it begins", "class", remote.ClassLive, now, func(h *remote.Head) { h.Until = h.At })
	timed("the number 0", "class", remote.ClassKept, now, func(h *remote.Head) { h.Number = 0 })
	timed("a class nobody knows", "class", "later", now, func(h *remote.Head) { h.Until = now + minute })
	highest := func(n int64) func(*envelopeCase) { return func(one *envelopeCase) { one.Highest = n } }
	second := live
	second.Number = 2
	add("a live number after the highest", c.pc, seal(second, ask, c.phone, c.pc), ask, "", highest(1))
	add("a live number that was seen", c.pc, seal(second, ask, c.phone, c.pc), "", "seen", highest(2))
	seen := head(c.pc, c.phone, l, remote.ClassLatest)
	add("a latest number that was seen", c.phone, seal(seen, erase, c.pc, c.phone), "", "seen", highest(1))
	add("a kept number that has ended", c.pc, seal(kept, write, c.phone, c.pc), "", "ended", highest(1))

	// Opening.
	oldKey := live
	oldKey.Key = 2
	add("sealed to a key the recipient does not have", c.pc, seal(oldKey, ask, c.phone, c.pc), "", "key")
	add("sealed to another device's key", c.pc, seal(live, ask, c.phone, c.laptop), "", "open")
	stolen := good
	s := resign(t, "envelope", remote.Signed{Document: good.Head}, otherPhone.identity, c.phone.id().String(), otherPhone.id().String())
	stolen.Head, stolen.Signature = s.Document, s.Signature
	add("another device signs for a ciphertext it took", c.pc, stolen, "", "open")
	for _, one := range [][2]string{{"number", `"number":1`}, {"class", `"class":"live"`}, {"until", `"until":` + itoa(int(live.Until))}} {
		to := map[string]string{"number": `"number":9`, "class": `"class":"latest"`, "until": `"until":` + itoa(int(live.Until-1))}[one[0]]
		add("the sender signs another "+one[0]+" for the same ciphertext", c.pc, rewrite(one[1], to), "", "open")
	}
	zeros := strings.Repeat("A", 43)
	enc := string(must(t, encOf(t, good)))
	add("an encapsulated key of zeros", c.pc, rewrite(enc, zeros), "", "open")
	raw := func(name string, b []byte) {
		add(name, c.pc, sealBody(t, live, b, c.phone, c.pc), "", "open")
	}
	ownWay := sealBody(t, live, body(1024, ask), c.phone, c.pc)
	add("sealed by another writer", c.pc, ownWay, ask, "")
	dirty := body(1024, ask)
	dirty[1023] = 1
	raw("a padding byte that is not zero", dirty)
	raw("a length beyond the body", append([]byte{0, 0, 4, 0}, make([]byte, 1020)...))
	raw("a word padded further than it needs", body(4096, ask))

	// Words that are opened and then refused.
	odd := strings.Replace(ask, remote.SayViewGet, "terminal.open", 1)
	add("a word nobody knows", c.pc, seal(kept, odd, c.phone, c.pc), odd, "unknown_word")
	add("a word in another class", c.pc, seal(kept, ask, c.phone, c.pc), ask, "word")
	add("a viewer says a host's word", c.pc, seal(live, refusal, c.phone, c.pc), refusal, "word")
	add("a word that is not JSON", c.pc, seal(live, "hello", c.phone, c.pc), "", "word")
	nameless := strings.Replace(ask, `"oldest":1`, `"oldest":0`, 1)
	add("a word whose oldest number is 0", c.pc, seal(live, nameless, c.phone, c.pc), "", "word")

	// Two things wrong at once: the earlier check gives the reason.
	twice := func(name, refused string, to actor, e remote.Envelope, change ...func(*envelopeCase)) {
		add("two faults, "+name, to, e, "", refused, change...)
	}
	change := func(h remote.Head, f func(*remote.Head)) remote.Head { f(&h); return h }
	spoilt := func(e remote.Envelope) remote.Envelope {
		e.Ciphertext = append([]byte(nil), e.Ciphertext...)
		e.Ciphertext[0] ^= 1
		return e
	}
	signedBy := func(e remote.Envelope, key actor) remote.Envelope {
		e.Signature = signRaw(t, "envelope", e.Head, key.identity).Signature
		return e
	}
	long := headless
	long.Ciphertext = cut.Ciphertext
	twice("the size and the form", "size", c.pc, long)
	twice("the form and the account", "form", c.pc, rewrite(`"v":1`, `"v":1,"x":1`, "user/1000", "user/1001"))
	twice("the recipient and the sender", "recipient", c.laptop, seal(head(stranger, c.pc, l, remote.ClassLive), ask, stranger, c.pc))
	twice("the sender and the roles", "sender", c.phone, seal(head(stranger, c.phone, l, remote.ClassLive), ask, stranger, c.phone))
	twice("the roles and the signature", "role", otherPhone, signedBy(seal(head(c.phone, otherPhone, l, remote.ClassLive), ask, c.phone, otherPhone), c.laptop))
	twice("the signature and the list", "signature", c.pc, signedBy(seal(unknown, ask, c.phone, c.pc), c.laptop))
	listAndSuite := unknown
	listAndSuite.Suite = 2
	twice("the list and the suite", "list_unknown", c.phone, seal(change(listAndSuite, func(h *remote.Head) { h.From, h.To = c.pc.id(), c.phone.id() }), refusal, c.pc, c.phone))
	twice("the suite and the ciphertext", "suite", c.phone, spoilt(seal(suite, refusal, c.pc, c.phone)))
	late := func(one *envelopeCase) { one.Now = live.Until + 6*minute }
	twice("the ciphertext and the end", "ciphertext", c.pc, spoilt(good), late)
	twice("the class and the clock", "class", c.pc, seal(change(live, func(h *remote.Head) { h.At += 6 * minute; h.Number = 0; h.Until += 6 * minute }), ask, c.phone, c.pc))
	twice("the end and the number", "ended", c.pc, good, late, highest(1))
	twice("the end and the key", "ended", c.pc, seal(oldKey, ask, c.phone, c.pc), late)
	twice("the number and the key", "seen", c.pc, seal(oldKey, ask, c.phone, c.pc), highest(1))
	twice("the key and the opening", "key", c.pc, seal(oldKey, ask, c.phone, c.laptop))
	twice("the opening and the word", "open", c.pc, seal(live, odd, c.phone, c.laptop))
	twice("the number that ended and the word", "ended", c.pc, seal(kept, ask, c.phone, c.pc), highest(1))

	// Heads alone.
	ended := func(name, refused string, to actor, e remote.Envelope, now int64, f ...func(*envelopeCase)) {
		e.Ciphertext = nil
		one := envelopeCase{Name: name, To: to.id(), Now: now, Envelope: e, Refused: refused}
		for _, change := range f {
			change(&one)
		}
		made.Ended = append(made.Ended, one)
	}
	keptOne, over := seal(kept, write, c.phone, c.pc), kept.Until+5*minute+1
	keptOf := func(f func(*remote.Head)) remote.Envelope { return seal(change(kept, f), write, c.phone, c.pc) }
	ended("a head that ended", "", c.pc, keptOne, over)
	ended("a head that ended a year ago", "", c.pc, keptOne, over+365*day)
	ended("a head that ended, sealed to a key that is gone", "", c.pc, keptOf(func(h *remote.Head) { h.Key = 9 }), over)
	ended("5 minutes after its end", "not_ended", c.pc, keptOne, over-1)
	ended("a head that is still worth something", "not_ended", c.pc, keptOne, now)
	ended("a live head", "class", c.pc, good, over)
	ended("a latest head without an end", "class", c.phone, seal(endless, erase, c.pc, c.phone), over)
	ended("a kept head without an end", "class", c.pc, keptOf(func(h *remote.Head) { h.Until = 0 }), over)
	ended("a kept head of more than 7 days", "class", c.pc, keptOf(func(h *remote.Head) { h.Until++ }), over+1)
	ended("a kept head that ends before it begins", "class", c.pc, keptOf(func(h *remote.Head) { h.Until = 1 }), over)
	ended("a kept head with the number 0", "class", c.pc, keptOf(func(h *remote.Head) { h.Number = 0 }), over)
	withBody := keptOne
	endedCount := len(made.Ended)
	ended("a head that has its ciphertext", "size", c.pc, keptOne, over)
	made.Ended[endedCount].Envelope = withBody
	badForm := keptOne
	badForm.Head = append([]byte(" "), keptOne.Head...)
	ended("a head in another form", "form", c.pc, signedBy(badForm, c.phone), over)
	ended("a head for another device", "recipient", c.laptop, keptOne, over)
	ended("a head from a device that is not listed", "sender", c.pc, seal(head(stranger, c.pc, l, remote.ClassKept), write, stranger, c.pc), over)
	ended("a head from a browser that left", "sender", c.pc, seal(change(byLeft, func(h *remote.Head) { h.Class, h.Until = remote.ClassKept, kept.Until }), write, left, c.pc), over)
	ended("a head between two phones", "role", otherPhone, seal(head(c.phone, otherPhone, l, remote.ClassKept), write, c.phone, otherPhone), over)
	ended("a head that another device signed", "signature", c.pc, signedBy(keptOne, c.laptop), over)
	ended("a head that names an unknown entry", "list_unknown", c.pc, keptOf(func(h *remote.Head) { h.List = stranger.id() }), over)

	file := vectors(t, "envelopes.json", made)
	for _, tc := range file.Ended {
		t.Run("ended/"+tc.Name, func(t *testing.T) {
			l, err := remote.ReadList(file.Account, file.Entries, []remote.Signed{file.Leaving})
			require.NoError(t, err)
			numbers := remote.ReadNumbers(remote.Marks{Known: 1}, nil)
			r := remote.Recipient{
				Account: file.Account, Self: tc.To, List: l, Numbers: func(remote.Hash) *remote.Numbers { return numbers },
			}
			h, change, err := r.Ended(tc.Envelope, tc.Now)
			requireRefused(t, tc.Refused, err)
			if err != nil {
				require.Zero(t, change)
				return
			}
			require.Equal(t, int64(1), h.Number)
			numbers.Apply(change)
			require.Equal(t, int64(1), numbers.Through)
		})
	}
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			l, err := remote.ReadList(file.Account, file.Entries, []remote.Signed{file.Leaving})
			require.NoError(t, err)
			opened := false
			r := remote.Recipient{
				Account: file.Account, Self: tc.To, List: l,
				Key: func(number, suite int64) *ecdh.PrivateKey {
					opened = true
					return file.private(t, tc.To, number, suite)
				},
				Numbers: func(remote.Hash) *remote.Numbers {
					return remote.ReadNumbers(remote.Marks{Live: tc.Highest, Latest: tc.Highest, Through: tc.Highest}, nil)
				},
			}
			taken, err := r.Open(tc.Envelope, tc.Now)
			wordRefused := tc.Refused == "word" || tc.Refused == "unknown_word"
			word, refused := remote.Word{}, error(nil)
			if wordRefused {
				require.NoError(t, err, "the envelope is taken")
				_, refused = taken.Word()
				requireRefused(t, tc.Refused, refused)
			} else {
				requireRefused(t, tc.Refused, err)
			}
			afterOpening := map[string]bool{"": true, "key": true, "open": true, "word": true, "unknown_word": true}
			if tc.Refused != "ended" {
				require.Equal(t, afterOpening[tc.Refused], opened, "whether the key was asked for")
			}
			if err != nil {
				require.Zero(t, taken)
				return
			}
			marks := taken.Change.Marks
			number := map[remote.Class]int64{remote.ClassKept: marks.Through, remote.ClassLive: marks.Live, remote.ClassLatest: marks.Latest}
			require.Equal(t, taken.Head.Number, number[taken.Head.Class], "the number is used, also where the word is refused")
			if tc.Refused == "" {
				word, refused = taken.Word()
				require.NoError(t, refused)
				require.Equal(t, tc.To, taken.Head.To)
				require.Equal(t, word.ID, *taken.ID)
				got, err := json.Marshal(word)
				require.NoError(t, err)
				require.JSONEq(t, tc.Word, string(got))
			}
		})
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func encOf(t *testing.T, e remote.Envelope) remote.Bytes {
	t.Helper()
	h, err := remote.ReadHead(e)
	require.NoError(t, err)
	return h.Enc
}

func TestRecipient_ThatIsNotListed(t *testing.T) {
	c := newCast(t, 9)
	l := listed(t, c.pc, c.phone)
	e, err := remote.Seal(head(c.pc, c.laptop, l, remote.ClassKept), []byte("{}"), c.laptop.x25519.PublicKey().Bytes(), c.pc.identity)
	require.NoError(t, err)
	_, err = remote.Recipient{Account: account, Self: c.laptop.id(), List: l}.Open(e, now)
	requireRefused(t, "recipient", err)
}

func TestSeal_Refuses(t *testing.T) {
	c := newCast(t, 10)
	l := listed(t, c.pc, c.phone)
	h := head(c.phone, c.pc, l, remote.ClassKept)
	key := c.pc.x25519.PublicKey().Bytes()
	_, err := remote.Seal(h, make([]byte, remote.MaxWord), key, c.phone.identity)
	require.NoError(t, err)
	_, err = remote.Seal(h, make([]byte, remote.MaxWord+1), key, c.phone.identity)
	requireRefused(t, "size", err)
	_, err = remote.Seal(h, nil, make([]byte, 32), c.phone.identity)
	require.Error(t, err, "a key that gives a secret of zeros")
	_, err = remote.Seal(h, nil, key[:31], c.phone.identity)
	require.Error(t, err)
	h.Suite = 3
	_, err = remote.Seal(h, nil, key, c.phone.identity)
	requireRefused(t, "suite", err)
}

func TestChooseKey_TheRecipientsFirstSuite(t *testing.T) {
	c := newCast(t, 11)
	keys := func(suites ...int64) remote.KeyDocument {
		return remote.KeyDocument{Keys: []remote.ReceivingKey{{Number: 4, Suites: suites}}}
	}
	for _, tc := range []struct {
		wants []int64
		keys  remote.KeyDocument
		suite int64
	}{
		{[]int64{1, 2}, keys(1, 2), 1}, {[]int64{2, 1}, keys(1, 2), 2}, {[]int64{9, 2}, keys(9, 2), 2}, {[]int64{1, 2}, keys(2), 2}, {[]int64{9}, keys(9), 0},
	} {
		device := c.pc.device
		device.Suites = tc.wants
		suite, key, err := remote.ChooseKey(device, tc.keys)
		if tc.suite == 0 {
			requireRefused(t, "suite", err)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, tc.suite, suite)
		require.Equal(t, int64(4), key.Number)
	}
}

func TestNextAt(t *testing.T) {
	for name, tc := range map[string]struct {
		last, clock, at int64
		again           bool
	}{
		"the clock went on":                {last: now - 1, clock: now, at: now},
		"the same millisecond":             {last: now, clock: now, at: now + 1},
		"the clock went back by 5 minutes": {last: now + 5*minute, clock: now, at: now + 5*minute + 1},
		"the clock was a year ahead":       {last: now + 365*day, clock: now, at: now, again: true},
		"the first envelope":               {last: 0, clock: now, at: now},
	} {
		at, again := remote.NextAt(tc.last, tc.clock)
		require.Equal(t, tc.at, at, name)
		require.Equal(t, tc.again, again, name)
	}
}

// Every word of the specification's table is taken in its class and
// from the devices it names, and in no other way.
func TestOpen_TheTableOfWords(t *testing.T) {
	spec, err := os.ReadFile("../../specs/remote-devices/spec.md")
	require.NoError(t, err)
	_, table, ok := strings.Cut(string(spec), "### 10.2 The words")
	require.True(t, ok)
	table, _, ok = strings.Cut(table, `"PC to PC" is`)
	require.True(t, ok)
	type rule struct{ class, ways string }
	rules := map[string]rule{}
	name := regexp.MustCompile("`([a-z_.]+)`")
	for line := range strings.Lines(table) {
		cells := strings.Split(line, "|")
		if len(cells) < 5 || !strings.Contains(cells[1], "`") {
			continue
		}
		for _, word := range name.FindAllStringSubmatch(cells[1], -1) {
			rules[word[1]] = rule{strings.TrimSpace(cells[2]), strings.TrimSpace(cells[3])}
		}
	}
	require.Len(t, rules, 32)

	c := newCast(t, 12)
	guest := newActor(t, remote.KindPC, remote.RoleViewer, "Viewer", []int64{1})
	l := listed(t, c.pc, c.laptop, c.phone, c.browser, guest)
	texts := map[string]string{}
	for _, one := range written(t) {
		texts[one.Name] = one.Word
	}
	for _, pair := range []struct {
		from, to actor
		ways     string
	}{
		{c.phone, c.laptop, "viewer to host"},
		{guest, c.laptop, "viewer to host"},
		{c.browser, c.laptop, "viewer to host, browser to host"},
		{c.laptop, c.phone, "host to viewer"},
		{c.laptop, guest, "host to viewer"},
		{c.laptop, c.browser, "host to viewer"},
		{c.pc, c.laptop, "viewer to host, PC to PC"},
		{c.laptop, c.pc, "host to viewer, PC to PC"},
	} {
		for word, rule := range rules {
			for _, class := range []remote.Class{remote.ClassKept, remote.ClassLive, remote.ClassLatest} {
				may := false
				for way := range strings.SplitSeq(rule.ways, ", ") {
					may = may || way == "either" || strings.Contains(pair.ways, way)
				}
				_, err := sayTo(t, l, pair.from, pair.to, class, texts[word])
				if may && string(class) == rule.class {
					require.NoError(t, err, "%s from %s to %s", word, pair.from.device.Name, pair.to.device.Name)
				} else {
					requireRefused(t, "word", err)
				}
			}
		}
	}
}

func TestBrowserVoid(t *testing.T) {
	last := time.UnixMilli(now)
	require.False(t, remote.BrowserVoid(now, last.Add(30*24*time.Hour-time.Millisecond).UnixMilli()))
	require.True(t, remote.BrowserVoid(now, last.Add(30*24*time.Hour).UnixMilli()))
}

// sayTo seals text from one device to another and answers what the
// other reads.
func sayTo(t *testing.T, l *remote.List, from, to actor, class remote.Class, text string) (remote.Word, error) {
	t.Helper()
	h := head(from, to, l, class)
	e, err := remote.Seal(h, []byte(text), to.receiving(h.Suite).PublicKey().Bytes(), from.identity)
	require.NoError(t, err)
	taken, err := remote.Recipient{
		Account: account, Self: to.id(), List: l,
		Key:     keyOf(to),
		Numbers: func(remote.Hash) *remote.Numbers { return nil },
	}.Open(e, now)
	require.NoError(t, err)
	return taken.Word()
}

func keyOf(a actor) func(int64, int64) *ecdh.PrivateKey {
	return func(number, _ int64) *ecdh.PrivateKey { return a.private(number) }
}

// rehead changes the text of an envelope's head and signs it again.
func rehead(t *testing.T, e remote.Envelope, by actor, oldNew ...string) remote.Envelope {
	t.Helper()
	s := resign(t, "envelope", remote.Signed{Document: e.Head}, by.identity, oldNew...)
	e.Head, e.Signature = s.Document, s.Signature
	return e
}

// A device that hands out a key of another curve than the suite's has
// no key for it.
func TestOpen_AKeyOfAnotherCurveIsNone(t *testing.T) {
	c := newCast(t, 8)
	l := listed(t, c.pc, c.browser)
	h := head(c.browser, c.pc, l, remote.ClassLive)
	h.Suite, h.Key = remote.SuiteAES, c.pc.number(remote.SuiteAES)
	e, err := remote.Seal(h, []byte("{}"), c.pc.p256.PublicKey().Bytes(), c.browser.identity)
	require.NoError(t, err)
	_, err = remote.Recipient{
		Account: account, Self: c.pc.id(), List: l,
		Key:     func(int64, int64) *ecdh.PrivateKey { return c.pc.x25519 },
		Numbers: func(remote.Hash) *remote.Numbers { return nil },
	}.Open(e, now)
	requireRefused(t, "key", err)
}
