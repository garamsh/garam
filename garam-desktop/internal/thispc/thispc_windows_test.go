package thispc

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnWindows_ThePCIsRead(t *testing.T) {
	memory, err := Memory(t.Context())
	require.NoError(t, err)
	t.Log(memory)
	assert.Greater(t, memory.Total, uint64(1<<30))
	assert.Positive(t, memory.Available)
	assert.LessOrEqual(t, memory.Available, memory.Total)

	addresses, err := Addresses(t.Context())
	require.NoError(t, err)
	t.Log(addresses)
	assert.True(t, slices.ContainsFunc(addresses, func(p netip.Prefix) bool { return p.Addr().IsLoopback() }))

	beside, err := besideRoutes()
	require.NoError(t, err)
	t.Log(beside)
	// Each interface of IPv6 has its link's network beside it.
	assert.True(t, slices.ContainsFunc(beside, func(p netip.Prefix) bool { return p.Addr().IsLinkLocalUnicast() }))
}
