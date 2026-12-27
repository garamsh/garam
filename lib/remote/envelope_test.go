package remote_test

import (
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os"
	"regexp"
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
	// Highest is the highest number taken of the sender and class.
	Highest int64 `json:"highest,omitempty"`
	// Void is a browser the recipient voided.
	Void     *remote.Hash    `json:"void,omitempty"`
	Envelope remote.Envelope `json:"envelope"`
	// Word is the word as it was sealed. It is there for a word that is
	// refused once it was opened, too.
	Word    string `json:"word,omitempty"`
	Refused string `json:"refused,omitempty"`
}

type envelopeVectors struct {
	Account string `json:"account"`
	// Keys are the private receiving keys, each number 1, by device.
	Keys    map[string]remote.Bytes `json:"keys"`
	Entries []remote.Signed         `json:"entries"`
	Leaving remote.Signed           `json:"leaving"`
	Cases   []envelopeCase          `json:"cases"`
}

const minute, day = int64(60_000), int64(24 * 60 * 60_000)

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
	key, err := hpke.NewDHKEMPublicKey(to.receiving.PublicKey())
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
	gone := newActor(t, remote.KindPhone, remote.RoleViewer, "Removed phone", []int64{1})
	left := newActor(t, remote.KindBrowser, remote.RoleViewer, "Left browser", []int64{2})
	take := func(entry remote.Signed, err error) {
		require.NoError(t, err)
		require.NoError(t, l.Take(entry))
	}
	take(l.SignAdd(otherPhone.device, now, c.pc.id(), c.pc.approval))
	take(l.SignAdd(gone.device, now, c.pc.id(), c.pc.approval))
	take(l.SignRemove(gone.id(), now, c.pc.id(), c.pc.approval))
	take(l.SignAdd(left.device, now, c.pc.id(), c.pc.approval))
	entry, _ := l.Newest()
	leaving, err := remote.Leaving{Account: account, Device: left.id(), Entry: entry}.Sign(left.identity)
	require.NoError(t, err)

	made := envelopeVectors{Account: account, Entries: l.Entries(), Leaving: leaving, Keys: map[string]remote.Bytes{}}
	for _, one := range []actor{c.pc, c.laptop, c.phone, c.browser, otherPhone} {
		made.Keys[one.id().String()] = one.receiving.Bytes()
	}
	add := func(name string, to actor, e remote.Envelope, word, refused string, change ...func(*envelopeCase)) {
		one := envelopeCase{Name: name, To: to.id(), Now: now, Envelope: e, Word: word, Refused: refused}
		for _, f := range change {
			f(&one)
		}
		made.Cases = append(made.Cases, one)
	}
	seal := func(h remote.Head, word string, from, to actor) remote.Envelope {
		e, err := remote.Seal(h, []byte(word), to.receiving.PublicKey().Bytes(), from.identity)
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
	byBrowser.Suite = 2
	add("a browser asks, by suite 2", c.pc, seal(byBrowser, ask, c.browser, c.pc), ask, "")
	asked := remote.NewRandomID()
	no, err := remote.NewWord(remote.SayRefused, &asked, remote.RefusedData{Reason: remote.ReasonUnknown})
	require.NoError(t, err)
	noBytes, err := no.Bytes()
	require.NoError(t, err)
	refusal := string(noBytes)
	add("a host answers a phone", c.phone, seal(head(c.pc, c.phone, l, remote.ClassLive), refusal, c.pc, c.phone), refusal, "")
	add("a host answers a browser, by suite 2", c.browser, seal(head(c.pc, c.browser, l, remote.ClassLive), refusal, c.pc, c.browser), refusal, "")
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
		changed := good
		s := resign(t, "envelope", remote.Signed{Document: good.Head}, c.phone.identity, oldNew...)
		changed.Head, changed.Signature = s.Document, s.Signature
		return changed
	}
	add("a head of version 2", c.pc, rewrite(`"v":1`, `"v":2`), "", "version")
	add("a head with another member", c.pc, rewrite(`"v":1`, `"v":1,"x":1`), "", "form")

	// Who and to whom.
	add("for another device", c.laptop, good, "", "recipient")
	add("of another account", c.pc, rewrite("user/1000", "user/1001"), "", "recipient")
	stranger := newActor(t, remote.KindPhone, remote.RoleViewer, "Stranger", []int64{1})
	add("from a device that is not listed", c.pc, seal(head(stranger, c.pc, l, remote.ClassLive), ask, stranger, c.pc), "", "sender")
	add("from a device that was removed", c.pc, seal(head(gone, c.pc, l, remote.ClassLive), ask, gone, c.pc), "", "sender")
	byLeft := head(left, c.pc, l, remote.ClassLive)
	byLeft.Suite = 2
	add("from a browser that left", c.pc, seal(byLeft, ask, left, c.pc), "", "sender")
	browser := c.browser.id()
	add("from a browser this host voided", c.pc, seal(byBrowser, ask, c.browser, c.pc), "", "sender", func(one *envelopeCase) { one.Void = &browser })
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
	add("a kept number that was seen is opened", c.pc, seal(kept, write, c.phone, c.pc), write, "", highest(1))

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

	file := vectors(t, "envelopes.json", made)
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			l, err := remote.ReadList(file.Account, file.Entries)
			require.NoError(t, err)
			require.NoError(t, l.Leave(file.Leaving))
			opened := false
			r := remote.Recipient{
				Account: file.Account, Self: tc.To, List: l,
				Key: func(number int64) *ecdh.PrivateKey {
					opened = true
					if number != 1 {
						return nil
					}
					key, err := ecdh.X25519().NewPrivateKey(file.Keys[tc.To.String()])
					require.NoError(t, err)
					return key
				},
				Highest: func(remote.Hash, remote.Class) int64 { return tc.Highest },
				Void:    func(id remote.Hash) bool { return tc.Void != nil && *tc.Void == id },
			}
			h, word, err := r.Open(tc.Envelope, tc.Now)
			requireRefused(t, tc.Refused, err)
			afterOpening := map[string]bool{"": true, "key": true, "open": true, "word": true, "unknown_word": true}
			require.Equal(t, afterOpening[tc.Refused], opened, "whether the key was asked for")
			if tc.Word != "" {
				require.Equal(t, tc.To, h.To)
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
	e, err := remote.Seal(head(c.pc, c.laptop, l, remote.ClassKept), []byte("{}"), c.laptop.receiving.PublicKey().Bytes(), c.pc.identity)
	require.NoError(t, err)
	_, _, err = remote.Recipient{Account: account, Self: c.laptop.id(), List: l}.Open(e, now)
	requireRefused(t, "recipient", err)
}

func TestSeal_Refuses(t *testing.T) {
	c := newCast(t, 10)
	l := listed(t, c.pc, c.phone)
	h := head(c.phone, c.pc, l, remote.ClassKept)
	key := c.pc.receiving.PublicKey().Bytes()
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
		r := remote.Recipient{
			Account: account, Self: pair.to.id(), List: l,
			Key: keyOf(pair.to), Highest: noneTaken,
		}
		for word, rule := range rules {
			for _, class := range []remote.Class{remote.ClassKept, remote.ClassLive, remote.ClassLatest} {
				may := false
				for way := range strings.SplitSeq(rule.ways, ", ") {
					may = may || way == "either" || strings.Contains(pair.ways, way)
				}
				h := head(pair.from, pair.to, l, class)
				e, err := remote.Seal(h, []byte(say(t, word, nil)), pair.to.receiving.PublicKey().Bytes(), pair.from.identity)
				require.NoError(t, err)
				_, _, err = r.Open(e, now)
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

func keyOf(a actor) func(int64) *ecdh.PrivateKey {
	return func(int64) *ecdh.PrivateKey { return a.receiving }
}

func noneTaken(remote.Hash, remote.Class) int64 { return 0 }
