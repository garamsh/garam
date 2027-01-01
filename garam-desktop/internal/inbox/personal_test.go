package inbox_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/task"
)

// unlisted are records whose list of the pages moved does not read.
type unlisted struct {
	personaltask.Records
	asked bool
}

func (u *unlisted) Blob(name string) ([]byte, error) {
	if name == "tasks-moved" {
		u.asked = true
		return nil, errors.New("the disk does not answer")
	}
	return u.Records.Blob(name)
}

type nobody struct{}

func (nobody) Resolve(_ context.Context, id string) (participant.Participant, error) {
	return participant.Participant{ID: id, Name: id}, nil
}

func TestTasks_ListsTheOtherRowsWhereTheChangedPagesAreNotRead(t *testing.T) {
	vault, err := page.Open(t.Context(), t.TempDir(), &pagetest.Keyring{})
	require.NoError(t, err)
	records := &unlisted{Records: vault}
	at := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	store := personaltask.New(records, func() time.Time { return at })
	_, err = store.Create(t.Context(), personaltask.Task{
		ID: "t1", Title: "write the report",
		Status: task.StatusPlanned, Assignee: participant.OwnerID, RequestedBy: "bot",
		Comments: []personaltask.Comment{{ID: "c1", By: "bot", Body: "done", At: at}},
	})
	require.NoError(t, err)

	rows, unopened, err := inbox.Tasks{Store: store, People: nobody{}}.Rows(t.Context(), time.Time{})
	require.NoError(t, err)
	assert.True(t, records.asked)
	assert.Empty(t, unopened)
	require.Len(t, rows, 1)
	assert.Equal(t, "done", rows[0].Line)
}
