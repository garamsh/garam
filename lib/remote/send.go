package remote

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json/v2"
	"time"
)

// SendValueLasts is how long a host's value for a send is taken, by the
// host's own clock.
const SendValueLasts = 2 * time.Minute

// BrowserSends is how many approvals a host takes from one browser in
// any 24 hours.
const BrowserSends = 20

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

// Approved is the approval as a viewer sends it. A passkey fills in all
// three, and another key the signature alone.
type Approved struct {
	AuthenticatorData Bytes `json:"authenticatorData,omitempty"`
	ClientDataJSON    Bytes `json:"clientDataJSON,omitempty"`
	Signature         Bytes `json:"signature"`
}

// Sign approves a with a key that is no passkey.
func (a SendApproval) Sign(approval crypto.Signer) (Approved, error) {
	a.V = Version
	signed, err := signDocument(PurposeSend, a, approval)
	return Approved{Signature: signed.Signature}, err
}

// Challenge is what a passkey is asked to sign.
func (a SendApproval) Challenge() (Hash, error) {
	a.V = Version
	document, err := Encode(a)
	return PurposeSend.Hash(document), err
}

// Check refuses an approval that is not by the approval key of device
// for exactly a.
//
// The caller marks a.Value as spent before it calls Check, and so spends
// it whatever Check answers. It is also the caller that draws the value
// for one card and one device, refuses it after SendValueLasts, and
// counts the approvals of a browser, of which it takes BrowserSends in
// any 24 hours, across restarts.
func (a SendApproval) Check(device Device, given Approved) error {
	a.V = Version
	document, err := Encode(a)
	if err != nil {
		return err
	}
	if a.Button != ButtonAllowOnce && a.Button != ButtonRejectOnce || a.Device != device.ID() || device.ApprovalKey == nil {
		return ErrApproval
	}
	if device.ApprovalKey.Alg == AlgorithmP256 {
		if given.AuthenticatorData != nil || given.ClientDataJSON != nil ||
			!verify(PurposeSend, document, given.Signature, device.ApprovalKey.Key) {
			return ErrApproval
		}
		return nil
	}
	return device.ApprovalKey.checkAssertion(PurposeSend.Hash(document), given)
}

// checkAssertion checks a WebAuthn assertion over challenge.
func (k *ApprovalKey) checkAssertion(challenge Hash, given Approved) error {
	var client struct {
		CrossOrigin bool `json:"crossOrigin"`
	}
	// WebAuthn fixes the order of the first members, and that they are
	// written so. A name that is repeated is refused.
	start := `{"type":"webauthn.get","challenge":"` + challenge.String() + `","origin":` + string(appendString(nil, k.Origin))
	rest, ok := bytes.CutPrefix(given.ClientDataJSON, []byte(start))
	if !ok || !bytes.HasPrefix(rest, []byte(",")) && !bytes.HasPrefix(rest, []byte("}")) {
		return ErrApproval
	}
	if json.Unmarshal(given.ClientDataJSON, &client) != nil || client.CrossOrigin {
		return ErrApproval
	}
	const present, verified = 0x01, 0x04
	site := sha256.Sum256([]byte(k.RPID))
	data := given.AuthenticatorData
	if len(data) < 37 || !bytes.Equal(data[:32], site[:]) || data[32]&present == 0 || data[32]&verified == 0 {
		return ErrApproval
	}
	clientHash := sha256.Sum256(given.ClientDataJSON)
	digest := sha256.Sum256(append(bytes.Clone(data), clientHash[:]...))
	parsed, err := x509.ParsePKIXPublicKey(k.Key)
	if err != nil {
		return ErrApproval
	}
	switch public := parsed.(type) {
	case *ecdsa.PublicKey:
		if ecdsa.VerifyASN1(public, digest[:], given.Signature) {
			return nil
		}
	case *rsa.PublicKey:
		if rsa.VerifyPKCS1v15(public, crypto.SHA256, digest[:], given.Signature) == nil {
			return nil
		}
	}
	return ErrApproval
}

// BrowserLasts is how long a browser's approval holds without use.
const BrowserLasts = 30 * 24 * time.Hour

// BrowserVoid says whether a host voids a browser it last counted an
// opened of at last, or took the entry of where it never did. Both are
// in milliseconds of the host's clock.
func BrowserVoid(last, now int64) bool { return now-last >= BrowserLasts.Milliseconds() }
