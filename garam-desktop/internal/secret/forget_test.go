package secret_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// The gateway of garam's Linux cannot be asked once that Linux is off,
// and what the hub allows is taken back all the same.
func TestForgetGrants_TakesBackInTheHubWithNoLinuxToAsk(t *testing.T) {
	open, _, _ := restartable(t)
	before := open(&gateway{held: map[string]kept{}})
	web := github(t, before, "ann", "bob")
	claude(t, before, "ann")
	off := open(egress.NewInLinux(t.TempDir(), bridge.Folder(t.TempDir()), nil))

	require.NoError(t, off.ForgetGrants(t.Context(), "ann"))

	listed, err := off.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, 2)
	for _, s := range listed {
		if s.ID == web.ID {
			assert.Equal(t, []secret.Use{{Bot: "bob", ForWorkers: &onForWorkers}}, s.Uses)
		} else {
			assert.Empty(t, s.Uses)
		}
	}
	// What asks the gateway fails here.
	require.Error(t, off.TakeAllBack(t.Context(), "bob"))
}
