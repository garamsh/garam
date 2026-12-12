package message_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func (h *hub) chatWith(t *testing.T, files ...message.Upload) (message.Message, error) {
	t.Helper()
	return h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "look", Files: files,
	})
}

func TestSend_ChatCarriesFilesTheConversationListsAndTheCoreReturns(t *testing.T) {
	h := newHub(t)
	data := []byte("a,b\n1,2\n")
	sent, err := h.chatWith(t,
		message.Upload{Name: " report.csv ", Type: "text/csv", Data: data},
		message.Upload{Name: "blob", Data: []byte{0, 1, 2}})
	require.NoError(t, err)
	assert.Equal(t, []message.FileInfo{
		{Name: "report.csv", Type: "text/csv", Size: int64(len(data))},
		{Name: "blob", Type: message.DefaultFileType, Size: 3},
	}, sent.Files)

	chat, err := h.Conversation(t.Context(), participant.OwnerID, "mira")
	require.NoError(t, err)
	require.Len(t, chat, 1)
	assert.Equal(t, sent.Files, chat[0].Files)

	got, err := h.File(t.Context(), sent.ID, 0)
	require.NoError(t, err)
	assert.Equal(t, message.Upload{Name: "report.csv", Type: "text/csv", Data: data}, got)
	_, err = h.File(t.Context(), sent.ID, 2)
	assert.ErrorIs(t, err, message.ErrNoFile)
}

func TestSend_AMessageWithoutFilesListsNone(t *testing.T) {
	h := newHub(t)
	_, err := h.chatWith(t)
	require.NoError(t, err)
	chat, err := h.Conversation(t.Context(), participant.OwnerID, "mira")
	require.NoError(t, err)
	require.Len(t, chat, 1)
	assert.Empty(t, chat[0].Files)
}

func TestSend_RefusesFilesTheCoreCannotKeep(t *testing.T) {
	h := team(t)
	many := make([]message.Upload, message.MaxFiles+1)
	for i := range many {
		many[i] = message.Upload{Name: "f", Data: []byte("x")}
	}
	for name, files := range map[string][]message.Upload{
		"too many":      many,
		"no name":       {{Name: "  ", Data: []byte("x")}},
		"a path":        {{Name: "../etc/passwd", Data: []byte("x")}},
		"a newline":     {{Name: "a\nb.txt", Data: []byte("x")}},
		"a nul":         {{Name: "a\x00.txt", Data: []byte("x")}},
		"a long name":   {{Name: strings.Repeat("n", message.MaxFileName+1), Data: []byte("x")}},
		"a large file":  {{Name: "big", Data: make([]byte, message.MaxFileBytes+1)}},
		"a large total": {{Name: "a", Data: make([]byte, message.MaxFileBytes)}, {Name: "b", Data: make([]byte, message.MaxFileBytes)}, {Name: "c", Data: make([]byte, message.MaxFileBytes)}},
	} {
		_, err := h.chatWith(t, files...)
		assert.ErrorIs(t, err, message.ErrFiles, name)
	}
	chat, err := h.Conversation(t.Context(), participant.OwnerID, "mira")
	require.NoError(t, err)
	assert.Empty(t, chat)
}

func TestSend_OnlyTheOwnersChatCarriesFiles(t *testing.T) {
	h := team(t)
	file := message.Upload{Name: "a.txt", Data: []byte("x")}
	_, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindMail, Sender: participant.OwnerID, Recipient: "mira", Body: "hi", Files: []message.Upload{file},
	})
	assert.ErrorIs(t, err, message.ErrFiles)
	_, err = h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: "noor", Recipient: "mira", Body: "hi", Files: []message.Upload{file},
	})
	assert.ErrorIs(t, err, message.ErrFiles)
}

func TestSend_AFileOfTheLargestSizeIsKeptWhole(t *testing.T) {
	h := newHub(t)
	data := bytes.Repeat([]byte{7}, message.MaxFileBytes)
	sent, err := h.chatWith(t, message.Upload{Name: "max.bin", Data: data})
	require.NoError(t, err)
	got, err := h.File(t.Context(), sent.ID, 0)
	require.NoError(t, err)
	assert.Equal(t, data, got.Data)
}

func TestDeliver_GivesATaskTheFilesItsMessageCarriesInTheOrderTheyWereAttached(t *testing.T) {
	h := newHub(t)
	first := message.Upload{Name: "report.csv", Type: "text/csv", Data: []byte("a,b\n1,2\n")}
	second := message.Upload{Name: "blob", Type: message.DefaultFileType, Data: []byte{0, 1, 2}}
	sent, err := h.chatWith(t, first, second)
	require.NoError(t, err)

	h.deliver(t)

	got, ok := h.carried.Load(sent.ID)
	require.True(t, ok)
	assert.Equal(t, []message.Upload{first, second}, got)
}

func TestSend_CountsAFilesNameInBytesAsTheDaemonDoes(t *testing.T) {
	h := newHub(t)
	threeBytes := "あ"
	for name, ok := range map[string]bool{
		strings.Repeat("a", message.MaxFileName):            true,
		strings.Repeat("a", message.MaxFileName+1):          false,
		strings.Repeat(threeBytes, message.MaxFileName/3):   true,
		strings.Repeat(threeBytes, message.MaxFileName/3+1): false,
	} {
		_, err := h.chatWith(t, message.Upload{Name: name, Data: []byte("x")})
		if ok {
			assert.NoError(t, err, "%d bytes", len(name))
		} else {
			assert.ErrorIs(t, err, message.ErrFiles, "%d bytes in %d characters", len(name), len([]rune(name)))
		}
	}
}

func TestSend_RefusesFilesToADaemonThatTakesNoneAndKeepsNothing(t *testing.T) {
	h := newHub(t)
	h.old = true

	_, err := h.chatWith(t, message.Upload{Name: "a.txt", Data: []byte("x")})
	require.ErrorIs(t, err, message.ErrFilesUnsupported)
	assert.Contains(t, err.Error(), "update the daemon")
	entries, err := h.Conversation(t.Context(), participant.OwnerID, "mira")
	require.NoError(t, err)
	assert.Empty(t, entries, "nothing of the message was kept")

	_, err = h.chatWith(t)
	assert.NoError(t, err, "control: the same chat without files is sent")
}
