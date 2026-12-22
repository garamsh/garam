package cowork

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"

	"github.com/garamsh/garam/lib/errorx"
)

// PieceSize is the bytes of each piece of a file but the last
// (ADR-0387 decision 2). A part of an upload is one piece.
const PieceSize = 4 << 20

// The refusals of a piece.
var (
	ErrUploadPart = errorx.NewWithCode(errorx.KindInvalidArgument, "cowork.upload_part",
		"a part is one the file has, of the length its place gives it", nil)
	ErrPieceDamaged = errorx.New(errorx.KindDataLoss, "a piece of the file does not open")
)

// PieceCount is how many pieces a file of size bytes is kept in; an
// empty file has none.
func PieceCount(size int64) int {
	if size <= 0 {
		return 0
	}
	return int((size-1)/PieceSize) + 1
}

// PieceLen is the bytes piece n, from 0, of a file of size bytes holds,
// and false where the file has no such piece.
func PieceLen(size int64, n int) (int, bool) {
	if n < 0 || n >= PieceCount(size) {
		return 0, false
	}
	return int(min(PieceSize, size-int64(n)*PieceSize)), true
}

// PiecesOf are the first and the last piece that hold the bytes from
// from to to, both counted in, of a file of size bytes; to may run past
// the end. It is false where the file holds none of them.
func PiecesOf(size, from, to int64) (first, last int, ok bool) {
	if from < 0 || from >= size || to < from {
		return 0, 0, false
	}
	return int(from / PieceSize), int(min(to, size-1) / PieceSize), true
}

// FileKey seals the pieces of one file, and no other's. Its keeper
// keeps it sealed under the page's key.
type FileKey [32]byte

// NewFileKey is a random key for a new file.
func NewFileKey() FileKey {
	var k FileKey
	// Read never fails; it ends the program where the system gives no
	// randomness.
	_, _ = rand.Read(k[:])
	return k
}

// Piece names the place a piece is sealed to: its file, the file's
// exact size, its number from 0, and the object it is stored in, which
// is new for every write. A sealed piece opens at that place alone.
type Piece struct {
	File   string
	Size   int64
	Number int
	Object string
}

// SealPiece seals the bytes of a piece with AES-256-GCM under a random
// nonce, which leads the answer. A number the file does not have, or
// bytes of another length than its place holds, is [ErrUploadPart].
func SealPiece(key FileKey, p Piece, plain []byte) ([]byte, error) {
	if n, ok := PieceLen(p.Size, p.Number); !ok || n != len(plain) {
		return nil, ErrUploadPart
	}
	aead, err := pieceAEAD(key)
	if err != nil {
		return nil, err
	}
	return aead.Seal(nil, nil, plain, p.data()), nil
}

// OpenPiece opens what [SealPiece] sealed for the same place under the
// same key, and answers [ErrPieceDamaged] for anything else.
func OpenPiece(key FileKey, p Piece, sealed []byte) ([]byte, error) {
	want, ok := PieceLen(p.Size, p.Number)
	if !ok {
		return nil, ErrPieceDamaged
	}
	aead, err := pieceAEAD(key)
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, nil, sealed, p.data())
	if err != nil || len(plain) != want {
		return nil, ErrPieceDamaged
	}
	return plain, nil
}

func pieceAEAD(key FileKey) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, errorx.Wrap(err, "file key", errorx.KindInternal)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, errorx.Wrap(err, "file key", errorx.KindInternal)
	}
	return aead, nil
}

// data is the additional data a piece is bound by. Each string is led
// by its length, so no two places write the same bytes.
func (p Piece) data() []byte {
	b := []byte("cowork-file-piece/1")
	for _, s := range []string{p.File, p.Object} {
		b = binary.BigEndian.AppendUint64(b, uint64(len(s)))
		b = append(b, s...)
	}
	for _, n := range []int64{p.Size, int64(p.Number), int64(PieceCount(p.Size))} {
		b = binary.BigEndian.AppendUint64(b, uint64(n))
	}
	return b
}
