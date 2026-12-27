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

func (s secretsFailing) TakeBack(context.Context, string, string) error { return s.err }

func (s secretsFailing) GiveWhole(context.Context, string, string) error { return s.err }

// Taking a secret back needs no value, so it waits for no prompt.
func TestSecretService_TakeBackAsksForNoUnlockedKeyring(t *testing.T) {
	asked := 0
	s := app.WithKeyringAsk(app.NewSecretService(secretsFailing{}, nil), func(context.Context) error { asked++; return nil })

	require.NoError(t, s.TakeBack(t.Context(), "key", "ann"))
	assert.Zero(t, asked)
	require.NoError(t, s.Give(t.Context(), "key", "ann"))
	assert.Equal(t, 1, asked)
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
			s := app.NewSecretService(secretsFailing{err: errorx.Wrap(tc.err, "keep the value of secret/key")}, nil)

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
	s := app.NewSecretService(secretsFailing{err: secret.ErrSite}, nil)

	_, err := s.Add(t.Context(), secret.NewSecret{Name: "key", Value: "v", Sites: []string{"a/b"}})
	require.ErrorIs(t, err, secret.ErrSite)
	_, err = s.Remove(t.Context(), "key")
	require.ErrorIs(t, err, secret.ErrSite)
}

// secretsKeptAlone is the owner's secrets on a PC whose gateway refuses
// every change the keyring took.
type secretsKeptAlone struct{ secret.Service }

func (secretsKeptAlone) Add(_ context.Context, n secret.NewSecret) (secret.Secret, error) {
	return secret.Secret{ID: "key", Name: n.Name, Sites: n.Sites, Uses: []secret.Use{}}, errorx.Wrap(secret.ErrGateway, "mvmd refused")
}

func (secretsKeptAlone) Change(_ context.Context, id string, c secret.Change) (secret.Secret, error) {
	return secret.Secret{ID: id, Name: c.Name, Sites: c.Sites, Uses: []secret.Use{}}, errorx.Wrap(secret.ErrGateway, "mvmd refused")
}

func (secretsKeptAlone) Remove(context.Context, string) error {
	return errorx.Wrap(secret.ErrGateway, "mvmd did not answer")
}

func TestSecretService_AnswersTheSecretTheKeyringKeptWhereTheGatewayRefusedIt(t *testing.T) {
	s := app.NewSecretService(secretsKeptAlone{}, nil)

	added, err := s.Add(t.Context(), secret.NewSecret{Name: "key", Value: "v", Sites: []string{"api.example.com"}})
	require.NoError(t, err)
	changed, err := s.Change(t.Context(), "key", secret.Change{Name: "key", Sites: []string{"api.example.com"}})
	require.NoError(t, err)
	removed, err := s.Remove(t.Context(), "key")
	require.NoError(t, err)

	for _, answer := range []app.SecretAnswer{added, changed, removed} {
		assert.Equal(t, app.SecretGatewayRefused, answer.State)
	}
	require.NotNil(t, added.Secret)
	assert.Equal(t, "key", added.Secret.ID)
	require.NotNil(t, changed.Secret)
	assert.Equal(t, "key", changed.Secret.ID)
	assert.Nil(t, removed.Secret)
	assert.Contains(t, removed.Detail, "mvmd did not answer")
}
