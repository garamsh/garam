package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

type listedRegistrations struct {
	registeredbot.Service
	all []registeredbot.Registration
}

func (l listedRegistrations) List(context.Context) ([]registeredbot.Registration, error) {
	return l.all, nil
}

type deletingRing struct {
	secret.Keyring
	deleted []string
	fail    string
}

func (d *deletingRing) Delete(_ context.Context, ref string) error {
	if ref == d.fail {
		return errors.New("the keyring is locked")
	}
	d.deleted = append(d.deleted, ref)
	return nil
}

func TestForgetLegacyCredentials_DeletesWhatAnEarlierReleaseKeptForEachRegistration(t *testing.T) {
	registered := listedRegistrations{all: []registeredbot.Registration{{ID: "r1"}, {ID: "r2"}}}
	ring := &deletingRing{}

	require.NoError(t, forgetLegacyCredentials(t.Context(), registered, ring))
	assert.Equal(t, []string{"registered-bot/r1", "registered-bot/r2"}, ring.deleted)
}

func TestForgetLegacyCredentials_GoesOnPastAFailureAndAnswersItForTheNextStart(t *testing.T) {
	registered := listedRegistrations{all: []registeredbot.Registration{{ID: "r1"}, {ID: "r2"}}}
	ring := &deletingRing{fail: "registered-bot/r1"}

	require.Error(t, forgetLegacyCredentials(t.Context(), registered, ring))
	assert.Equal(t, []string{"registered-bot/r2"}, ring.deleted)
}

func TestForgetLegacyCredentials_HasNothingToDeleteWithoutAKeyring(t *testing.T) {
	require.NoError(t, forgetLegacyCredentials(t.Context(), listedRegistrations{}, nil))
}
