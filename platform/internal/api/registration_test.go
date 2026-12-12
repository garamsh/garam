package api_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/grn"
	apigen "github.com/garamsh/garam/platform/api"
	"github.com/garamsh/garam/platform/internal/org"
	"github.com/garamsh/garam/platform/internal/registration"
)

// memoryRegistrations holds what the Postgres store holds, in the same
// terms, so the routes are held against the store's contract.
type memoryRegistrations struct {
	bots []registration.Bot
	mail []registration.Mail
	took map[string]bool
}

func (m *memoryRegistrations) Replace(_ context.Context, o, owner grn.GRN, desktop string, entries []registration.Entry) ([]registration.Bot, error) {
	var kept, out []registration.Bot
	for _, b := range m.bots {
		if b.Organization != o || b.Owner != owner || b.Desktop != desktop {
			kept = append(kept, b)
		}
	}
	for _, e := range entries {
		var held *registration.Bot
		for i := range m.bots {
			if b := &m.bots[i]; b.Organization == o && b.Owner == owner && b.Desktop == desktop && b.LocalID == e.LocalID {
				held = b
			}
		}
		b := registration.Bot{
			GRN: registration.NewBotGRN(o, "reg-"+strconv.Itoa(len(m.bots)+len(out)+1)), Organization: o, Owner: owner,
			OwnerName: "Owner", Desktop: desktop, LocalID: e.LocalID, RegisteredAt: time.Unix(0, 0).UTC(),
		}
		if held != nil {
			b = *held
		}
		b.Name, b.Kind = e.Name, e.Kind
		out = append(out, b)
	}
	m.bots = append(kept, out...)
	return out, nil
}

func (m *memoryRegistrations) End(_ context.Context, o, owner grn.GRN, desktop string) error {
	var kept []registration.Bot
	for _, b := range m.bots {
		if b.Organization != o || b.Owner != owner || b.Desktop != desktop {
			kept = append(kept, b)
		}
	}
	m.bots = kept
	return nil
}

func (m *memoryRegistrations) ListByOrg(_ context.Context, o grn.GRN) ([]registration.Bot, error) {
	var out []registration.Bot
	for _, b := range m.bots {
		if b.Organization == o {
			out = append(out, b)
		}
	}
	return out, nil
}

func (m *memoryRegistrations) Get(_ context.Context, g grn.GRN) (*registration.Bot, error) {
	for _, b := range m.bots {
		if b.GRN == g {
			return &b, nil
		}
	}
	return nil, registration.ErrBotNotFound
}

func (m *memoryRegistrations) Send(_ context.Context, bot, person grn.GRN, body string) (registration.Mail, error) {
	mail := registration.Mail{
		ID: "m" + strconv.Itoa(len(m.mail)+1), Bot: bot, Person: person, Direction: registration.DirectionIn,
		Body: body, CreatedAt: time.Unix(0, 0).UTC(),
	}
	m.mail = append(m.mail, mail)
	return mail, nil
}

func (m *memoryRegistrations) owns(owner grn.GRN, desktop string, bot grn.GRN) bool {
	for _, b := range m.bots {
		if b.GRN == bot && b.Owner == owner && b.Desktop == desktop {
			return true
		}
	}
	return false
}

func (m *memoryRegistrations) Waiting(_ context.Context, owner grn.GRN, desktop string, _ int) ([]registration.Mail, error) {
	var out []registration.Mail
	for _, x := range m.mail {
		if x.Direction == registration.DirectionIn && !m.took[x.ID] && m.owns(owner, desktop, x.Bot) {
			out = append(out, x)
		}
	}
	return out, nil
}

func (m *memoryRegistrations) Take(_ context.Context, owner grn.GRN, desktop, id string) error {
	for _, x := range m.mail {
		if x.ID == id && x.Direction == registration.DirectionIn && m.owns(owner, desktop, x.Bot) {
			if m.took == nil {
				m.took = map[string]bool{}
			}
			m.took[id] = true
			return nil
		}
	}
	return registration.ErrMailNotFound
}

