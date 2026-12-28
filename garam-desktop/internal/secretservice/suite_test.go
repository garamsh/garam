package secretservice_test

import (
	"crypto/rand"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secretservice"
)

// keyringSuite is what every system's keyring owes, run by each of them
// on its own. Its references are of this run alone, and forgotten after
// it, since on macOS they are in the person's own Keychain.
func keyringSuite(t *testing.T) {
	t.Helper()
	prefix := "garam-test/" + rand.Text() + "/"
	ref := func(t *testing.T, name string) string {
		t.Helper()
		full := prefix + name
		t.Cleanup(func() { _ = secretservice.Delete(full) })
		return full
	}

	t.Run("there is a keyring and nothing to unlock", func(t *testing.T) {
		require.NoError(t, secretservice.Available())
		require.NoError(t, secretservice.Unlock(t.Context()))
		locked, err := secretservice.Locked()
		require.NoError(t, err)
		assert.False(t, locked)
	})
	t.Run("a value that was never kept is not found", func(t *testing.T) {
		_, err := secretservice.Get(ref(t, "none"))
		assert.ErrorIs(t, err, secretservice.ErrNotFound)
		assert.ErrorIs(t, secretservice.Delete(ref(t, "none")), secretservice.ErrNotFound)
	})
	for name, value := range map[string]string{
		"a value of 8 KiB":  strings.Repeat("0123456789abcdef", 512),
		"a value in Korean": "비밀 값 한글, 그리고 줄 바꿈\n하나",
		"an empty value":    "",
	} {
		t.Run(name+" is read back as it was", func(t *testing.T) {
			at := ref(t, name)
			require.NoError(t, secretservice.Set(at, value))
			read, err := secretservice.Get(at)
			require.NoError(t, err)
			assert.Equal(t, value, read)
		})
	}
	t.Run("a value is written over, kept apart from another and forgotten", func(t *testing.T) {
		at, other := ref(t, "over"), ref(t, "other")
		require.NoError(t, secretservice.Set(at, "the first, which is the longer one"))
		require.NoError(t, secretservice.Set(other, "kept"))
		require.NoError(t, secretservice.Set(at, "two"))
		read, err := secretservice.Get(at)
		require.NoError(t, err)
		assert.Equal(t, "two", read)

		require.NoError(t, secretservice.Delete(at))

		_, err = secretservice.Get(at)
		assert.ErrorIs(t, err, secretservice.ErrNotFound)
		read, err = secretservice.Get(other)
		require.NoError(t, err)
		assert.Equal(t, "kept", read)
	})
}
