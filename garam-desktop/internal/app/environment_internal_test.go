package app

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// environmentSecrets answers Environment alone.
type environmentSecrets struct {
	secret.Service
	env map[string]secret.Value
	err error
}

func (s environmentSecrets) Environment(context.Context, string) (map[string]secret.Value, error) {
	return s.env, s.err
}

func TestBotEnvironment_EndsAMessageRefusedForAReservedVariable(t *testing.T) {
	env, err := botEnvironment(t.Context(), environmentSecrets{env: map[string]secret.Value{"API_KEY": "v"}}, "bob")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"API_KEY": "v"}, env)

	_, err = botEnvironment(t.Context(),
		environmentSecrets{err: fmt.Errorf("%w: LD_AUDIT", secret.ErrEnvRefused)}, "bob")
	require.ErrorIs(t, err, message.ErrRefused, "the message ends, not given again at each pass")
	assert.Contains(t, err.Error(), "LD_AUDIT")

	_, err = botEnvironment(t.Context(), environmentSecrets{err: errors.New("keyring locked")}, "bob")
	require.Error(t, err)
	assert.NotErrorIs(t, err, message.ErrRefused, "a keyring that does not answer is tried again")
}