func (m *memoryRegistrations) Reply(_ context.Context, owner grn.GRN, desktop, id, body string) (registration.Mail, error) {
	for _, x := range m.mail {
		if x.ID == id && x.Direction == registration.DirectionIn && m.owns(owner, desktop, x.Bot) {
			r := registration.Mail{
				ID: "m" + strconv.Itoa(len(m.mail)+1), Bot: x.Bot, Person: x.Person, Direction: registration.DirectionOut,
				Body: body, InReplyTo: id, CreatedAt: time.Unix(0, 0).UTC(),
			}
			m.mail = append(m.mail, r)
			return r, nil
		}
	}
	return registration.Mail{}, registration.ErrMailNotFound
}

func (m *memoryRegistrations) Replies(_ context.Context, person grn.GRN, _ int) ([]registration.Mail, error) {
	var out []registration.Mail
	for _, x := range m.mail {
		if x.Direction == registration.DirectionOut && x.Person == person {
			out = append(out, x)
		}
	}
	return out, nil
}

const desktopBotsBody = `{"bots":[{"id":"assistant","name":"Assistant","representative":true},{"id":"reviewer","name":"Reviewer","representative":false}]}`

// TestRegistration_AMemberMailsARegisteredBotAndItsDesktopAnswers holds
// #2501's three points at the routes: a member of the organization
// mails the representative and the mail waits for its owner's desktop,
// the desktop's reply reaches the sender, and ending the registration
// removes the bots from the organization.
func TestRegistration_AMemberMailsARegisteredBotAndItsDesktopAnswers(t *testing.T) {
	f := newFixture(t)
	store := &memoryRegistrations{}
	f.server.WithRegistrations(store)
	owner := f.sessionCookieFor(t, "owner-sub", "Owner")
	slug := createOrg(t, f, owner, "acme")
	f.permit(permission{userGRNOf("owner-sub"), org.ActionBotRead})
	og := grn.Org(slug)

	rec := f.do(t, "PUT", "/me/desktops/pc-1/organizations/"+slug+"/bots", desktopBotsBody, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	bots := decodeBody[apigen.RegisteredBotList](t, rec).Bots
	require.Len(t, bots, 2)
	assert.True(t, bots[0].Representative)
	assert.False(t, bots[1].Representative)
	assert.Equal(t, "Owner", bots[0].Owner.Name, "the organization sees whose bot it is")
	representative := bots[0].Grn
	botSlug := representative[len("grn:"+slug+"/iam/bot/"):]

	rec = f.do(t, "GET", "/orgs/"+slug+"/registered-bots", "", owner)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Len(t, decodeBody[apigen.RegisteredBotList](t, rec).Bots, 2)

	rec = f.do(t, "POST", "/orgs/"+slug+"/registered-bots/"+botSlug+"/mail", `{"body":"Please review #12"}`, owner)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	sent := decodeBody[apigen.BotMail](t, rec)
	assert.Equal(t, representative, sent.Bot)

	other := f.sessionCookieFor(t, "other-sub", "Other")
	rec = f.do(t, "GET", "/me/desktops/pc-1/mail", "", other)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, decodeBody[apigen.BotMailList](t, rec).Mail, "another person's desktop is not told")

	rec = f.do(t, "GET", "/me/desktops/pc-1/mail", "", owner)
	require.Equal(t, http.StatusOK, rec.Code)
	waiting := decodeBody[apigen.BotMailList](t, rec).Mail
	require.Len(t, waiting, 1)
	assert.Equal(t, "Please review #12", waiting[0].Body)

	assert.Equal(t, http.StatusNotFound, f.do(t, "POST", "/me/desktops/pc-1/mail/"+sent.Id+"/replies", `{"body":"x"}`, other).Code,
		"a person who does not hold the mail cannot answer it")
	rec = f.do(t, "POST", "/me/desktops/pc-1/mail/"+sent.Id+"/replies", `{"body":"On it"}`, owner)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusNoContent, f.do(t, "PUT", "/me/desktops/pc-1/mail/"+sent.Id+"/taken", "", owner).Code)
	rec = f.do(t, "GET", "/me/desktops/pc-1/mail", "", owner)
	assert.Empty(t, decodeBody[apigen.BotMailList](t, rec).Mail, "taken mail is not listed again")

	rec = f.do(t, "GET", "/me/bot-replies", "", owner)
	require.Equal(t, http.StatusOK, rec.Code)
	replies := decodeBody[apigen.BotMailList](t, rec).Mail
	require.Len(t, replies, 1)
	assert.Equal(t, "On it", replies[0].Body)
	assert.Equal(t, sent.Id, *replies[0].InReplyTo)

	rec = f.do(t, "PUT", "/me/desktops/pc-1/organizations/"+slug+"/bots",
		`{"bots":[{"id":"assistant","name":"Assistant","representative":true}]}`, owner)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Len(t, decodeBody[apigen.RegisteredBotList](t, rec).Bots, 1, "unregistering a bot removes it")
	assert.Equal(t, representative, decodeBody[apigen.RegisteredBotList](t, rec).Bots[0].Grn, "the bot kept keeps its GRN")

	assert.Equal(t, http.StatusNoContent, f.do(t, "DELETE", "/me/desktops/pc-1/organizations/"+slug+"/bots", "", owner).Code)
	assert.Empty(t, mustList(t, store, og), "leaving removes the desktop from the organization")
}

