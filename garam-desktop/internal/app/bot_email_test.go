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
	long := strings.Repeat("가", 100)
	for name, want := range map[string]string{
		"order.pdf":                  "order.pdf",
		"../../.profile":             "profile",
		`..\..\run.exe`:              "_.._run.exe",
		"C:run.exe":                  "C_run.exe",
		"invoice\u202efdp.exe":       "invoicefdp.exe",
		"bill\u3164\u115f\ufe0f.pdf": "bill.pdf",
		" a \t\u2028  b.pdf. . ":     "a b.pdf",
		long + ".pdf":                strings.Repeat("가", 65) + ".pdf",
		long + "." + long:            strings.Repeat("가", 66),
		"":                           "attachment",
		"/":                          "attachment",
		"..":                         "attachment",
		"\u200b":                     "attachment",
	} {
		offered = nil
		require.NoError(t, s.SaveAttachment(t.Context(), "acme", "painter", account.EmailFile{Email: "e1", Attachment: "f1", Name: name}))
		assert.Equal(t, []string{want}, offered, "%q", name)
	}
	kept, err := os.ReadFile(chosen)
	require.NoError(t, err)
	assert.Equal(t, "what came", string(kept))

	emails.read, chosen = nil, ""
	require.NoError(t, s.SaveAttachment(t.Context(), "acme", "painter", account.EmailFile{Email: "e1", Attachment: "f1", Name: "a"}))
	assert.Empty(t, emails.read, "nothing is read where no place was chosen")
}
