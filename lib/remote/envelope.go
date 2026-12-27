package remote

import (
	"bytes"
	"crypto"
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/binary"
	"slices"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// Class says how garam and the recipient treat an envelope. Each has
// its own numbers for each sender and recipient.
type Class string

// The classes.
const (
	// ClassKept arrives once, and one that is missing is asked for.
	ClassKept Class = "kept"
	// ClassLive is worth something now, and is dropped when it is late.
	ClassLive Class = "live"
	// ClassLatest is a state of which only the newest counts.
	ClassLatest Class = "latest"
)

// ClockTolerance is how far two clocks may be apart.
const ClockTolerance = 5 * time.Minute

// lasts is how long an envelope of each class is worth something.
var lasts = map[Class]time.Duration{
	ClassKept:   7 * 24 * time.Hour,
	ClassLive:   2 * time.Minute,
	ClassLatest: 30 * 24 * time.Hour,
}

// Head is what garam reads of an envelope, and what its sender signs.
type Head struct {
	Account        string `json:"account"`
	At             int64  `json:"at"`
	CiphertextHash *Hash  `json:"ciphertextHash,omitempty"`
	Class          Class  `json:"class"`
	Enc            Bytes  `json:"enc,omitempty"`
	From           Hash   `json:"from"`
	// Key is the number of the recipient's receiving key.
	Key int64 `json:"key"`
	// List is the hash of the last entry the sender took.
	List   Hash  `json:"list"`
	Number int64 `json:"number"`
	Suite  int64 `json:"suite"`
	To     Hash  `json:"to"`
	// Until is when it ends, 0 for one of the class latest without end.
	Until int64 `json:"until"`
	V     int64 `json:"v"`
}

// Envelope is one sealed word as it travels.
type Envelope struct {
	Head      Bytes `json:"head"`
	Signature Bytes `json:"signature"`
	// Ciphertext is missing where garam deleted it at the envelope's end.
	Ciphertext Bytes `json:"ciphertext,omitempty"`
}

// The sizes a word is padded to, and the bytes sealing adds.
var bodySizes = []int{1 << 10, 4 << 10, 16 << 10, 64 << 10}

const tagSize = 16

// MaxWord is the most bytes of a word.
const MaxWord = 64<<10 - 4

// suiteOf is the curve of a suite's receiving keys and its cipher.
func suiteOf(suite int64) (ecdh.Curve, hpke.AEAD, bool) {
	switch suite {
	case SuiteChaCha:
		return ecdh.X25519(), hpke.ChaCha20Poly1305(), true
	case SuiteAES:
		return ecdh.P256(), hpke.AES256GCM(), true
	}
	return nil, nil, false
}

// ChooseKey is the suite and the key to seal to device with: the first
// one the device wants that this package has.
func ChooseKey(device Device, newest KeyDocument) (int64, ReceivingKey, error) {
	for _, suite := range device.Suites {
		if _, _, known := suiteOf(suite); !known {
			continue
		}
		if key, ok := newest.KeyFor(suite); ok {
			return suite, key, nil
		}
	}
	return 0, ReceivingKey{}, ErrSuite
}

// Seal seals word to the public key under head, whose Enc,
// CiphertextHash and V it fills in, and signs it.
func Seal(head Head, word, key []byte, identity crypto.Signer) (Envelope, error) {
	body, err := pad(word)
	if err != nil {
		return Envelope{}, err
	}
	curve, cipher, known := suiteOf(head.Suite)
	if !known {
		return Envelope{}, ErrSuite
	}
	to, err := hpke.DHKEM(curve).NewPublicKey(key)
	if err != nil {
		return Envelope{}, errorx.Wrap(err, "read the recipient's key", errorx.KindInvalidArgument)
	}
	head.V, head.Enc, head.CiphertextHash = Version, nil, nil
	info, err := Encode(head)
	if err != nil {
		return Envelope{}, err
	}
	enc, sender, err := hpke.NewSender(to, hpke.HKDFSHA256(), cipher, PurposeSeal.Input(info))
	if err != nil {
		return Envelope{}, errorx.Wrap(err, "seal to the recipient's key", errorx.KindInvalidArgument)
	}
	ciphertext, err := sender.Seal(nil, body)
	if err != nil {
		return Envelope{}, errorx.Wrap(err, "seal", errorx.KindInternal)
	}
	hash := Hash(sha256.Sum256(ciphertext))
	head.Enc, head.CiphertextHash = enc, &hash
	signed, err := signDocument(PurposeEnvelope, head, identity)
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{Head: signed.Document, Signature: signed.Signature, Ciphertext: ciphertext}, nil
}

func pad(word []byte) ([]byte, error) {
	for _, size := range bodySizes {
		if len(word) <= size-4 {
			body := binary.BigEndian.AppendUint32(make([]byte, 0, size), uint32(len(word)))
			return append(body, word...)[:size], nil
		}
	}
	return nil, ErrSize
}

func unpad(body []byte) ([]byte, error) {
	n := binary.BigEndian.Uint32(body)
	if uint64(n) > uint64(len(body)-4) {
		return nil, ErrOpen
	}
	word, rest := body[4:4+n], body[4+n:]
	if len(bytes.TrimLeft(rest, "\x00")) > 0 {
		return nil, ErrOpen
	}
	if again, err := pad(word); err != nil || len(again) != len(body) {
		return nil, ErrOpen
	}
	return word, nil
}

// ReadHead checks the size of the ciphertext and the form of the head,
// and neither its times nor its signature.
func ReadHead(e Envelope) (Head, error) {
	if !slices.Contains(bodySizes, len(e.Ciphertext)-tagSize) {
		return Head{}, ErrSize
	}
	return readHead(e.Head)
}

func readHead(document []byte) (Head, error) {
	var head Head
	if err := decode(document, &head); err != nil {
		return Head{}, err
	}
	if head.CiphertextHash == nil || head.Enc == nil {
		return Head{}, ErrForm
	}
	return head, nil
}

// CheckTimes refuses a head whose times or number its class does not
// allow at now, in milliseconds.
func (h Head) CheckTimes(now int64) error {
	// A class that is not known lasts no time, so every end is too late.
	most := lasts[h.Class]
	if h.Number < 1 {
		return ErrClass
	}
	if h.Until == 0 && h.Class != ClassLatest {
		return ErrClass
	}
	if h.Until != 0 && (h.Until <= h.At || h.Until-h.At > most.Milliseconds()) {
		return ErrClass
	}
	if h.At > now+ClockTolerance.Milliseconds() {
		return ErrClock
	}
	if h.Until != 0 && past(h.Until, now) {
		return ErrEnded
	}
	return nil
}

// CheckSignature refuses an envelope that sender did not sign.
func (e Envelope) CheckSignature(sender Device) error {
	if !verify(PurposeEnvelope, e.Head, e.Signature, sender.IdentityKey) {
		return ErrSignature
	}
	return nil
}

// Recipient is a device that opens what is sealed to it.
type Recipient struct {
	Account string
	Self    Hash
	List    *List
	// Key answers the private key of that number and suite, nil for one
	// the device does not have.
	Key func(number, suite int64) *ecdh.PrivateKey
	// Numbers answers what is kept of a sender, nil where nothing is.
	Numbers func(from Hash) *Numbers
}

// Taken is an envelope that was opened. Its number is used, also where
// the word is refused.
type Taken struct {
	Head Head
	// ID is the word's, nil where none could be read. It is there for a
	// refused word too, so that a receipt can name it.
	ID *RandomID
	// Change is to be stored whatever Word answers.
	Change Change

	word Word
	err  error
}

// Word is what the envelope says, where it may be acted on. ErrAgain
// says that it was taken before: the caller finds the receipt it gave by
// the sender and the number, and gives it again. Every other error is
// the reason a receipt or an answer refuses the word with.
func (t Taken) Word() (Word, error) {
	if t.err != nil {
		return Word{}, t.err
	}
	return t.word, nil
}

// Open checks e in the order of the specification and opens it, by the
// clock now in milliseconds. With an error the envelope is dropped and
// nothing is stored.
//
// Else the caller stores in one transaction: Taken.Change, what the word
// did, and for a kept word the receipt, beside the row of its number.
// Once that is stored it calls Numbers.Apply, and only then opens the
// next envelope of that sender. Where the transaction fails nothing was
// taken, and the envelope is opened anew.
func (r Recipient) Open(e Envelope, now int64) (Taken, error) {
	if !slices.Contains(bodySizes, len(e.Ciphertext)-tagSize) {
		return Taken{}, ErrSize
	}
	head, from, self, err := r.check(e)
	if err != nil {
		return Taken{}, err
	}
	if *head.CiphertextHash != Hash(sha256.Sum256(e.Ciphertext)) {
		return Taken{}, ErrCiphertext
	}
	if err := head.CheckTimes(now); err != nil {
		return Taken{}, err
	}
	numbers := r.numbers(head.From)
	change := Change{Marks: numbers.Marks}
	switch head.Class {
	case ClassLive:
		if head.Number <= numbers.Live {
			return Taken{}, ErrSeen
		}
		change.Marks.Live = head.Number
	case ClassLatest:
		if head.Number <= numbers.Latest {
			return Taken{}, ErrSeen
		}
		change.Marks.Latest = head.Number
	}
	private := r.Key(head.Key, head.Suite)
	if curve, _, _ := suiteOf(head.Suite); private == nil || private.Curve() != curve {
		return Taken{}, ErrKey
	}
	body, err := open(head, private, e.Ciphertext)
	if err != nil {
		return Taken{}, err
	}
	word, id, refused := readWord(body)
	if refused == nil {
		refused = word.allowed(head.Class, from, self)
	}
	if head.Class == ClassKept {
		switch err := numbers.take(&change, head.Number, head.Until, id); err {
		case nil:
		case ErrAgain, ErrIDUsed:
			refused = err
		default:
			return Taken{}, err
		}
	}
	change.Marks.Received = max(change.Marks.Received, word.Received)
	numbers.settle(&change, word.Oldest, now)
	return Taken{Head: head, ID: id, Change: change, word: word, err: refused}, nil
}

// Ended checks the head of a kept envelope whose ciphertext garam
// deleted, and answers the change that ends its number. It is the only
// way to end one but the oldest number a word names. A head that could
// still come with its ciphertext is refused with ErrNotEnded. The change
// is stored and applied as that of Open.
func (r Recipient) Ended(e Envelope, now int64) (Head, Change, error) {
	if len(e.Ciphertext) > 0 {
		return Head{}, Change{}, ErrSize
	}
	head, _, _, err := r.check(e)
	if err != nil {
		return Head{}, Change{}, err
	}
	if head.Class != ClassKept {
		return Head{}, Change{}, ErrClass
	}
	switch err := head.CheckTimes(now); err {
	case nil:
		return Head{}, Change{}, ErrNotEnded
	case ErrEnded:
	default:
		return Head{}, Change{}, err
	}
	numbers := r.numbers(head.From)
	change := Change{Marks: numbers.Marks}
	numbers.end(&change, head.Number, head.Until)
	numbers.settle(&change, 0, now)
	return head, change, nil
}

func (r Recipient) numbers(from Hash) *Numbers {
	if n := r.Numbers(from); n != nil {
		return n
	}
	return &Numbers{}
}

// check is what an envelope and a head alone have to keep alike: the
// checks up to the suite, but for the size.
func (r Recipient) check(e Envelope) (head Head, from, self Device, err error) {
	refuse := func(err error) (Head, Device, Device, error) { return Head{}, Device{}, Device{}, err }
	if head, err = readHead(e.Head); err != nil {
		return refuse(err)
	}
	if head.Account != r.Account || head.To != r.Self {
		return refuse(ErrRecipient)
	}
	from, ok := r.List.Reachable(head.From)
	if !ok {
		return refuse(ErrSender)
	}
	if self, ok = r.List.Device(r.Self); !ok {
		return refuse(ErrRecipient)
	}
	if !from.Role.Hosts() && !self.Role.Hosts() {
		return refuse(ErrRole)
	}
	if err := e.CheckSignature(from); err != nil {
		return refuse(err)
	}
	if !r.List.Has(head.List) {
		return refuse(ErrListUnknown)
	}
	if _, _, known := suiteOf(head.Suite); !known || !slices.Contains(self.Suites, head.Suite) {
		return refuse(ErrSuite)
	}
	return head, from, self, nil
}

func open(head Head, private *ecdh.PrivateKey, ciphertext []byte) ([]byte, error) {
	enc := head.Enc
	head.Enc, head.CiphertextHash = nil, nil
	info, err := Encode(head)
	if err != nil {
		return nil, err
	}
	_, cipher, _ := suiteOf(head.Suite)
	key, err := hpke.NewDHKEMPrivateKey(private)
	if err != nil {
		return nil, errorx.Wrap(err, "read the receiving key", errorx.KindInternal)
	}
	recipient, err := hpke.NewRecipient(enc, key, hpke.HKDFSHA256(), cipher, PurposeSeal.Input(info))
	if err != nil {
		return nil, ErrOpen
	}
	body, err := recipient.Open(nil, ciphertext)
	if err != nil {
		return nil, ErrOpen
	}
	return unpad(body)
}

// NextAt is the time to write into the next envelope to a recipient,
// where last is that of the one before. again says that the clock had
// been wrong: every kept envelope that was not taken, and the last
// erase, are then sealed anew.
func NextAt(last, now int64) (at int64, again bool) {
	switch {
	case last > now+ClockTolerance.Milliseconds():
		return now, true
	case last >= now:
		return last + 1, false
	}
	return now, false
}
