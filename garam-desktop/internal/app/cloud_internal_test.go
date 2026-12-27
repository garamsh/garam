package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

type unreachableSecrets struct{ secret.Service }

func (unreachableSecrets) TakeAllBack(context.Context, string) error {
	return errors.New("the gateway keeps it")
}

type retired struct {
	participant.Service
	bots []string
}

func (r *retired) Retire(_ context.Context, id string) error {
	r.bots = append(r.bots, id)
	return nil
}

func TestCloudParticipants_ABotWhoseSecretsStayGivenIsNotRetired(t *testing.T) {
	bots := &retired{}
	participants := cloudParticipants{Service: bots, cloud: &lateCloud{secrets: unreachableSecrets{}}}

	err := participants.Retire(t.Context(), "mira")

	assert.ErrorContains(t, err, "the gateway keeps it")
	assert.Empty(t, bots.bots)
}
