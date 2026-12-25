package versions

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"github.com/garamsh/garam/lib/errorx"
)

// KeysPath is where the package installs the public half of the packages
// key (ADR-0322). It is root's, and no other file is trusted.
const KeysPath = "/usr/share/garam/packages-key.asc"

// ErrSignature is an `update.json` that no key of the PC's signed.
var ErrSignature = errorx.New(errorx.KindPermissionDenied, "its update.json is not signed by the packages key")

// ErrExpired is a manifest new to the PC whose key is good no more.
var ErrExpired = errorx.New(errorx.KindFailedPrecondition, "the key that signed its update.json has expired or was replaced")

// ErrClock is a manifest that was signed later than it is on this PC.
var ErrClock = errorx.New(errorx.KindFailedPrecondition, "its update.json was signed later than this PC's date")

// ReadKeys reads a file of armored public keys.
func ReadKeys(path string) (openpgp.EntityList, error) {
	f, err := os.Open(path) //nolint:gosec // the caller names the package's own
	if err != nil {
		return nil, errorx.Wrap(err, "read the packages key", errorx.KindFailedPrecondition)
	}
	defer func() { _ = f.Close() }()
	keys, err := openpgp.ReadArmoredKeyRing(f)
	if err != nil {
		return nil, errorx.Wrap(err, "read the packages key", errorx.KindFailedPrecondition)
	}
	return keys, nil
}

// CheckSigned holds a version that is on the PC to its signature. One of
// several is enough, since a PC may know one of two subkeys. Each is
// judged by the date it was made, so that a version goes on starting
// after its subkey expired or was replaced. A subkey whose revocation
// says it was stolen signs nothing, whatever the date.
//
// The date is the signer's word, so a version that is new to the PC is
// held to CheckNew.
func CheckSigned(manifest, signatures []byte, keys openpgp.EntityList) error {
	return checkSigned(manifest, signatures, keys, func(s *packet.Signature) time.Time { return s.CreationTime })
}

// CheckNew holds a manifest that is new to this PC to keys as they are
// now. The date of a signature is its signer's word, so whoever holds a
// key that expired could date one back: such a one is ErrExpired.
// One that would be good at a later time than now is ErrClock.
func CheckNew(manifest, signatures []byte, keys openpgp.EntityList, now time.Time) error {
	err := checkSigned(manifest, signatures, keys, func(*packet.Signature) time.Time { return now })
	if err == nil {
		return nil
	}
	var signed time.Time
	if checkSigned(manifest, signatures, keys, func(s *packet.Signature) time.Time { signed = s.CreationTime; return signed }) != nil {
		return err
	}
	if now.Before(signed) {
		return fmt.Errorf("%w: %w", ErrClock, err)
	}
	return fmt.Errorf("%w: %w", ErrExpired, err)
}

func checkSigned(manifest, signatures []byte, keys openpgp.EntityList, at func(*packet.Signature) time.Time) error {
	packets := packet.NewReader(bytes.NewReader(signatures))
	why := errors.New("it holds no signature")
	for {
		p, err := packets.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%w: %w", ErrSignature, why)
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrSignature, err)
		}
		signature, ok := p.(*packet.Signature)
		if !ok {
			return fmt.Errorf("%w: it holds something else than signatures", ErrSignature)
		}
		if why = check(manifest, signature, keys, at(signature)); why == nil {
			return nil
		}
	}
}

func check(manifest []byte, signature *packet.Signature, keys openpgp.EntityList, at time.Time) error {
	var raw bytes.Buffer
	if err := signature.Serialize(&raw); err != nil {
		return err
	}
	_, err := openpgp.CheckDetachedSignature(keys, bytes.NewReader(manifest), &raw, &packet.Config{Time: func() time.Time { return at }})
	return err
}
