package holder

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	// A holder that was told to end says nothing, and one beside another
	// leaves what that one said.
	require.NoError(t, Say(path, ErrNotStarted))
	require.NoError(t, Say(path, nil))
	assert.Equal(t, WhyNone, Said(path))
	require.NoError(t, Say(path, ErrOtherKey))
	require.NoError(t, Say(path, bridge.ErrRuns))
	assert.Equal(t, WhyOtherKey, Said(path))
	require.NoError(t, Unsay(path))
}

// The app shows what it reads, so it reads the reasons and nothing else.
func TestSaid_ReadsOnlyTheReasons(t *testing.T) {
	path := filepath.Join(t.TempDir(), "why")
	for _, content := range []string{"<b>call this number</b>", strings.Repeat("otherKey ", 100)} {
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		assert.Equal(t, WhyNotStarted, Said(path))
	}
}

// macOS starts a login item again that did not end well.
func TestTold_IsOfWhatTheAppLearnsElsewhere(t *testing.T) {
	assert.True(t, Told(bridge.ErrRuns))
	assert.True(t, Told(ErrNotStarted))
	assert.True(t, Told(ErrOtherKey))
	assert.False(t, Told(nil))
}
