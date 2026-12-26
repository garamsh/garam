package documentask_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/documentask"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// pages is the personal Cowork, by id.
type pages map[string]readable

// readable is a page and whether it is plain and live.
type readable struct {
	page  page.Page
	plain bool
}

func (p pages) Readable(_ context.Context, id string) (page.Page, bool, error) {
	h, ok := p[id]
	if !ok {
		return page.Page{}, false, errorx.New(errorx.KindNotFound, "no such page")
	}
	return h.page, h.plain, nil
}

// registrations is this PC's registrations, by bot; failing fails
// every lookup.
type registrations struct {
	held    map[string]registeredbot.Registration
	failing error
}

func (r registrations) Standing(_ context.Context, bot string) (string, registeredbot.State, bool, error) {
	if r.failing != nil {
		return "", "", false, r.failing
	}
	got, ok := r.held[bot]
	return got.Organization, got.State, ok, nil
}

func (r registrations) Active(_ context.Context, bot string) (registeredbot.Registration, bool, error) {
	got, ok := r.held[bot]
	return got, ok && got.State == registeredbot.StateActive, nil
}

// world records, in order, what the service asked of the organization
// and sent to the chats.
type world struct {
	calls   []string
	sent    []message.Upload
	allow   bool
	checkEr error
}

func (w *world) SendMessageWithFiles(
	_ context.Context, bot, body, _ string, files []message.Upload,
) (message.Message, error) {
	w.calls = append(w.calls, "send "+bot+" "+body)
	w.sent = append(w.sent, files...)
	return message.Message{ID: "m-1", Recipient: bot, Body: body}, nil
}

func (w *world) ExportOrgCoworkNode(_ context.Context, org, id string, format document.ExportFormat) (document.ExportFile, error) {
	w.calls = append(w.calls, "export "+org+" "+id+" "+string(format))
	return document.ExportFile{Name: "Plan.md", MediaType: "text/markdown; charset=utf-8", Content: "# Plan\n\nShip it.\n"}, nil
}

func (w *world) CheckOrgCoworkBotRead(_ context.Context, org, id, bot string) (bool, error) {
	w.calls = append(w.calls, "check "+org+" "+id+" bot="+bot)
	return w.allow, w.checkEr
}

var held = map[string]registeredbot.Registration{
	"rev":     {Organization: "acme", Slug: "rev-slug", State: registeredbot.StateActive},
	"waiting": {Organization: "acme", Slug: "waiting-slug", State: registeredbot.StateRequested},
	"theirs":  {Organization: "other", Slug: "theirs-slug", State: registeredbot.StateActive},
}

func personal() pages {
	return pages{
		"readme": {page: page.Page{ID: "readme", Title: "Readme", Body: "Hello."}, plain: true},
		"binned": {page: page.Page{ID: "binned", Title: "Old"}},
		"memory": {page: page.Page{ID: "memory", Title: "Note"}},
		"drawer": {page: page.Page{ID: "drawer", Title: "Plans"}},
		"large":  {page: page.Page{ID: "large", Title: "Large", Body: strings.Repeat("a", message.MaxFileBytes)}, plain: true},
	}
}

func TestAsk_HandsAPersonalPageToAPersonalBotAsAMarkdownFile(t *testing.T) {
	w := &world{}
	s := documentask.New(personal(), registrations{held: held}, w, w, w)

	m, err := s.Ask(t.Context(), "loa", "readme", "What does it say?")

	require.NoError(t, err)
	assert.Equal(t, "m-1", m.ID)
	assert.Equal(t, []string{"send loa What does it say?"}, w.calls, "the organization is asked nothing")
	require.Len(t, w.sent, 1)
	assert.Equal(t, "Readme.md", w.sent[0].Name)
	assert.Equal(t, "# Readme\n\nHello.\n", string(w.sent[0].Data))
}

func TestAsk_SendsNothingItMayNot(t *testing.T) {
	for name, c := range map[string]struct {
		bot, id, question string
		registrations     registrations
		want              error
	}{
		"a registered bot":    {"rev", "readme", "Why?", registrations{held: held}, documentask.ErrRegisteredBot},
		"a lookup that fails": {"loa", "readme", "Why?", registrations{failing: errors.New("store closed")}, nil},
		"the trash":           {"loa", "binned", "Why?", registrations{held: held}, documentask.ErrNotAPage},
		"a bot's memory":      {"loa", "memory", "Why?", registrations{held: held}, documentask.ErrNotAPage},
		"a drawer":            {"loa", "drawer", "Why?", registrations{held: held}, documentask.ErrNotAPage},
		"an empty question":   {"loa", "readme", "  ", registrations{held: held}, documentask.ErrEmptyQuestion},
		"a page over 10 MiB":  {"loa", "large", "Why?", registrations{held: held}, message.ErrFiles},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{}
			s := documentask.New(personal(), c.registrations, w, w, w)

			_, err := s.Ask(t.Context(), c.bot, c.id, c.question)

			require.Error(t, err)
			if c.want != nil {
				assert.ErrorIs(t, err, c.want)
			}
			assert.Empty(t, w.calls, "nothing is sent")
		})
	}
}

func TestAskOrg_ChecksWithTheOrganizationThenExportsThenSends(t *testing.T) {
	for name, c := range map[string]struct{ bot, check string }{
		"a bot registered with the organization, by its registration": {"rev", "check acme plan bot=rev-slug"},
		"a personal bot, acting for the person":                       {"loa", "check acme plan bot="},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{allow: true}
			s := documentask.New(personal(), registrations{held: held}, w, w, w)

			_, err := s.AskOrg(t.Context(), "acme", c.bot, "plan", "Summarize")

			require.NoError(t, err)
			assert.Equal(t, []string{c.check, "export acme plan markdown", "send " + c.bot + " Summarize"}, w.calls)
			require.Len(t, w.sent, 1)
			assert.Equal(t, "Plan.md", w.sent[0].Name)
			assert.Equal(t, "text/markdown; charset=utf-8", w.sent[0].Type)
		})
	}
}

func TestAskOrg_SendsNothingTheOrganizationDoesNotAllow(t *testing.T) {
	for name, c := range map[string]struct {
		bot      string
		w        *world
		want     error
		question string
	}{
		"a deny":                           {"rev", &world{allow: false}, documentask.ErrRefusedByOrganization, "Why?"},
		"an organization out of reach":     {"rev", &world{checkEr: errorx.New(errorx.KindUnavailable, "dial")}, documentask.ErrUnreachable, "Why?"},
		"a bot of another organization":    {"theirs", &world{allow: true}, documentask.ErrOtherOrganization, "Why?"},
		"a registration not yet active":    {"waiting", &world{allow: true}, documentask.ErrRegistrationNotActive, "Why?"},
		"an empty question":                {"loa", &world{allow: true}, documentask.ErrEmptyQuestion, ""},
		"a refusal the organization words": {"rev", &world{checkEr: errorx.New(errorx.KindNotFound, "no such node")}, nil, "Why?"},
	} {
		t.Run(name, func(t *testing.T) {
			s := documentask.New(personal(), registrations{held: held}, c.w, c.w, c.w)

			_, err := s.AskOrg(t.Context(), "acme", c.bot, "plan", c.question)

			require.Error(t, err)
			if c.want != nil {
				assert.ErrorIs(t, err, c.want)
			}
			for _, call := range c.w.calls {
				assert.True(t, strings.HasPrefix(call, "check "), "only the check is made: %s", call)
			}
			assert.Empty(t, c.w.sent, "nothing is sent")
		})
	}
}
