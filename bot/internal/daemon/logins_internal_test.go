package daemon

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// TestRefuseConnectorLoginOwner holds T-5's connector rule: the uid garam's connector runs as is
// refused as a login owner, and a host without that account refuses nothing (garam-bot#1464).
func TestRefuseConnectorLoginOwner(t *testing.T) {
	was := connectorUIDOf
	t.Cleanup(func() { connectorUIDOf = was })

	connectorUIDOf = func() (int, bool) { return 4242, true }
	assert.ErrorIs(t, RefuseConnectorLoginOwner([]int{1000, 4242}), ErrConnectorOwner)
	assert.NoError(t, RefuseConnectorLoginOwner([]int{1000}))

	connectorUIDOf = func() (int, bool) { return 0, false }
	assert.NoError(t, RefuseConnectorLoginOwner([]int{4242}))
}

// TestEndSessionLocked_LeavesASessionAReaderHoldsAsItWas holds that a session handed to a reader is
// never written to: the daemon ends a session from another goroutine while the HTTP handler encodes
// the one it was given, so each transition makes a new value.
func TestEndSessionLocked_LeavesASessionAReaderHoldsAsItWas(t *testing.T) {
	s := &service{opts: Options{Now: func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) }}, changes: map[changeKey]changeMark{}, wake: make(chan struct{}, 1)}
	expires := s.clock().Add(time.Minute)
	l := &login{}
	l.Harness = "claude-code"
	l.Session = &v1alpha1.LoginSession{ID: "s1", State: v1alpha1.SessionWaitingForCode, URL: "https://auth.example", UserCode: "ABCD-1234", ExpiresAt: &expires}
	held := l.Session

	s.endSessionLocked(l, v1alpha1.SessionExpired, "gone")

	assert.Equal(t, v1alpha1.SessionWaitingForCode, held.State)
	assert.Equal(t, "ABCD-1234", held.UserCode)
	assert.Equal(t, "https://auth.example", held.URL)
	require.NotNil(t, held.ExpiresAt)
	assert.Equal(t, v1alpha1.SessionExpired, l.Session.State)
	assert.Empty(t, l.Session.UserCode)
}
