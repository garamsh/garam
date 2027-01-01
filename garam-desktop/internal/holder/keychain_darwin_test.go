//go:build cgo

package holder

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// A test is signed for no keychain of garam's, as any other program of
// the person's is.
func TestKeychain_GivesNoKeyToAProgramThatIsNotSignedForIt(t *testing.T) {
	_, err := KeyIn(Keychain{})
	require.ErrorContains(t, err, "signed for 0 access groups")
}
