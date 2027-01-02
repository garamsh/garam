package scenario_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func TestHub_FinishesAtItsStartAChatDeletionThatWasCutOff(t *testing.T) {
	s := begin(t)
	ctx := t.Context()
	mira, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "Mira", SOUL: "You write."})
	require.NoError(t, err)
	s.chat(t, mira.ID, "one")
	// As an app that ended while it was deleting left it.
	_, err = messagesqlite.New(s.db).BeginDeletion(ctx, mira.ID, s.clock.Now())
	require.NoError(t, err)

	again, err := app.NewHub(ctx, s.db, "Ada", app.HubParts{
		Daemon: place.New(nil), Keyring: &keys{tokens: map[string]string{}}, Now: s.clock.Now, Sleep: place.ClockSleep,
		Account: signedIn{}, Automations: filepath.Join(t.TempDir(), "automations"),
	})
	require.NoError(t, err)

	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		said, err := again.Messages.Conversation(ctx, participant.OwnerID, mira.ID)
		assert.NoError(c, err)
		assert.Empty(c, said)
		left, err := messagesqlite.New(s.db).Deletions(ctx)
		assert.NoError(c, err)
		assert.Empty(c, left)
	}, 10*time.Second, 50*time.Millisecond)
}
