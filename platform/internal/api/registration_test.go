package api_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/grn"
	apigen "github.com/garamsh/garam/platform/api"
	"github.com/garamsh/garam/platform/internal/org"
	"github.com/garamsh/garam/platform/internal/policydecision"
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
	if _, err := m.Get(context.Background(), bot); err != nil {
		return registration.Mail{}, err
	}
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

func (m *memoryRegistrations) Replies(_ context.Context, person grn.GRN, _ time.Time, _ int) ([]registration.Mail, error) {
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

func slugOf(org, bot string) string { return bot[len("grn:"+org+"/iam/bot/"):] }

// TestRegistration_MailStaysInsideTheOrganizationAndItsPolicy holds the
// isolation of sending: a bot of another organization is not reached
// through this one's path, a person outside the organization or whom
// its policy denies iam:bot.read is refused, mail to a bot whose
// registration ended is not stored, and a person who does not own the
// mail cannot take or answer it.
func TestRegistration_MailStaysInsideTheOrganizationAndItsPolicy(t *testing.T) {
	f := newFixture(t)
	store := &memoryRegistrations{}
	f.server.WithRegistrations(store)
	owner := f.sessionCookieFor(t, "owner-sub", "Owner")
	acme := createOrg(t, f, owner, "acme")
	other := createOrg(t, f, owner, "other")
	allowed := map[grn.GRN]bool{userGRNOf("owner-sub"): true}
	f.answers(func(q policydecision.Question) (bool, error) {
		return allowed[q.Subject] && q.Action == org.ActionBotRead, nil
	})

	rec := f.do(t, "PUT", "/me/desktops/pc-1/organizations/"+acme+"/bots", desktopBotsBody, owner)
	require.Equal(t, http.StatusOK, rec.Code)
	bot := decodeBody[apigen.RegisteredBotList](t, rec).Bots[0].Grn
	botSlug := slugOf(acme, bot)

	assert.Equal(t, http.StatusNotFound,
		f.do(t, "POST", "/orgs/"+other+"/registered-bots/"+botSlug+"/mail", `{"body":"hi"}`, owner).Code,
		"a bot of acme is not mailed through another organization")
	assert.Empty(t, store.mail, "nothing was stored")

	outsider := f.sessionCookieFor(t, "outsider-sub", "Outsider")
	allowed[userGRNOf("outsider-sub")] = true
	assert.Equal(t, http.StatusForbidden,
		f.do(t, "POST", "/orgs/"+acme+"/registered-bots/"+botSlug+"/mail", `{"body":"hi"}`, outsider).Code,
		"a person outside the organization, whatever the policy says")

	allowed[userGRNOf("owner-sub")] = false
	assert.Equal(t, http.StatusForbidden,
		f.do(t, "POST", "/orgs/"+acme+"/registered-bots/"+botSlug+"/mail", `{"body":"hi"}`, owner).Code,
		"a member the policy denies iam:bot.read")
	assert.Empty(t, store.mail)
	allowed[userGRNOf("owner-sub")] = true

	rec = f.do(t, "POST", "/orgs/"+acme+"/registered-bots/"+botSlug+"/mail", `{"body":"hi"}`, owner)
	require.Equal(t, http.StatusCreated, rec.Code)
	id := decodeBody[apigen.BotMail](t, rec).Id
	stranger := f.sessionCookieFor(t, "stranger-sub", "Stranger")
	assert.Equal(t, http.StatusNotFound, f.do(t, "PUT", "/me/desktops/pc-1/mail/"+id+"/taken", "", stranger).Code,
		"a person who does not own the mail cannot take it")
	assert.Equal(t, http.StatusNotFound, f.do(t, "PUT", "/me/desktops/pc-2/mail/"+id+"/taken", "", owner).Code,
		"another desktop of the owner cannot take it")

	require.Equal(t, http.StatusNoContent, f.do(t, "DELETE", "/me/desktops/pc-1/organizations/"+acme+"/bots", "", owner).Code)
	assert.Equal(t, http.StatusNotFound,
		f.do(t, "POST", "/orgs/"+acme+"/registered-bots/"+botSlug+"/mail", `{"body":"again"}`, owner).Code,
		"mail to a bot whose registration ended is refused")
	assert.Len(t, store.mail, 1, "and not stored")
}

// TestRegistration_HoldsItsBounds holds what a request may carry: more
// bots than an organization holds from one desktop, an id twice, a NUL
// character, and mail past the length a message holds.
func TestRegistration_HoldsItsBounds(t *testing.T) {
	f := newFixture(t)
	f.server.WithRegistrations(&memoryRegistrations{})
	owner := f.sessionCookieFor(t, "owner-sub", "Owner")
	slug := createOrg(t, f, owner, "acme")
	f.permit(permission{userGRNOf("owner-sub"), org.ActionBotRead})
	path := "/me/desktops/pc-1/organizations/" + slug + "/bots"

	bots := `{"id":"r","name":"R","representative":true}`
	for i := 0; i < registration.MaxBots; i++ {
		bots += `,{"id":"b` + strconv.Itoa(i) + `","name":"B","representative":false}`
	}
	assert.Equal(t, http.StatusBadRequest, f.do(t, "PUT", path, `{"bots":[`+bots+`]}`, owner).Code, "51 bots")
	assert.Equal(t, http.StatusBadRequest, f.do(t, "PUT", path,
		`{"bots":[{"id":"r","name":"R","representative":true},{"id":"r","name":"R2","representative":false}]}`, owner).Code, "an id twice")
	assert.Equal(t, http.StatusBadRequest, f.do(t, "PUT", path,
		`{"bots":[{"id":"r","name":"R\u0000","representative":true}]}`, owner).Code, "a NUL character in a name")

	require.Equal(t, http.StatusOK, f.do(t, "PUT", path, desktopBotsBody, owner).Code)
	list := decodeBody[apigen.RegisteredBotList](t, f.do(t, "GET", "/orgs/"+slug+"/registered-bots", "", owner))
	mailPath := "/orgs/" + slug + "/registered-bots/" + slugOf(slug, list.Bots[0].Grn) + "/mail"
	assert.Equal(t, http.StatusBadRequest, f.do(t, "POST", mailPath,
		`{"body":"`+strings.Repeat("a", registration.MaxBody+1)+`"}`, owner).Code, "a body of 65537 characters")
	assert.Equal(t, http.StatusBadRequest, f.do(t, "POST", mailPath, `{"body":"a\u0000b"}`, owner).Code, "a NUL character in mail")
	assert.Equal(t, http.StatusCreated, f.do(t, "POST", mailPath,
		`{"body":"`+strings.Repeat("a", registration.MaxBody)+`"}`, owner).Code, "a body of 65536 characters")
}
