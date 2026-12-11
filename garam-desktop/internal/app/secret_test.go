package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// secretsFailing is the owner's secrets where every step that can fail
// fails with err.
type secretsFailing struct {
	secret.Service
	err error
}

func (s secretsFailing) Add(_ context.Context, n secret.NewSecret) (secret.Secret, error) {
	if s.err != nil {
		return secret.Secret{}, s.err
	}
	return secret.Secret{ID: "key", Name: n.Name, Sites: n.Sites, Uses: []secret.Use{}}, nil
}

func (s secretsFailing) Change(_ context.Context, id string, c secret.Change) (secret.Secret, error) {
	if s.err != nil {
		return secret.Secret{}, s.err
	}
	return secret.Secret{ID: id, Name: c.Name, Sites: c.Sites, Uses: []secret.Use{}}, nil
}

func (s secretsFailing) Remove(context.Context, string) error { return s.err }

func TestSecretService_AnswersAKeyringsFailureTheOwnerActsOn(t *testing.T) {
	for _, tc := range []struct {
		err   error
		state app.SecretState
	}{
		{secret.ErrNoKeyring, app.SecretNoKeyring},
		{secret.ErrKeyringLocked, app.SecretKeyringLocked},
		{secret.ErrKeyring, app.SecretKeyringRefused},
		{nil, app.SecretDone},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			s := app.NewSecretService(secretsFailing{err: errorx.Wrap(tc.err, "keep the value of secret/key")})

			added, err := s.Add(t.Context(), secret.NewSecret{Name: "key", Value: "v"})
			require.NoError(t, err)
			changed, err := s.Change(t.Context(), "key", secret.Change{Name: "key"})
			require.NoError(t, err)
			removed, err := s.Remove(t.Context(), "key")
			require.NoError(t, err)

			for _, answer := range []app.SecretAnswer{added, changed, removed} {
				assert.Equal(t, tc.state, answer.State)
			}
			if tc.err == nil {
				assert.Equal(t, "key", added.Secret.ID)
				assert.Equal(t, "key", changed.Secret.ID)
			}
		})
	}
}

func TestSecretService_AnswersAnyOtherFailureAsAnError(t *testing.T) {
	s := app.NewSecretService(secretsFailing{err: secret.ErrSite})

	_, err := s.Add(t.Context(), secret.NewSecret{Name: "key", Value: "v", Sites: []string{"a/b"}})
	require.ErrorIs(t, err, secret.ErrSite)
	_, err = s.Remove(t.Context(), "key")
	require.ErrorIs(t, err, secret.ErrSite)
}
