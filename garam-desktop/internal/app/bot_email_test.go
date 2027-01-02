package app_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
)

// attached answers every attachment with the same words, and keeps which
// were read.
type attached struct {
	app.BotEmails

	read []account.EmailFile
}

func (a *attached) EmailAttachment(_ context.Context, _, _ string, file account.EmailFile) (io.ReadCloser, error) {
	a.read = append(a.read, file)
	return io.NopCloser(strings.NewReader("what came")), nil
}

func TestBotEmailService_SavesAnAttachmentWhereThePersonChooses(t *testing.T) {
	emails, folder := &attached{}, t.TempDir()
	var offered []string
	chosen := filepath.Join(folder, "kept.pdf")
	s := app.NewBotEmailService(emails, func(name string) (string, error) {
		offered = append(offered, name)
		return chosen, nil
	})
	for _, name := range []string{"order.pdf", "../../.profile", "invoice\u202efdp.exe", "", "/"} {
		require.NoError(t, s.SaveAttachment(t.Context(), "acme", "painter", account.EmailFile{Email: "e1", Attachment: "f1", Name: name}))
	}
	assert.Equal(t, []string{"order.pdf", ".profile", "invoicefdp.exe", "attachment", "attachment"}, offered)
	kept, err := os.ReadFile(chosen)
	require.NoError(t, err)
	assert.Equal(t, "what came", string(kept))

	emails.read, chosen = nil, ""
	require.NoError(t, s.SaveAttachment(t.Context(), "acme", "painter", account.EmailFile{Email: "e1", Attachment: "f1", Name: "a"}))
	assert.Empty(t, emails.read, "nothing is read where no place was chosen")
}
