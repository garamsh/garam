package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

func TestAttachments_DeliverPutsEachFileUnderTheMessagesDirectoryOfTheHome(t *testing.T) {
	memory, provider, name, _ := memoryOf(t)
	attachments := memory.(Attachments)
	files := []v1alpha1.MessageFile{
		{Name: "notes.txt", Type: "text/plain", Data: []byte("first")},
		{Name: "with space.bin", Data: []byte{0, 1, 2}},
	}

	put, err := attachments.Deliver(t.Context(), "ada", "task-1", files)
	require.NoError(t, err)
	assert.Equal(t, []hosting.MessageFile{
		{Name: "notes.txt", Type: "text/plain", Size: 5, Path: "/workspace/attachments/task-1/notes.txt"},
		{Name: "with space.bin", Size: 3, Path: "/workspace/attachments/task-1/with space.bin"},
	}, put)
	got, err := provider.ReadFile(t.Context(), name, "/workspace/attachments/task-1/notes.txt")
	require.NoError(t, err)
	assert.Equal(t, "first", string(got))

	// Delivered again, as a host that did not hear the answer asks, it replaces the files.
	files[0].Data = []byte("second")
	_, err = attachments.Deliver(t.Context(), "ada", "task-1", files)
	require.NoError(t, err)
	got, err = provider.ReadFile(t.Context(), name, "/workspace/attachments/task-1/notes.txt")
	require.NoError(t, err)
	assert.Equal(t, "second", string(got))
}

func TestAttachments_DeliverRefusesABotThePlaceDoesNotHold(t *testing.T) {
	memory, _, _, _ := memoryOf(t)
	_, err := memory.(Attachments).Deliver(t.Context(), "nobody", "task-1", []v1alpha1.MessageFile{{Name: "a", Data: []byte("a")}})
	assert.ErrorIs(t, err, ErrNotFound)
}
