package remote

import (
	"crypto"
	"time"
)

// What the vectors are made and read with, a step at a time. A caller
// of the package has only the steps in their order.
type (
	Offer  = offer
	Place  = place
	QRCode = qrCode
)

var (
	Commit          = commit
	CheckCommitment = checkCommitment
	TwoNumbers      = numbers
	NewQRCode       = newQRCode
	ReadQRCode      = readQRCode
)

func (c qrCode) Text() string                                 { return c.text() }
func (c qrCode) Prove(scanning Signed) Hash                   { return c.prove(scanning) }
func (c qrCode) CheckOffer(shown Signed) error                { return c.checkOffer(shown) }
func (c qrCode) CheckProof(scanning Signed, proof Hash) error { return c.checkProof(scanning, proof) }

// ReadOffer reads an offer by the new or the listed device in an
// approval that adds kind.
func ReadOffer(account string, id RandomID, way Way, byNew bool, kind Kind, given Signed) error {
	a := reading{account: account, id: id, way: way}
	if byNew {
		a.adds = kind
		_, err := a.readNew(given)
		return err
	}
	_, err := a.readListed(given, kind)
	return err
}

// SponsorOf is the sponsor of own by an offer.
func SponsorOf(account string, own Device, way Way, id RandomID, given Signed) (Sponsor, error) {
	of, err := reading{account: account, id: id, way: way}.readListed(given, own.Kind)
	if err != nil {
		return Sponsor{}, err
	}
	return AsNew{Device: own}.sponsor(of), nil
}

// SignAddUnchecked signs for any device without an approval.
func (l *List) SignAddUnchecked(device Device, at int64, signer Hash, approval crypto.Signer) (Signed, error) {
	return l.sign(OpAdd, device, at, signer, approval)
}

// TypeNumber types number where right is the one waited for.
func TypeNumber(right, number string, now time.Time, tries *Tries) error {
	return typing{&approval{began: now}, right}.typed(0, number, now, tries)
}
