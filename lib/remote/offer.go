package remote

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
)

// What the two devices of an approval give each other. None of it says
// yet that a person checked anything: approval.go puts it in order.

// Way is how the two devices of an approval check each other.
type Way string

// The two ways.
const (
	WayQR      Way = "qr"
	WayNumbers Way = "numbers"
)

// place is where a list stood as an offer was made.
type place struct {
	Hash     Hash  `json:"hash"`
	ID       Hash  `json:"id"`
	Sequence int64 `json:"sequence"`
}

// offer is what a device says of itself in an approval. Adds and List
// are the listed device's alone.
type offer struct {
	Account  string   `json:"account"`
	Adds     Kind     `json:"adds,omitempty"`
	Approval RandomID `json:"approval"`
	At       int64    `json:"at"`
	Device   Device   `json:"device"`
	List     *place   `json:"list,omitempty"`
	Random   Hash     `json:"random"`
	V        int64    `json:"v"`
	Way      Way      `json:"way"`
}

// Sign draws the offer's random value and signs it with the identity
// key of its device.
func (o offer) Sign(identity crypto.Signer) (Signed, error) {
	_, _ = rand.Read(o.Random[:])
	o.V = Version
	return signDocument(PurposeOffer, o, identity)
}

// reading is what an offer has to be of.
type reading struct {
	account string
	id      RandomID
	way     Way
	// adds is the kind the person chose on the listed device. The new
	// device leaves it empty.
	adds Kind
}

// readNew reads the new device's offer on the listed one.
func (a reading) readNew(given Signed) (offer, error) {
	o, err := a.read(given)
	if err != nil {
		return offer{}, err
	}
	if o.Adds != "" || o.List != nil {
		return offer{}, ErrOffer
	}
	if o.Device.Kind != a.adds {
		return offer{}, ErrKind
	}
	return o, nil
}

// readListed reads the listed device's offer on the new one, which is
// of the kind own.
func (a reading) readListed(given Signed, own Kind) (offer, error) {
	o, err := a.read(given)
	if err != nil {
		return offer{}, err
	}
	if o.Adds == "" || o.List == nil || o.Device.Kind == KindBrowser {
		return offer{}, ErrOffer
	}
	if o.Adds != own {
		return offer{}, ErrKind
	}
	return o, nil
}

func (a reading) read(given Signed) (offer, error) {
	var o offer
	if err := decode(given.Document, &o); err != nil {
		return offer{}, err
	}
	if o.Account != a.account || o.Approval != a.id || o.Way != a.way ||
		!verify(PurposeOffer, given.Document, given.Signature, o.Device.IdentityKey) {
		return offer{}, ErrOffer
	}
	if err := o.Device.check(a.account); err != nil {
		return offer{}, err
	}
	return o, nil
}

// commit is the hash the new device gives before its offer.
func commit(offer Signed) Hash { return PurposeCommitment.Hash(offer.Document) }

// checkCommitment refuses an offer other than the one committed to.
func checkCommitment(commitment Hash, offer Signed) error {
	if made := commit(offer); !hmac.Equal(made[:], commitment[:]) {
		return ErrCommitment
	}
	return nil
}

// numbers are the two numbers of six digits. The new device shows the
// first one, and the listed one the second once the first was typed
// right.
func numbers(newOffer, listedOffer Signed) (first, second string) {
	of, by := PurposeOffer.Hash(newOffer.Document), PurposeOffer.Hash(listedOffer.Document)
	n := PurposeNumbers.Hash(of[:], by[:])
	digits := func(b []byte) string { return fmt.Sprintf("%06d", binary.BigEndian.Uint64(b)%1_000_000) }
	return digits(n[0:8]), digits(n[8:16])
}

// qrCode is what the showing device's code holds.
type qrCode struct {
	// ByNew says that the new device shows it.
	ByNew    bool
	Approval RandomID
	// Secret never reaches garam.
	Secret Hash
	// Offer is the hash of the shown device's offer.
	Offer Hash
}

const qrPrefix = "RD1."

// newQRCode draws the secret of a code for offer.
func newQRCode(id RandomID, byNew bool, offer Signed) qrCode {
	c := qrCode{ByNew: byNew, Approval: id, Offer: PurposeOffer.Hash(offer.Document)}
	_, _ = rand.Read(c.Secret[:])
	return c
}

// text is what the code is drawn from.
func (c qrCode) text() string {
	side := byte(2)
	if c.ByNew {
		side = 1
	}
	b := slices.Concat([]byte{side}, c.Approval[:], c.Secret[:], c.Offer[:])
	return qrPrefix + base64.RawURLEncoding.EncodeToString(b)
}

// readQRCode reads a scanned code. byNew is the side that shows it,
// which is the other one than the scanning device's.
func readQRCode(text string, byNew bool) (qrCode, error) {
	body, ok := strings.CutPrefix(text, qrPrefix)
	var b Bytes
	if !ok || b.UnmarshalText([]byte(body)) != nil || len(b) != 81 || b[0] != 1 && b[0] != 2 {
		return qrCode{}, ErrQRCode
	}
	c := qrCode{ByNew: b[0] == 1}
	if c.ByNew != byNew {
		return qrCode{}, ErrQRCode
	}
	copy(c.Approval[:], b[1:17])
	copy(c.Secret[:], b[17:49])
	copy(c.Offer[:], b[49:81])
	return c, nil
}

// checkOffer refuses an offer other than the one the code is of.
func (c qrCode) checkOffer(shown Signed) error {
	if PurposeOffer.Hash(shown.Document) != c.Offer {
		return ErrOffer
	}
	return nil
}

// prove is what the scanning device gives beside its own offer.
func (c qrCode) prove(scanning Signed) Hash {
	own := PurposeOffer.Hash(scanning.Document)
	mac := hmac.New(sha256.New, c.Secret[:])
	mac.Write(PurposeQRCode.Input(c.Offer[:], own[:]))
	return Hash(mac.Sum(nil))
}

// checkProof refuses a proof that was not made with the code's secret
// for that offer.
func (c qrCode) checkProof(scanning Signed, proof Hash) error {
	if right := c.prove(scanning); !hmac.Equal(right[:], proof[:]) {
		return ErrProof
	}
	return nil
}
