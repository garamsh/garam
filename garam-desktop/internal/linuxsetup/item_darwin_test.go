//go:build cgo

package linuxsetup

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A test is in no app, and has no login item to register.
func TestLoginItem_IsNoneOfAProgramInNoApp(t *testing.T) {
	item := LoginItem("sh.garam.test.none")
	assert.False(t, item.Blocked())
	require.NoError(t, item.Unregister())
	require.Error(t, item.Register())
}
