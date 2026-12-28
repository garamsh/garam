package hostworkspace

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// ownLoginProvider is a provider with a login folder "0a1b", the own login of the Bot of identity "owner",
// and one of the place, "2c3d", where isolation is off for the identities of open.
func ownLoginProvider(t *testing.T, open ...string) *Provider {
	t.Helper()
	logins := t.TempDir()
	for _, account := range []string{"0a1b", "2c3d"} {
		require.NoError(t, os.MkdirAll(filepath.Join(logins, ClaudeHarness, account), 0o700))
	}

	return &Provider{cfg: Config{
		Logins:     logins,
		Unisolates: func(uid string) bool { return slices.Contains(open, uid) },
		AccountOwner: func(_, account string) string {
			if account == "0a1b" {
				return "owner"
			}
			return ""
		},
	}}
}

func onAccount(identity, account string, unisolated bool) v1alpha1.Spec {
	spec := v1alpha1.Spec{Labels: map[string]string{LabelBotUID: identity, LabelAccount: account}}
	if unisolated {
		spec.Labels[LabelUnisolated] = "true"
	}

	return spec
}

func TestOwnLogin_IsGivenToItsBotsUnisolatedRunAlone(t *testing.T) {
	p := ownLoginProvider(t, "owner", "another")

	own := onAccount("owner", "0a1b", true)
	dir, err := p.namedLogin(own)
	require.NoError(t, err)
	assert.Equal(t, "0a1b", filepath.Base(dir))
	assert.True(t, p.opened(own))

	for name, spec := range map[string]v1alpha1.Spec{
		"its Bot in a sandbox":           onAccount("owner", "0a1b", false),
		"another Bot's run":              onAccount("another", "0a1b", true),
		"another Bot's run in a sandbox": onAccount("another", "0a1b", false),
		"a run of no identity":           onAccount("", "0a1b", true),
	} {
		_, err := p.namedLogin(spec)
		assert.ErrorIs(t, err, errOwnLogin, name)
		assert.False(t, p.opened(spec), name)
	}
}

func TestOwnLogin_IsGivenNoMoreOnceItsBotIsIsolatedAgain(t *testing.T) {
	p := ownLoginProvider(t)

	_, err := p.namedLogin(onAccount("owner", "0a1b", true))

	assert.ErrorIs(t, err, errOwnLogin)
}

// An account of the place is one that workspaces in a sandbox write too.
func TestUnisolated_AnAccountOfThePlaceOpensNoRun(t *testing.T) {
	p := ownLoginProvider(t, "owner")

	assert.False(t, p.opened(onAccount("owner", "2c3d", true)))
	_, err := p.namedLogin(onAccount("owner", "2c3d", false))
	assert.NoError(t, err)
}
