package registeredbot_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// kept is a Repository that holds registrations in memory.
type kept struct {
	registeredbot.Repository
	all map[string]registeredbot.Registration
}

func (k *kept) List(context.Context) ([]registeredbot.Registration, error) {
	var all []registeredbot.Registration
	for _, r := range k.all {
		all = append(all, r)
	}
	return all, nil
}

func (k *kept) Save(_ context.Context, r registeredbot.Registration) error {
	k.all[r.ID] = r
	return nil
}

// credentials notes the registrations whose credential went.
type credentials struct {
	registeredbot.Credentials
	deleted []string
}

func (c *credentials) Delete(_ context.Context, registration string) error {
	c.deleted = append(c.deleted, registration)
	return nil
}

// hub notes what the hub was told of the bots.
type hub struct {
	registeredbot.Hub
	untagged, removed, ended []string
}

func (h *hub) Untag(_ context.Context, organization, bot string) error {
	h.untagged = append(h.untagged, organization+"/"+bot)
	return nil
}

func (h *hub) Remove(_ context.Context, bot string) error {
	h.removed = append(h.removed, bot)
	return nil
}

func (h *hub) Ended(_ context.Context, organization, name string) {
	h.ended = append(h.ended, organization+"/"+name)
}

func TestLeave_EndsEveryRegistrationWithTheOrganizationThroughTheEndedPath(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	repository := &kept{all: map[string]registeredbot.Registration{
		"r1": {ID: "r1", Organization: "acme", Name: "Ada", State: registeredbot.StateActive, Bot: "b1", Credentialed: true},
		"r2": {ID: "r2", Organization: "acme", Name: "Waiting", State: registeredbot.StateRequested},
		"r3": {ID: "r3", Organization: "beta", Name: "Other", State: registeredbot.StateActive, Bot: "b3"},
		"r4": {ID: "r4", Organization: "acme", Name: "Done", State: registeredbot.StateEnded, Removed: true},
	}}
	creds, h := &credentials{}, &hub{}
	// The platform is nil: this PC has left the organization, which is
	// not asked.
	service := registeredbot.NewService(repository, nil, creds, h, nil, func() time.Time { return now })

	require.NoError(t, service.Leave(t.Context(), "acme"))

	ada := repository.all["r1"]
	assert.Equal(t, registeredbot.StateEnded, ada.State)
	assert.False(t, ada.Credentialed)
	assert.True(t, ada.Removed)
	assert.Equal(t, now, ada.EndedAt)
	assert.Equal(t, registeredbot.StateEnded, repository.all["r2"].State)
	assert.Equal(t, registeredbot.StateActive, repository.all["r3"].State, "another organization's registration stays")
	assert.Equal(t, []string{"acme/b1"}, h.untagged)
	assert.Equal(t, []string{"b1"}, h.removed)
	assert.ElementsMatch(t, []string{"acme/Ada", "acme/Waiting"}, h.ended, "the owner is told of each, and not again of the one that ended before")
	assert.ElementsMatch(t, []string{"r1", "r2"}, creds.deleted)
}