func mustList(t *testing.T, s registration.Store, o grn.GRN) []registration.Bot {
	t.Helper()
	bots, err := s.ListByOrg(context.Background(), o)
	require.NoError(t, err)
	return bots
}

// TestRegistration_RefusesWhatItShould holds the refusals: a set with
// no representative, a person outside the organization, mail to a bot
// of another organization or with no text, and a server with no store.
func TestRegistration_RefusesWhatItShould(t *testing.T) {
	f := newFixture(t)
	owner := f.sessionCookieFor(t, "owner-sub", "Owner")
	slug := createOrg(t, f, owner, "acme")
	path := "/me/desktops/pc-1/organizations/" + slug + "/bots"

	assert.Equal(t, http.StatusServiceUnavailable, f.do(t, "PUT", path, desktopBotsBody, owner).Code, "no store configured")

	f.server.WithRegistrations(&memoryRegistrations{})
	f.permit(permission{userGRNOf("owner-sub"), org.ActionBotRead})
	assert.Equal(t, http.StatusBadRequest, f.do(t, "PUT", path,
		`{"bots":[{"id":"a","name":"A","representative":false}]}`, owner).Code, "no representative")
	assert.Equal(t, http.StatusBadRequest, f.do(t, "PUT", path, `{"bots":[]}`, owner).Code, "leaving is DELETE")

	outsider := f.sessionCookieFor(t, "outsider-sub", "Outsider")
	assert.Equal(t, http.StatusForbidden, f.do(t, "PUT", path, desktopBotsBody, outsider).Code, "only a member registers")
	assert.Equal(t, http.StatusForbidden, f.do(t, "GET", "/orgs/"+slug+"/registered-bots", "", outsider).Code)

	require.Equal(t, http.StatusOK, f.do(t, "PUT", path, desktopBotsBody, owner).Code)
	assert.Equal(t, http.StatusNotFound, f.do(t, "POST", "/orgs/"+slug+"/registered-bots/reg-nope/mail", `{"body":"hi"}`, owner).Code)
	bots := decodeBody[apigen.RegisteredBotList](t, f.do(t, "GET", "/orgs/"+slug+"/registered-bots", "", owner)).Bots
	botSlug := bots[0].Grn[len("grn:"+slug+"/iam/bot/"):]
	assert.Equal(t, http.StatusBadRequest, f.do(t, "POST", "/orgs/"+slug+"/registered-bots/"+botSlug+"/mail", `{"body":"  "}`, owner).Code)
	assert.Equal(t, http.StatusNotFound, f.do(t, "PUT", "/me/desktops/pc-1/mail/none/taken", "", owner).Code)
}
