package grn_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/grn"
)

// A model key's binding is a DNS label of the owner and the key alone:
// either form of one organization names it alike, and another
// organization's key of the same name names another secret.
func TestModelKeyBinding_IsTheOwnersAloneInEitherForm(t *testing.T) {
	short, err := grn.ModelKeyBinding("grn:acme", "claude")
	require.NoError(t, err)
	canonical, err := grn.CanonicalOrganization("grn:acme")
	require.NoError(t, err)
	long, err := grn.ModelKeyBinding(canonical, "claude")
	require.NoError(t, err)
	assert.Equal(t, short, long)
	assert.Regexp(t, `^mk-[0-9a-f]{40}$`, short)

	other, err := grn.ModelKeyBinding("grn:globex", "claude")
	require.NoError(t, err)
	assert.NotEqual(t, short, other)
	second, err := grn.ModelKeyBinding("grn:acme", "codex")
	require.NoError(t, err)
	assert.NotEqual(t, short, second)
}

func TestModelKeyBinding_RefusesANameThatIsNoLabel(t *testing.T) {
	for _, key := range []string{"", "Claude", "-a", "a_b", string(make([]byte, 64))} {
		_, err := grn.ModelKeyBinding("grn:acme", key)
		assert.Error(t, err, key)
	}
}

// Only an organization holds a model key; a person's GRN names none.
func TestModelKeyBinding_RefusesAPerson(t *testing.T) {
	_, err := grn.ModelKeyBinding("grn:root/iam/user/ada", "claude")
	assert.Error(t, err)
}
