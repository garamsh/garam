package remote

import "crypto"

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
	device, ok := l.Reachable(c.Device)
	if !ok {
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
