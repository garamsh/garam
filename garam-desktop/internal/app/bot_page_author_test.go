package app_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// declaredBots keeps the name each Bot was declared under, which the
// daemon calls the Bot's tools as.
type declaredBots struct {
	noBots
	names []string
}

func (b *declaredBots) Declare(_ context.Context, d participant.Declaration) error {
	b.names = append(b.names, d.Name)
	return nil
}

// The panel beside a chat lists a page as the bot's where its author is
// the id the chat names the bot by.
func TestCoworkService_APageABotMadeNamesTheIDItsChatDoes(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	daemon := &declaredBots{}
	people := participant.NewService(participantsqlite.New(db), daemon)
	require.NoError(t, people.EnsureOwner(t.Context(), "Ada"))
	bot, err := people.CreateBot(t.Context(), participant.NewBot{Name: "Mira Lee"})
	require.NoError(t, err)
	require.Equal(t, []string{bot.ID}, daemon.names)

	pages, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	tools := bottool.NewService(&post{}, people, nil, nil,
		bottool.Coworks{Personal: bottool.PersonalCowork{Nodes: pages}}, nil, nil,
		func(context.Context, string) (bool, error) { return false, nil })
	answer := tools.Call(t.Context(), bottool.Call{
		Bot: daemon.names[0], Name: bottool.CreatePage,
		Arguments: json.RawMessage(`{"name":"Plan","body":"Ship it."}`),
	})
	require.False(t, answer.Failed, answer.Text)
	var made struct{ ID string }
	require.NoError(t, json.Unmarshal([]byte(answer.Text), &made))

	pins := disk.OpenPins(disk.PinsPath(filepath.Join(t.TempDir(), "pins.db")))
	read, err := app.NewCoworkService(pages, pins, func(string, any) {}).CoworkNode(t.Context(), made.ID)

	require.NoError(t, err)
	assert.Equal(t, bot.ID, read.Author)
}
