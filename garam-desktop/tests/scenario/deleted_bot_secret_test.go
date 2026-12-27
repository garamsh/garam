package scenario_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// A grant goes by the bot's name, so one that outlived its bot would be
// a later bot's of the same name.
func TestDeletedBot_LeavesNoSecretGivenToItsName(t *testing.T) {
	for name, ends := range map[string]func(*testing.T, *story, string){
		"deleted by the owner": func(t *testing.T, s *story, bot string) {
			places := app.NewPlaceService(place.New(nil), nil, nil, nil, app.WithSecrets(s.hub.Secrets))
			deleted, err := places.DeleteAfterTask(t.Context(), bot, place.FolderRemoval{Permanent: true})
			require.NoError(t, err)
			require.True(t, deleted.Deleted)
		},
		"retired": func(t *testing.T, s *story, bot string) {
			require.NoError(t, s.hub.Participants.Retire(t.Context(), bot))
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := beginWith(t, func(p *app.HubParts) { p.Values = &keyring{values: map[string]secret.Value{}} })
			own, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "own"})
			require.NoError(t, err)
			key, err := s.hub.Secrets.Add(t.Context(), secret.NewSecret{Name: "Key", Value: "v4lue", Sites: []string{"example.com"}})
			require.NoError(t, err)
			require.NoError(t, s.hub.Secrets.Give(t.Context(), key.ID, own.ID))

			ends(t, s, own.ID)

			kept, err := s.hub.Secrets.List(t.Context())
			require.NoError(t, err)
			require.Len(t, kept, 1)
			assert.Empty(t, kept[0].Uses)
		})
	}
}
