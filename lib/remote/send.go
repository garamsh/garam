package remote

import (
	"crypto"
	"time"
)

// SendValueLasts is how long a host's value for a send is taken, by the
// host's own clock.
const SendValueLasts = 2 * time.Minute

// The buttons of a send that a viewer has.
const (
	ButtonAllowOnce  = "allow_once"
	ButtonRejectOnce = "reject_once"
)

// SendApproval is what a person approves with their approval key. The
// host makes it from its own rows and never from what a viewer sent.
type SendApproval struct {
	Account string `json:"account"`
	Button  string `json:"button"`
	Card    string `json:"card"`
	Device  Hash   `json:"device"`
	Digest  string `json:"digest"`
	Host    Hash   `json:"host"`
	V       int64  `json:"v"`
	Value   Hash   `json:"value"`
}

// Approved is the approval as a viewer sends it.
type Approved struct {
	Signature Bytes `json:"signature"`
}

// Sign approves a with an approval key.
func (a SendApproval) Sign(approval crypto.Signer) (Approved, error) {
	a.V = Version
	signed, err := signDocument(PurposeSend, a, approval)
	return Approved{Signature: signed.Signature}, err
}

// Check refuses an approval that is not by the approval key of device
// for exactly a.
//
// The caller marks a.Value as spent before it calls Check, and so spends
// it whatever Check answers. It is also the caller that draws the value
// for one card and one device, and refuses it after SendValueLasts.
func (a SendApproval) Check(device Device, given Approved) error {
	a.V = Version
	document, err := Encode(a)
	if err != nil {
		return err
	}
	if a.Button != ButtonAllowOnce && a.Button != ButtonRejectOnce || a.Device != device.ID() ||
		!device.ApprovalKey.signsEntries() || !verify(PurposeSend, document, given.Signature, device.ApprovalKey.Key) {
		return ErrApproval
	}
	return nil
}
