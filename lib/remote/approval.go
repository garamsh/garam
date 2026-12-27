package remote

import (
	"bytes"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ApprovalLasts is how long an approval is open, by each device's own
// clock.
const ApprovalLasts = 2 * time.Minute

// Way is how the two devices of an approval check each other.
type Way string

// The two ways.
const (
	WayQR      Way = "qr"
	WayNumbers Way = "numbers"
)

// RandomID names an approval or a word. The device that begins it draws
// it.
type RandomID [16]byte

// MarshalText writes the ID as base64url.
func (id RandomID) MarshalText() ([]byte, error) { return Bytes(id[:]).MarshalText() }

// UnmarshalText reads 16 bytes of base64url.
func (id *RandomID) UnmarshalText(text []byte) error {
	var b Bytes
	if err := b.UnmarshalText(text); err != nil {
		return err
	}
	if len(b) != len(id) {
		return ErrForm
	}
	copy(id[:], b)
	return nil
}

// NewRandomID draws an ID.
func NewRandomID() RandomID {
	var id RandomID
	_, _ = rand.Read(id[:])
	return id
}

// Place is where a list stood as an offer was made.
type Place struct {
	Hash     Hash  `json:"hash"`
	ID       Hash  `json:"id"`
	Sequence int64 `json:"sequence"`
}

// Offer is what a device says of itself in an approval. Adds and List
// are the listed device's alone.
type Offer struct {
	Account  string   `json:"account"`
	Adds     Kind     `json:"adds,omitempty"`
	Approval RandomID `json:"approval"`
	At       int64    `json:"at"`
	Device   Device   `json:"device"`
	List     *Place   `json:"list,omitempty"`
	Random   Hash     `json:"random"`
	V        int64    `json:"v"`
	Way      Way      `json:"way"`
}

// Sign draws the offer's random value and signs it with the identity
// key of its device.
func (o Offer) Sign(identity crypto.Signer) (Signed, error) {
	_, _ = rand.Read(o.Random[:])
	o.V = Version
	return signDocument(PurposeOffer, o, identity)
}

// Approval is one approval as one of its devices sees it.
type Approval struct {
	Account string
	ID      RandomID
	Way     Way
	// Adds is the kind the person chose on the listed device. The new
	// device leaves it empty.
	Adds Kind
}

// ReadNew reads the new device's offer on the listed one.
func (a Approval) ReadNew(offer Signed) (Offer, error) {
	o, err := a.read(offer)
	if err != nil {
		return Offer{}, err
	}
	if o.Adds != "" || o.List != nil {
		return Offer{}, ErrOffer
	}
	if o.Device.Kind != a.Adds {
		return Offer{}, ErrKind
	}
	return o, nil
}

// ReadListed reads the listed device's offer on the new one, which is
// of the kind own.
func (a Approval) ReadListed(offer Signed, own Kind) (Offer, error) {
	o, err := a.read(offer)
	if err != nil {
		return Offer{}, err
	}
	if o.Adds == "" || o.List == nil || o.Device.Kind == KindBrowser {
		return Offer{}, ErrOffer
	}
	if o.Adds != own {
		return Offer{}, ErrKind
	}
	return o, nil
}

func (a Approval) read(offer Signed) (Offer, error) {
	var o Offer
	if err := decode(offer.Document, &o); err != nil {
		return Offer{}, err
	}
	if o.Account != a.Account || o.Approval != a.ID || o.Way != a.Way ||
		!verify(PurposeOffer, offer.Document, offer.Signature, o.Device.IdentityKey) {
		return Offer{}, ErrOffer
	}
	if err := o.Device.check(a.Account); err != nil {
		return Offer{}, err
	}
	return o, nil
}

// Commit is the hash the new device gives before its offer.
func Commit(offer Signed) Hash { return PurposeCommitment.Hash(offer.Document) }

// CheckCommitment refuses an offer other than the one committed to.
func CheckCommitment(commitment Hash, offer Signed) error {
	if made := Commit(offer); !hmac.Equal(made[:], commitment[:]) {
		return ErrCommitment
	}
	return nil
}

// Numbers are the two numbers of six digits. The new device shows the
// first one, and the listed one the second once the first was typed
// right.
func Numbers(newOffer, listedOffer Signed) (first, second string) {
	of, by := PurposeOffer.Hash(newOffer.Document), PurposeOffer.Hash(listedOffer.Document)
	n := PurposeNumbers.Hash(of[:], by[:])
	digits := func(b []byte) string { return fmt.Sprintf("%06d", binary.BigEndian.Uint64(b)%1_000_000) }
	return digits(n[0:8]), digits(n[8:16])
}

// CheckNumber compares what a person typed with the number that is
// right.
func CheckNumber(typed, right string) error {
	if !hmac.Equal([]byte(typed), []byte(right)) {
		return ErrNumber
	}
	return nil
}

// Tries counts the wrong numbers typed on a device. It is kept across
// restarts.
type Tries struct {
	// Wrong holds when each of the latest wrong ones was typed.
	Wrong []time.Time `json:"wrong"`
	// Until is when approvals by numbers are taken again.
	Until time.Time `json:"until"`
}

// Add notes a wrong number. The fifth within an hour ends approvals by
// numbers for an hour.
func (t *Tries) Add(now time.Time) {
	t.Wrong = slices.DeleteFunc(t.Wrong, func(at time.Time) bool { return now.Sub(at) >= time.Hour })
	t.Wrong = append(t.Wrong, now)
	if len(t.Wrong) >= 5 {
		t.Wrong, t.Until = nil, now.Add(time.Hour)
	}
}

// Open says whether an approval by numbers may begin.
func (t *Tries) Open(now time.Time) bool { return !now.Before(t.Until) }

// QRCode is what the showing device's code holds.
type QRCode struct {
	// ByNew says that the new device shows it.
	ByNew    bool
	Approval RandomID
	// Secret never reaches garam.
	Secret Hash
	// Offer is the hash of the shown device's offer.
	Offer Hash
}

const qrPrefix = "RD1."

// NewQRCode draws the secret of a code for offer.
func NewQRCode(id RandomID, byNew bool, offer Signed) QRCode {
	c := QRCode{ByNew: byNew, Approval: id, Offer: PurposeOffer.Hash(offer.Document)}
	_, _ = rand.Read(c.Secret[:])
	return c
}

// Text is what the code is drawn from.
func (c QRCode) Text() string {
	side := byte(2)
	if c.ByNew {
		side = 1
	}
	b := slices.Concat([]byte{side}, c.Approval[:], c.Secret[:], c.Offer[:])
	return qrPrefix + base64.RawURLEncoding.EncodeToString(b)
}

// ReadQRCode reads a scanned code. byNew is the side that shows it,
// which is the other one than the scanning device's.
func ReadQRCode(text string, byNew bool) (QRCode, error) {
	body, ok := strings.CutPrefix(text, qrPrefix)
	var b Bytes
	if !ok || b.UnmarshalText([]byte(body)) != nil || len(b) != 81 || b[0] != 1 && b[0] != 2 {
		return QRCode{}, ErrQRCode
	}
	c := QRCode{ByNew: b[0] == 1}
	if c.ByNew != byNew {
		return QRCode{}, ErrQRCode
	}
	copy(c.Approval[:], b[1:17])
	copy(c.Secret[:], b[17:49])
	copy(c.Offer[:], b[49:81])
	return c, nil
}

// CheckOffer refuses an offer other than the one the code is of.
func (c QRCode) CheckOffer(shown Signed) error {
	if PurposeOffer.Hash(shown.Document) != c.Offer {
		return ErrOffer
	}
	return nil
}

// Prove is what the scanning device gives beside its own offer.
func (c QRCode) Prove(scanning Signed) Hash {
	own := PurposeOffer.Hash(scanning.Document)
	mac := hmac.New(sha256.New, c.Secret[:])
	mac.Write(PurposeQRCode.Input(c.Offer[:], own[:]))
	return Hash(mac.Sum(nil))
}

// CheckProof refuses a proof that was not made with the code's secret
// for that offer.
func (c QRCode) CheckProof(scanning Signed, proof Hash) error {
	if right := c.Prove(scanning); !hmac.Equal(right[:], proof[:]) {
		return ErrProof
	}
	return nil
}

// Joined refuses a list other than the one of the approval: it goes on
// from the place the listed device's offer names and adds the new
// device, as its own offer has it, by that device's signature.
func (l *List) Joined(own Device, listed Offer) error {
	added, err := Encode(own)
	if err != nil {
		return err
	}
	approval, err := Encode(listed.Device.ApprovalKey)
	if err != nil {
		return err
	}
	at := slices.Index(l.hashes, listed.List.Hash)
	if at < 0 || l.ID() != listed.List.ID || int64(at)+1 != listed.List.Sequence {
		return ErrApprovalList
	}
	by := listed.Device.ID()
	for _, entry := range l.entries[at+1:] {
		var e Entry
		if err := decode(entry.Document, &e); err != nil {
			return err
		}
		if e.Op != OpAdd || !bytes.Equal(e.Device, added) {
			continue
		}
		if e.Signer != by {
			return ErrApprovalList
		}
		// One that was removed since has no key here.
		if key, err := Encode(l.listed[by].ApprovalKey); err != nil || !bytes.Equal(key, approval) {
			return ErrApprovalList
		}
		return nil
	}
	return ErrApprovalList
}

// Claim says which session at garam is a device's.
type Claim struct {
	Account string `json:"account"`
	At      int64  `json:"at"`
	Device  Hash   `json:"device"`
	Session string `json:"session"`
	V       int64  `json:"v"`
}

// Sign signs the claim with the device's identity key.
func (c Claim) Sign(identity crypto.Signer) (Signed, error) {
	c.V = Version
	return signDocument(PurposeSession, c, identity)
}

// ReadClaim refuses a claim that is not for session or not by a device
// of l, and answers whose it is.
func (l *List) ReadClaim(claim Signed, session string) (Hash, error) {
	var c Claim
	if err := decode(claim.Document, &c); err != nil {
		return Hash{}, err
	}
	if c.Account != l.account {
		return Hash{}, ErrAccount
	}
	device, ok := l.listed[c.Device]
	if !ok || l.left[c.Device] {
		return Hash{}, ErrDeviceUnknown
	}
	if c.Session != session {
		return Hash{}, ErrClaim
	}
	if !verify(PurposeSession, claim.Document, claim.Signature, device.IdentityKey) {
		return Hash{}, ErrSignature
	}
	return c.Device, nil
}
