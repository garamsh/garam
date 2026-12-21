// Package browserpin reads the signed pin of the browser target's Chromium and installs the build it
// names (garam ADR 0366 §2, bot ADR 0106 decision 4).
//
// The pin is browser-pin.json beside a detached OpenPGP signature of the garam packages key. It names a
// version of chrome-headless-shell from Chrome for Testing, the sha256 of the linux64 zip, and a date
// after which a PC that has not read a newer pin turns the browser off. The build is fetched from
// Chrome for Testing's own storage at an address this package derives from the version, so a pin cannot
// point anywhere else.
package browserpin

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
)

// The refusals of a pin.
var (
	// ErrSignature is a pin whose signature is missing, malformed, or not made by a key the PC trusts.
	ErrSignature = errors.New("the pin's signature is not one of a trusted key")
	// ErrInvalid is a pin that is no pin: unknown member, bad version, bad sha256 or bad date.
	ErrInvalid = errors.New("the pin is invalid")
	// ErrExpired is a pin whose notAfter has passed.
	ErrExpired = errors.New("the pin's notAfter has passed")
)

// Pin is the content of browser-pin.json.
type Pin struct {
	// Version is the chrome-headless-shell version, four numbers separated by dots.
	Version string `json:"version"`
	// SHA256 is the lowercase hex digest of the linux64 zip.
	SHA256 string `json:"sha256"`
	// NotAfter is the instant after which a PC holding this pin turns the browser off.
	NotAfter time.Time `json:"notAfter"`
}

var versionPattern = regexp.MustCompile(`^[0-9]{1,5}(\.[0-9]{1,6}){3}$`)

// Parse verifies the detached signature of pin against keys, then reads pin strictly and refuses it
// at or after its notAfter by now. A pin whose signature fails is refused before its content is read.
func Parse(pin, signature []byte, keys openpgp.EntityList, now time.Time) (Pin, error) {
	if len(keys) == 0 {
		return Pin{}, fmt.Errorf("%w: no key is trusted", ErrSignature)
	}
	if _, err := openpgp.CheckDetachedSignature(keys, bytes.NewReader(pin), bytes.NewReader(signature), nil); err != nil {
		if _, armoredErr := openpgp.CheckArmoredDetachedSignature(keys, bytes.NewReader(pin), bytes.NewReader(signature), nil); armoredErr != nil {
			return Pin{}, fmt.Errorf("%w: %v", ErrSignature, armoredErr)
		}
	}
	var p Pin
	decoder := json.NewDecoder(bytes.NewReader(pin))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&p); err != nil {
		return Pin{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if decoder.More() {
		return Pin{}, fmt.Errorf("%w: more than one document", ErrInvalid)
	}
	if !versionPattern.MatchString(p.Version) {
		return Pin{}, fmt.Errorf("%w: version %q", ErrInvalid, p.Version)
	}
	if raw, err := hex.DecodeString(p.SHA256); err != nil || len(raw) != 32 || p.SHA256 != hex.EncodeToString(raw) {
		return Pin{}, fmt.Errorf("%w: sha256 is not 64 lowercase hex digits", ErrInvalid)
	}
	if p.NotAfter.IsZero() {
		return Pin{}, fmt.Errorf("%w: no notAfter", ErrInvalid)
	}
	if !now.Before(p.NotAfter) {
		return Pin{}, fmt.Errorf("%w: %s", ErrExpired, p.NotAfter.Format(time.RFC3339))
	}
	return p, nil
}

// Keys reads the armored public keys the PC trusts for pins.
func Keys(armored []byte) (openpgp.EntityList, error) {
	keys, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(armored))
	if err != nil {
		return nil, fmt.Errorf("read the trusted keys: %w", err)
	}
	return keys, nil
}
