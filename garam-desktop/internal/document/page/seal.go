// Package page keeps a personal space's Cowork as sealed files named by
// page ID (ADR-0371), on the rules of lib/cowork. A page is a title, a
// body, values by property ID and a sheet for its children
// (ADR-0363); this package holds that model and the files it is kept
// in, and nothing of the node projection the rest of the app still
// reads.
//
// Every file is sealed under a key made from the space key, which the
// operating system's keychain keeps and no file holds. A file's name is
// its page's ID, and its head says the ID and the key version in the
// clear; the title, the body, the values, the sheet, the links and
// everything else are sealed. No value read back from the disk names a
// word the person wrote.
package page

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"strconv"

	"github.com/garamsh/garam/lib/errorx"
)

// KeyVersion is the version of the space key the first release makes.
const KeyVersion = 1

// keyBytes is the size of the space key.
const keyBytes = 32

// magic opens every sealed file, then a space, the key version, a
// space, the page's ID and a line break: the clear head.
const magic = "garam-cowork 1"

// ErrSealed refuses a file that does not open under the page's key: it
// was changed, moved to another file or sealed under another key.
var ErrSealed = errorx.NewWithCode(errorx.KindDataLoss, "cowork.sealed",
	"a Cowork file does not open under this PC's key", nil)

// ErrKeyVersion refuses a file sealed under a key version this release
// does not hold.
var ErrKeyVersion = errorx.NewWithCode(errorx.KindFailedPrecondition, "cowork.key_version",
	"a Cowork file is sealed under a key version this release does not hold", nil)

// sealer seals and opens the files of one space key.
type sealer struct {
	version int
	key     []byte
}

// pageKey is HKDF-SHA256 of the space key, with the info
// "garam cowork page 1" and the page ID, as garam-server's ADR 0356
// decision 7 has it. It is never kept.
func (s sealer) pageKey(id string) ([]byte, error) {
	return hkdf.Key(sha256.New, s.key, nil, "garam cowork page 1"+id, keyBytes)
}

// aad binds a sealed value to its page, its column and, for a version,
// its number, so a value moved to another file does not open.
func aad(id, column string, version int) []byte {
	return []byte("garam cowork|" + id + "|" + column + "|" + strconv.Itoa(version))
}

func head(version int, id string) []byte {
	return []byte(magic + " " + strconv.Itoa(version) + " " + id + "\n")
}

// seal makes the file of plain: the head, a random nonce and the
// AES-256-GCM sealing of plain under the page's key.
func (s sealer) seal(id, column string, number int, plain []byte) ([]byte, error) {
	key, err := s.pageKey(id)
	if err != nil {
		return nil, errorx.Wrap(err, "derive a page key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errorx.Wrap(err, "seal a Cowork file")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errorx.Wrap(err, "seal a Cowork file")
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, errorx.Wrap(err, "seal a Cowork file")
	}
	out := append(head(s.version, id), nonce...)
	return gcm.Seal(out, nonce, plain, aad(id, column, number)), nil
}

// open reads the file named id: ErrSealed where it does not open.
func (s sealer) open(id, column string, number int, file []byte) ([]byte, error) {
	version, name, rest, err := parseHead(file)
	if err != nil {
		return nil, err
	}
	if name != id {
		return nil, ErrSealed
	}
	if version != s.version {
		return nil, ErrKeyVersion
	}
	key, err := s.pageKey(id)
	if err != nil {
		return nil, errorx.Wrap(err, "derive a page key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errorx.Wrap(err, "open a Cowork file")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errorx.Wrap(err, "open a Cowork file")
	}
	if len(rest) < gcm.NonceSize() {
		return nil, ErrSealed
	}
	plain, err := gcm.Open(nil, rest[:gcm.NonceSize()], rest[gcm.NonceSize():], aad(id, column, number))
	if err != nil {
		return nil, ErrSealed
	}
	return plain, nil
}

// parseHead reads a file's clear head: its key version and the ID it
// says, and what follows.
func parseHead(file []byte) (version int, id string, rest []byte, err error) {
	line, rest, ok := bytes.Cut(file, []byte("\n"))
	if !ok {
		return 0, "", nil, ErrSealed
	}
	if _, err := fmt.Sscanf(string(line), magic+" %d %s", &version, &id); err != nil {
		return 0, "", nil, ErrSealed
	}
	return version, id, rest, nil
}

// newKey makes a space key: 32 random bytes.
func newKey() ([]byte, error) {
	key := make([]byte, keyBytes)
	if _, err := rand.Read(key); err != nil {
		return nil, errorx.Wrap(err, "make a space key")
	}
	return key, nil
}
