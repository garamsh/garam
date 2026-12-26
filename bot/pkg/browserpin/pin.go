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
	"strconv"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// The refusals of a pin.
var (
	// ErrSignature is a pin whose signature is missing, malformed, or not made by a key the PC trusts.
	ErrSignature = errors.New("the pin's signature is not one of a trusted key")
	// ErrInvalid is a pin that is no pin: unknown member, bad version, bad sha256 or bad date.
	ErrInvalid = errors.New("the pin is invalid")
	// ErrExpired is a pin whose notAfter has passed.
	ErrExpired = errors.New("the pin's notAfter has passed")
	// ErrRollback is a pin older than the one the PC holds: an older version or an earlier notAfter.
	ErrRollback = errors.New("the pin is older than the pin held")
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
	p, err := Verify(pin, signature, keys, now)
	if err != nil {
		return Pin{}, err
	}
	if !now.Before(p.NotAfter) {
		return Pin{}, fmt.Errorf("%w: %s", ErrExpired, p.NotAfter.Format(time.RFC3339))
	}
	return p, nil
}

// Verify is Parse without the expiry: the signature and the content are checked and a pin past its
// notAfter is answered as it is. A PC holds an expired pin so that it can refuse an older one.
func Verify(pin, signature []byte, keys openpgp.EntityList, now time.Time) (Pin, error) {
	if len(keys) == 0 {
		return Pin{}, fmt.Errorf("%w: no key is trusted", ErrSignature)
	}
	config := &packet.Config{Time: func() time.Time { return now }}
	if _, err := openpgp.CheckDetachedSignature(keys, bytes.NewReader(pin), bytes.NewReader(signature), config); err != nil {
		if _, armoredErr := openpgp.CheckArmoredDetachedSignature(keys, bytes.NewReader(pin), bytes.NewReader(signature), config); armoredErr != nil {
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
	return p, nil
}

// Same reports whether q is the pin p: the same version and notAfter.
func (p Pin) Same(q Pin) bool {
	return p.Version == q.Version && p.NotAfter.Equal(q.NotAfter)
}

// OlderThan reports whether p is a step back from held: an older version or an earlier notAfter.
func (p Pin) OlderThan(held Pin) bool {
	return compareVersions(p.Version, held.Version) < 0 || p.NotAfter.Before(held.NotAfter)
}

// compareVersions orders two versions that match versionPattern, number by number.
func compareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range as {
		x, _ := strconv.Atoi(as[i])
		y, _ := strconv.Atoi(bs[i])
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Keys reads the armored public keys the PC trusts for pins.
func Keys(armored []byte) (openpgp.EntityList, error) {
	keys, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(armored))
	if err != nil {
		return nil, fmt.Errorf("read the trusted keys: %w", err)
	}
	return keys, nil
}
