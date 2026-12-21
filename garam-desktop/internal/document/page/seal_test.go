package page

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testKey(t *testing.T) sealer {
	t.Helper()
	key := make([]byte, 32)
	_, err := rand.Read(key)
	require.NoError(t, err)
	return sealer{version: KeyVersion, key: key}
}

func TestSeal_OpensWhatItSealedAndHoldsNoPlaintext(t *testing.T) {
	s := testKey(t)
	plain := []byte("a title nobody else may read")
	file, err := s.seal("id-1", "page", 0, plain)
	require.NoError(t, err)
	assert.False(t, bytes.Contains(file, plain))

	got, err := s.open("id-1", "page", 0, file)
	require.NoError(t, err)
	assert.Equal(t, plain, got)
}

func TestSeal_AValueMovedToAnotherSlotDoesNotOpen(t *testing.T) {
	s := testKey(t)
	file, err := s.seal("id-1", "page", 0, []byte("x"))
	require.NoError(t, err)

	for _, c := range []struct {
		name, id, column string
		number           int
	}{
		{"another page", "id-2", "page", 0},
		{"another column", "id-1", "version", 0},
		{"another number", "id-1", "page", 1},
	} {
		_, err := s.open(c.id, c.column, c.number, file)
		assert.True(t, errors.Is(err, ErrSealed), c.name)
	}
}

func TestSeal_AnotherKeyAndATamperedFileDoNotOpen(t *testing.T) {
	s := testKey(t)
	file, err := s.seal("id-1", "page", 0, []byte("x"))
	require.NoError(t, err)

	_, err = testKey(t).open("id-1", "page", 0, file)
	assert.ErrorIs(t, err, ErrSealed)

	file[len(file)-1] ^= 1
	_, err = s.open("id-1", "page", 0, file)
	assert.ErrorIs(t, err, ErrSealed)
}

func TestSeal_ANewKeyIsThirtyTwoRandomBytes(t *testing.T) {
	a, err := newKey()
	require.NoError(t, err)
	b, err := newKey()
	require.NoError(t, err)
	assert.Len(t, a, 32)
	assert.NotEqual(t, a, b)
}
