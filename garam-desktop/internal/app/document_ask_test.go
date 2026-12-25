package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/documentask"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// askWorld is one page, no registrations, an organization that allows,
// and the chats, which record what is sent.
type askWorld struct{ sent []string }

func (askWorld) Readable(context.Context, string) (page.Page, bool, error) {
	return page.Page{ID: "readme", Title: "Readme", Body: "Hi."}, true, nil
}

func (askWorld) Standing(context.Context, string) (string, registeredbot.State, bool, error) {
	return "", "", false, nil
}

func (askWorld) Active(context.Context, string) (registeredbot.Registration, bool, error) {
	return registeredbot.Registration{}, false, nil
}

func (w *askWorld) SendMessageWithFiles(
	_ context.Context, bot, body, _ string, files []message.Upload,
) (message.Message, error) {
	w.sent = append(w.sent, bot+" "+body+" "+files[0].Name)
	return message.Message{ID: "m"}, nil
}

func (askWorld) ExportOrgCoworkNode(context.Context, string, string, document.ExportFormat) (document.ExportFile, error) {
	return document.ExportFile{Name: "Plan.md", MediaType: "text/markdown", Content: "# Plan\n"}, nil
}

func (askWorld) CheckOrgCoworkBotRead(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func TestDocumentAskService_PassesTheAsksOn(t *testing.T) {
	w := &askWorld{}
	s := app.NewDocumentAskService(documentask.New(w, w, w, w, w))

	_, err := s.AskAboutPage(t.Context(), "loa", "readme", "Why?")
	require.NoError(t, err)
	_, err = s.AskAboutOrgPage(t.Context(), "acme", "loa", "plan", "How?")
	require.NoError(t, err)

	assert.Equal(t, []string{"loa Why? Readme.md", "loa How? Plan.md"}, w.sent)
}
