package secret_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// An errand uses its bot's own copy of a model key, never one of its
// own: the gateway counts a limit by the copy and whose it is.
func TestFollowErrands_TellsTheGatewayWhoseErrandsBotsDo(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	errands := map[string][]string{}
	secrets, _ := withGateway(t, g, secret.WithErrands(func(context.Context) (map[string][]string, error) { return errands, nil }))
	key := claude(t, secrets, "ann")
	require.Empty(t, g.errands)

	errands["ann"] = []string{"errand-1"}
	require.NoError(t, secrets.FollowErrands(t.Context()))
	assert.Equal(t, errands, g.errands)
	require.Len(t, g.held, 1)
	assert.Contains(t, g.held, secret.GatewayName(key.ID, "ann"))
}

func TestFollowErrands_ChangesNothingWhereTheErrandsBotsAreNotKnown(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	var fails error
	secrets, _ := withGateway(t, g, secret.WithErrands(func(context.Context) (map[string][]string, error) {
		return map[string][]string{"ann": {"errand-1"}}, fails
	}))
	claude(t, secrets, "ann")
	fails = errors.New("the database is gone")
	require.ErrorIs(t, secrets.FollowErrands(t.Context()), fails)
	assert.Len(t, g.held, 1)
	assert.Equal(t, map[string][]string{"ann": {"errand-1"}}, g.errands)
}
