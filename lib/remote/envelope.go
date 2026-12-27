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
	Head       Bytes `json:"head"`
	Signature  Bytes `json:"signature"`
	Ciphertext Bytes `json:"ciphertext"`
}

// The sizes a word is padded to, and the bytes sealing adds.
var bodySizes = []int{1 << 10, 4 << 10, 16 << 10, 64 << 10}

const tagSize = 16

// MaxWord is the most bytes of a word.
const MaxWord = 64<<10 - 4

// aead is the cipher of a suite, in which alone the suites differ.
func aead(suite int64) (hpke.AEAD, bool) {
	switch suite {
	case SuiteChaCha:
		return hpke.ChaCha20Poly1305(), true
	case SuiteAES:
		return hpke.AES256GCM(), true
	}
	return nil, false
}

// ChooseKey is the suite and the key to seal to device with: the first
// one the device wants that this package has.
func ChooseKey(device Device, newest KeyDocument) (int64, ReceivingKey, error) {
	for _, suite := range device.Suites {
		if _, known := aead(suite); !known {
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
	cipher, known := aead(head.Suite)
	if !known {
		return Envelope{}, ErrSuite
	}
	to, err := hpke.DHKEM(ecdh.X25519()).NewPublicKey(key)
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
	var head Head
	if err := decode(e.Head, &head); err != nil {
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
	most, known := lasts[h.Class]
	if !known || h.Number < 1 {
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
	if h.Until != 0 && h.Until < now-ClockTolerance.Milliseconds() {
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
	// Key answers the private key of that number, nil for one the device
	// does not have.
	Key func(number int64) *ecdh.PrivateKey
	// Highest answers the highest number taken of a sender and a class.
	// It is asked for live and latest alone.
	Highest func(from Hash, class Class) int64
	// Void says whether this host voided a browser. Nil voids none.
	Void func(Hash) bool
}

// Open checks e in the order of the specification and opens it. With
// ErrUnknownWord or ErrWord the envelope was opened and a kept number is
// used, so what was read is answered beside the error.
func (r Recipient) Open(e Envelope, now int64) (Head, Word, error) {
	head, err := r.check(e, now)
	if err != nil {
		return Head{}, Word{}, err
	}
	private := r.Key(head.Key)
	if private == nil {
		return Head{}, Word{}, ErrKey
	}
	body, err := open(head, private, e.Ciphertext)
	if err != nil {
		return Head{}, Word{}, err
	}
	word, err := readWord(body)
	if err != nil {
		return head, word, err
	}
	from, _ := r.List.Device(head.From)
	self, _ := r.List.Device(r.Self)
	return head, word, word.allowed(head.Class, from, self)
}

func (r Recipient) check(e Envelope, now int64) (Head, error) {
	head, err := ReadHead(e)
	if err != nil {
		return Head{}, err
	}
	if head.Account != r.Account || head.To != r.Self {
		return Head{}, ErrRecipient
	}
	from, ok := r.List.Device(head.From)
	if !ok || r.List.Left(head.From) || r.Void != nil && r.Void(head.From) {
		return Head{}, ErrSender
	}
	self, ok := r.List.Device(r.Self)
	if !ok {
		return Head{}, ErrRecipient
	}
	if !from.Role.Hosts() && !self.Role.Hosts() {
		return Head{}, ErrRole
	}
	if err := e.CheckSignature(from); err != nil {
		return Head{}, err
	}
	if !r.List.Has(head.List) {
		return Head{}, ErrListUnknown
	}
	if _, known := aead(head.Suite); !known || !slices.Contains(self.Suites, head.Suite) {
		return Head{}, ErrSuite
	}
	if *head.CiphertextHash != Hash(sha256.Sum256(e.Ciphertext)) {
		return Head{}, ErrCiphertext
	}
	if err := head.CheckTimes(now); err != nil {
		return Head{}, err
	}
	if head.Class != ClassKept && head.Number <= r.Highest(head.From, head.Class) {
		return Head{}, ErrSeen
	}
	return head, nil
}

func open(head Head, private *ecdh.PrivateKey, ciphertext []byte) ([]byte, error) {
	enc := head.Enc
	head.Enc, head.CiphertextHash = nil, nil
	info, err := Encode(head)
	if err != nil {
		return nil, err
	}
	cipher, _ := aead(head.Suite)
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
