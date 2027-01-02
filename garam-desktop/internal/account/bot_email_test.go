package account_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/errorx"
)

const botEmailPath = "/v1/orgs/acme/bots/painter/email"

// emailServer answers the email of acme's bot painter: what it reads, and
// the status and the body of the answer to a change, which it keeps.
type emailServer struct {
	read    map[string]any
	status  int
	answer  map[string]any
	changed map[string]any
}

func (s *emailServer) client(t *testing.T) *account.Client {
	t.Helper()
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		switch r.Method + " " + path {
		case "GET " + botEmailPath:
			if s.read == nil {
				return answer(w, s.status, s.answer)
			}
			return answer(w, http.StatusOK, s.read)
		case "PUT " + botEmailPath:
			if json.NewDecoder(r.Body).Decode(&s.changed) != nil {
				return answer(w, http.StatusBadRequest, nil)
			}
			return answer(w, s.status, s.answer)
		case "POST /v1/orgs/acme/email-domain-requests":
			if s.status == http.StatusNoContent {
				w.WriteHeader(s.status)
				return true
			}
			return answer(w, s.status, s.answer)
		}
		return false
	}
	return signedIn(t, f)
}

func TestBotEmail_ReadsWhatThePersonMaySee(t *testing.T) {
	s := &emailServer{}
	c := s.client(t)
	me, err := c.Who(t.Context())
	require.NoError(t, err)
	for name, one := range map[string]struct {
		read map[string]any
		want account.BotEmail
	}{
		"all of it": {
			map[string]any{
				"on": true, "available": true, "value": "allow", "mayRead": true, "mayConfigure": true, "version": 3, "sendingStopped": true,
				"addresses": []any{
					map[string]any{"id": "a1", "address": "painter@agents.seum.kr", "kind": "own"},
					map[string]any{"id": "a2", "address": "x9f@agents.seum.kr", "kind": "forwarding"},
					map[string]any{"id": "a3", "address": "support@seum.kr", "kind": "forwarded", "confirmed": true},
				},
				"responsible": map[string]any{"grn": me.ID, "name": "sam"},
				"readers":     []any{map[string]any{"grn": "grn:acme/iam/group/sales", "name": "Sales"}},
				"domains": []any{
					map[string]any{"id": "d1", "name": "agents.seum.kr", "state": "connected"},
					map[string]any{"id": "d2", "name": "old.seum.kr", "state": "stopped"},
				},
			},
			account.BotEmail{
				Known: true, On: true, Available: true, Value: account.EmailSendAllow, MayConfigure: true, Version: 3, SendingStopped: true,
				Addresses:   []string{"painter@agents.seum.kr", "support@seum.kr"},
				Responsible: &account.EmailParty{GRN: me.ID, Name: "sam", You: true},
				Readers:     []account.EmailParty{{GRN: "grn:acme/iam/group/sales", Name: "Sales"}},
				Domains:     []account.EmailDomain{{ID: "d1", Name: "agents.seum.kr"}},
			},
		},
		"a member with no part in it": {
			map[string]any{"on": true, "responsible": map[string]any{"grn": "grn:root/iam/user/mina"}},
			account.BotEmail{
				Known: true, On: true, Addresses: []string{}, Readers: []account.EmailParty{}, Domains: []account.EmailDomain{},
				Responsible: &account.EmailParty{GRN: "grn:root/iam/user/mina"},
			},
		},
		"a value of a later garam": {
			map[string]any{"on": true, "value": "ask_twice"},
			account.BotEmail{
				Known: true, On: true, Value: account.EmailSendAsk,
				Addresses: []string{}, Readers: []account.EmailParty{}, Domains: []account.EmailDomain{},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			s.read = one.read
			got, err := c.BotEmail(t.Context(), "acme", "painter")
			require.NoError(t, err)
			assert.Equal(t, one.want, got)
		})
	}
}

