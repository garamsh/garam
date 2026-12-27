package remote

import (
	"bytes"
	"crypto"
	"slices"
	"time"
)

// The suites of version 1. Both have HKDF-SHA256.
const (
	// SuiteChaCha is HPKE with X25519 and ChaCha20-Poly1305.
	SuiteChaCha int64 = 1
	// SuiteAES is HPKE with P-256 and AES-256-GCM. A browser keeps such
	// a key where no script can export it (ADR-0468).
	SuiteAES int64 = 2
)

// How long a receiving key is given out, and how long its private half
// is kept after a newer one was.
const (
	KeyLasts = 7 * 24 * time.Hour
	KeyKept  = 8 * 24 * time.Hour
)

// ReceivingKey is one public key others seal to.
type ReceivingKey struct {
	Key Bytes `json:"key"`
	// Number names the key for good.
	Number int64   `json:"number"`
	Suites []int64 `json:"suites"`
}

// KeyDocument is what a device says of its receiving keys.
type KeyDocument struct {
	Account  string         `json:"account"`
	At       int64          `json:"at"`
	Device   Hash           `json:"device"`
	Keys     []ReceivingKey `json:"keys"`
	Sequence int64          `json:"sequence"`
	V        int64          `json:"v"`
}

// Sign signs d with the device's identity key.
func (d KeyDocument) Sign(identity crypto.Signer) (Signed, error) {
	d.V = Version
	return signDocument(PurposeKeys, d, identity)
}

// KeyFor is the key that takes suite, and whether there is one.
func (d KeyDocument) KeyFor(suite int64) (ReceivingKey, bool) {
	for _, key := range d.Keys {
		if slices.Contains(key.Suites, suite) {
			return key, true
		}
	}
	return ReceivingKey{}, false
}

// NextKeyDocument is what next says, where it may take the place of
// held, the last one taken of device. The same document again is no
// change and no error.
func NextKeyDocument(held, next Signed, account string, device Device) (KeyDocument, error) {
	last, err := readKeyDocument(held, account, device)
	if err != nil {
		return KeyDocument{}, err
	}
	d, err := readKeyDocument(next, account, device)
	switch {
	case err != nil:
		return KeyDocument{}, err
	case d.Sequence < last.Sequence:
		return KeyDocument{}, ErrSequenceLow
	case d.Sequence == last.Sequence && !bytes.Equal(held.Document, next.Document):
		return KeyDocument{}, ErrSequenceSame
	case !d.goesOnFrom(last):
		return KeyDocument{}, ErrDevice
	}
	return d, nil
}

// goesOnFrom says whether each key of d is one of last, under its
// number, or has a number higher than all of last.
func (d KeyDocument) goesOnFrom(last KeyDocument) bool {
	highest, before := int64(0), map[int64]Bytes{}
	for _, key := range last.Keys {
		highest, before[key.Number] = max(highest, key.Number), key.Key
	}
	for _, key := range d.Keys {
		if held, ok := before[key.Number]; ok && !bytes.Equal(held, key.Key) || !ok && key.Number <= highest {
			return false
		}
	}
	return true
}

// readKeyDocument checks that s is device's and what it holds.
func readKeyDocument(s Signed, account string, device Device) (KeyDocument, error) {
	var d KeyDocument
	if err := decode(s.Document, &d); err != nil {
		return KeyDocument{}, err
	}
	if !verify(PurposeKeys, s.Document, s.Signature, device.IdentityKey) {
		return KeyDocument{}, ErrSignature
	}
	if d.Account != account {
		return KeyDocument{}, ErrAccount
	}
	if d.Device != device.ID() || d.Sequence < 1 || len(d.Keys) > 4 {
		return KeyDocument{}, ErrDevice
	}
	var suites, numbers []int64
	for _, key := range d.Keys {
		if key.Number < 1 || len(key.Suites) < 1 {
			return KeyDocument{}, ErrDevice
		}
		numbers = append(numbers, key.Number)
		suites = append(suites, key.Suites...)
		// A key has one curve, so it serves one of the two suites.
		for _, suite := range key.Suites {
			curve, _, known := suiteOf(suite)
			if !known {
				continue
			}
			if _, err := curve.NewPublicKey(key.Key); err != nil {
				return KeyDocument{}, ErrDevice
			}
		}
	}
	if repeated(suites) || repeated(numbers) {
		return KeyDocument{}, ErrDevice
	}
	for _, suite := range device.Suites {
		if !slices.Contains(suites, suite) {
			return KeyDocument{}, ErrDevice
		}
	}
	return d, nil
}
