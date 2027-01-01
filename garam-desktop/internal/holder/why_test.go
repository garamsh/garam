package holder

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/update"
)

func TestSay_LeavesForTheAppWhyAHolderEnded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "why")
	for want, err := range map[Why]error{
		WhyOtherKey:   fmt.Errorf("%w: %w", ErrOtherKey, ErrNoKey),
		WhyUnverified: fmt.Errorf("read: %w", update.ErrChanged),
		WhySpace:      update.ErrSpace,
		WhyAppTooOld:  update.ErrAppTooOld,
		WhyNotStarted: errors.Join(ErrNotStarted, errors.New("no")),
	} {
		require.NoError(t, Say(path, err))
		assert.Equal(t, want, Said(path))
	}
	// A holder that was told to end, and one beside another, say nothing.
	for _, err := range []error{nil, bridge.ErrRuns} {
		require.NoError(t, Say(path, ErrNotStarted))
		require.NoError(t, Say(path, err))
		assert.Equal(t, WhyNone, Said(path))
	}
	require.NoError(t, Unsay(path))
}