// A server that does not know a bot's email, or runs none, is no failure;
// any other refusal is.
func TestBotEmail_TellsAServerWithoutEmailFromARefusal(t *testing.T) {
	for name, one := range map[string]struct {
		status int
		answer map[string]any
		known  bool
	}{
		"no such route":       {http.StatusNotFound, nil, false},
		"not implemented":     {http.StatusNotImplemented, nil, false},
		"runs no email":       {http.StatusConflict, map[string]any{"detail": "no email here", "reason": "email_unconfigured"}, false},
		"no bot to this one":  {http.StatusNotFound, map[string]any{"detail": "no such bot"}, true},
		"the server is down":  {http.StatusServiceUnavailable, map[string]any{"detail": "down"}, true},
		"another refusal 409": {http.StatusConflict, map[string]any{"detail": "no", "reason": "email.off"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			s := &emailServer{status: one.status, answer: one.answer}
			c := s.client(t)
			got, err := c.BotEmail(t.Context(), "acme", "painter")
			assert.Equal(t, one.known, err != nil)
			assert.False(t, got.Known)
			asked, err := c.AskForEmailDomain(t.Context(), "acme")
			assert.Equal(t, one.known, err != nil)
			assert.False(t, asked)
		})
	}
	asked, err := (&emailServer{status: http.StatusNoContent}).client(t).AskForEmailDomain(t.Context(), "acme")
	require.NoError(t, err)
	assert.True(t, asked)
}

func TestSetBotEmail_SendsTheWholeOfTheSettings(t *testing.T) {
	s := &emailServer{status: http.StatusOK, answer: map[string]any{"on": true, "value": "ask", "version": 4}}
	c := s.client(t)

	got, err := c.SetBotEmail(t.Context(), "acme", "painter", account.BotEmailChange{
		On: true, Value: "ask", Version: 3, Name: "painter", Domain: "d1", Readers: []string{},
	})
	require.NoError(t, err)
	assert.Equal(t, 4, got.Version)
	assert.Equal(t, map[string]any{
		"on": true, "value": "ask", "version": float64(3), "readers": []any{},
		"address": map[string]any{"name": "painter", "domain": "d1"},
	}, s.changed)

	s.changed = nil
	_, err = c.SetBotEmail(t.Context(), "acme", "painter", account.BotEmailChange{Value: "allow", Version: 4, Readers: []string{"grn:acme/iam/group/sales"}})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"on": false, "value": "allow", "version": float64(4), "readers": []any{"grn:acme/iam/group/sales"}}, s.changed,
		"a bot that keeps its address names none")
}

// Why a change was refused reaches the page as the code it words.
func TestSetBotEmail_SaysWhyItWasRefused(t *testing.T) {
	s := &emailServer{status: http.StatusConflict, answer: map[string]any{"detail": "the name was given", "reason": "email.address_used"}}
	_, err := s.client(t).SetBotEmail(t.Context(), "acme", "painter", account.BotEmailChange{On: true, Value: "allow"})
	code, _, ok := errorx.CodeOf(err)
	assert.True(t, ok)
	assert.Equal(t, "email.address_used", code)
	assert.Equal(t, errorx.KindFailedPrecondition, errorx.KindOf(err))
}

func TestEmailReaders_ListsActiveMembersAndTeams(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		member := func(grn, name string) map[string]any {
			return map[string]any{"userGrn": grn, "nickname": name, "role": "member", "since": "2027-01-01T00:00:00Z"}
		}
		group := func(grn, name string) map[string]any {
			return map[string]any{"grn": grn, "orgGrn": "grn:garam/org/acme", "name": name, "parent": nil, "path": []any{}, "grants": []any{}, "memberCount": 1}
		}
		switch r.Method + " " + path {
		case "GET /v1/orgs/acme/members":
			left := member("grn:root/iam/user/jun", "jun")
			left["suspendedAt"] = "2027-01-01T00:00:00Z"
			return answer(w, http.StatusOK, []any{member("grn:root/iam/user/mina", "mina"), left})
		case "GET /v1/orgs/acme/groups":
			if r.URL.Query().Get("pageToken") == "" {
				return answer(w, http.StatusOK, map[string]any{"groups": []any{group("grn:acme/iam/group/sales", "Sales")}, "nextPageToken": "2"})
			}
			return answer(w, http.StatusOK, map[string]any{"groups": []any{group("grn:acme/iam/group/dev", "Dev")}})
		}
		return false
	}
	got, err := signedIn(t, f).EmailReaders(t.Context(), "acme")
	require.NoError(t, err)
	since := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, []account.EmailParty{
		{GRN: "grn:root/iam/user/mina", Name: "mina", Since: &since},
		{GRN: "grn:acme/iam/group/sales", Name: "Sales"},
		{GRN: "grn:acme/iam/group/dev", Name: "Dev"},
	}, got)
}
