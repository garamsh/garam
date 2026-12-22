package cowork_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/cowork"
)

func TestPieceCountAndLen(t *testing.T) {
	for name, c := range map[string]struct {
		size        int64
		count, last int
	}{
		"empty":            {0, 0, 0},
		"one byte":         {1, 1, 1},
		"one piece":        {cowork.PieceSize, 1, cowork.PieceSize},
		"a byte past one":  {cowork.PieceSize + 1, 2, 1},
		"the file's limit": {500 << 20, 125, cowork.PieceSize},
	} {
		assert.Equal(t, c.count, cowork.PieceCount(c.size), name)
		var total int64
		for n := range c.count {
			l, ok := cowork.PieceLen(c.size, n)
			require.True(t, ok, name)
			total += int64(l)
			if n == c.count-1 {
				assert.Equal(t, c.last, l, name)
			}
		}
		assert.Equal(t, c.size, total, name)
		for _, n := range []int{-1, c.count} {
			_, ok := cowork.PieceLen(c.size, n)
			assert.False(t, ok, "%s: piece %d", name, n)
		}
	}
}

func TestPiecesOf(t *testing.T) {
	const size = 2*cowork.PieceSize + 10
	for name, c := range map[string]struct {
		from, to    int64
		first, last int
		ok          bool
	}{
		"inside the first":     {0, 99, 0, 0, true},
		"the last of a piece":  {cowork.PieceSize - 1, cowork.PieceSize - 1, 0, 0, true},
		"across two":           {cowork.PieceSize - 1, cowork.PieceSize, 0, 1, true},
		"past the end":         {cowork.PieceSize, 1 << 40, 1, 2, true},
		"starting at the size": {size, size + 1, 0, 0, false},
		"backwards":            {5, 4, 0, 0, false},
		"before the start":     {-1, 4, 0, 0, false},
	} {
		first, last, ok := cowork.PiecesOf(size, c.from, c.to)
		assert.Equal(t, c.ok, ok, name)
		assert.Equal(t, c.first, first, name)
		assert.Equal(t, c.last, last, name)
	}
	_, _, ok := cowork.PiecesOf(0, 0, 0)
	assert.False(t, ok, "an empty file has no byte")
}

func TestOpenPiece_OpensAPieceAtItsOwnPlaceAlone(t *testing.T) {
	key := cowork.NewFileKey()
	const size = 2 * cowork.PieceSize
	place := cowork.Piece{File: "file-a", Size: size, Number: 0, Object: "object-1"}
	plain := bytes.Repeat([]byte("x"), cowork.PieceSize)
	sealed, err := cowork.SealPiece(key, place, plain)
	require.NoError(t, err)
	assert.False(t, bytes.Contains(sealed, plain[:64]), "the bytes are not kept readable")

	opened, err := cowork.OpenPiece(key, place, sealed)
	require.NoError(t, err)
	assert.Equal(t, plain, opened)

	// Each differs from the place above in one thing only.
	for name, p := range map[string]cowork.Piece{
		"moved to another number":                  {File: "file-a", Size: size, Number: 1, Object: "object-1"},
		"another file's":                           {File: "file-b", Size: size, Number: 0, Object: "object-1"},
		"an earlier try's object":                  {File: "file-a", Size: size, Number: 0, Object: "object-2"},
		"a piece left out, so the file is shorter": {File: "file-a", Size: cowork.PieceSize, Number: 0, Object: "object-1"},
		"a piece repeated, so the file is longer":  {File: "file-a", Size: 3 * cowork.PieceSize, Number: 0, Object: "object-1"},
		"the same count of another size":           {File: "file-a", Size: size - 1, Number: 0, Object: "object-1"},
		"a number the file does not have":          {File: "file-a", Size: size, Number: 2, Object: "object-1"},
	} {
		_, err := cowork.OpenPiece(key, p, sealed)
		assert.ErrorIs(t, err, cowork.ErrPieceDamaged, name)
	}

	_, err = cowork.OpenPiece(cowork.NewFileKey(), place, sealed)
	assert.ErrorIs(t, err, cowork.ErrPieceDamaged, "another key")
	changed := bytes.Clone(sealed)
	changed[len(changed)-1] ^= 1
	_, err = cowork.OpenPiece(key, place, changed)
	assert.ErrorIs(t, err, cowork.ErrPieceDamaged, "changed bytes")
}

func TestSealPiece_RefusesAWrongNumberOrLength(t *testing.T) {
	key := cowork.NewFileKey()
	place := cowork.Piece{File: "file-a", Size: 10, Number: 0, Object: "object-1"}
	_, err := cowork.SealPiece(key, place, make([]byte, 10))
	require.NoError(t, err)

	for name, n := range map[string]int{"short": 9, "long": 11} {
		_, err := cowork.SealPiece(key, place, make([]byte, n))
		assert.ErrorIs(t, err, cowork.ErrUploadPart, name)
	}
	place.Number = 1
	_, err = cowork.SealPiece(key, place, make([]byte, 10))
	assert.ErrorIs(t, err, cowork.ErrUploadPart, "no such piece")
}
