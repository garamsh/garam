package account_test

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/errorx"
)

// keptServer answers each request by its method and address, and keeps
// what was asked of it.
type keptServer struct {
	answers map[string]map[string]any
	status  int
	refusal map[string]any
	asked   []string
	// lost says that a request gets no answer.
	lost bool
}

func (s *keptServer) client(t *testing.T) *account.Client {
	t.Helper()
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.URL.RawQuery != "" {
			path += "?" + r.URL.RawQuery
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return answer(w, http.StatusBadRequest, nil)
		}
		s.asked = append(s.asked, r.Method+" "+path+string(body))
		if s.lost {
			panic(http.ErrAbortHandler)
		}
		if s.status != 0 {
			return answer(w, s.status, s.refusal)
		}
		if one, ok := s.answers[path]; ok {
			return answer(w, http.StatusOK, one)
		}
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return signedIn(t, f)
}

func TestEmailSpam_IsTheWholeFolder(t *testing.T) {
	at := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	s := &keptServer{answers: map[string]map[string]any{
		botEmailPath + "/threads?spam=true": {"nextPageToken": "next", "threads": []any{
			map[string]any{"id": "t1", "lastAt": at, "subject": "You won", "with": []any{map[string]any{"name": "Win", "address": "win@x.example"}}},
		}},
		botEmailPath + "/threads?spam=true&pageToken=next": {"threads": []any{map[string]any{"id": "t2", "lastAt": at}}},
	}}
	got, err := s.client(t).EmailSpam(t.Context(), "acme", "painter")
	require.NoError(t, err)
	assert.Equal(t, []account.EmailThreadLine{
		{ID: "t1", Subject: "You won", With: []account.Mailbox{{Name: "Win", Address: "win@x.example"}}, LastAt: at},
		{ID: "t2", With: []account.Mailbox{}, LastAt: at},
	}, got)
}

// Who may not read a bot's email is told nothing of it, and a server
// with no email has none.
func TestEmailSpam_IsNothingWhereThereIsNoneToRead(t *testing.T) {
	for name, s := range map[string]*keptServer{
		"not theirs to read": {status: http.StatusNotFound, refusal: map[string]any{"detail": "no", "reason": "not_found"}},
		"no such request":    {status: http.StatusNotFound},
		"no email":           {status: http.StatusNotImplemented},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := s.client(t).EmailSpam(t.Context(), "acme", "painter")
			require.NoError(t, err)
			assert.Empty(t, got)
		})
	}
	s := &keptServer{status: http.StatusServiceUnavailable, refusal: map[string]any{"detail": "later"}}
	_, err := s.client(t).EmailSpam(t.Context(), "acme", "painter")
	assert.Error(t, err)
}

func TestUnownedEmail_TellsWhoseIsLeft(t *testing.T) {
	s := &keptServer{answers: map[string]map[string]any{
		"/v1/orgs/acme/unowned-email": {"nextPageToken": "next", "bots": []any{map[string]any{
			"bot":       map[string]any{"grn": "grn:acme/iam/bot/painter", "name": "Painter"},
			"addresses": []any{map[string]any{"id": "a1", "address": "painter@agents.seum.kr"}}, "threads": 4,
		}}},
		"/v1/orgs/acme/unowned-email?pageToken=next": {"bots": []any{map[string]any{"bot": map[string]any{"grn": "grn:acme/iam/bot/old"}}}},
	}}
	got, err := s.client(t).UnownedEmail(t.Context(), "acme")
	require.NoError(t, err)
	four := 4
	assert.Equal(t, []account.UnownedEmail{
		{Bot: "painter", Name: "Painter", Addresses: []string{"painter@agents.seum.kr"}, Threads: &four},
		// How many there are is not said, which is not that there are none.
		{Bot: "old", Addresses: []string{}},
	}, got)
	got, err = (&keptServer{status: http.StatusNotFound}).client(t).UnownedEmail(t.Context(), "acme")
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestEmail_WhatIsDoneToItIsAskedOfGaramAndItsRefusalSaid(t *testing.T) {
	for want, do := range map[string]func(*account.Client) error{
		"POST " + botEmailPath + "/messages/e1/not-spam": func(c *account.Client) error {
			return c.EmailIsNoSpam(t.Context(), "acme", "painter", "e1")
		},
		"DELETE " + botEmailPath + "/threads/t1": func(c *account.Client) error {
			return c.DeleteEmailThread(t.Context(), "acme", "painter", "t1")
		},
		"POST /v1/orgs/acme/email-returns/removal{\"address\":\"kim@hanbit.kr\"}": func(c *account.Client) error {
			return c.WriteToReturned(t.Context(), "acme", "kim@hanbit.kr")
		},
		"PUT " + botEmailPath + "/responsible{\"responsible\":\"grn:root/iam/user/mina\"}": func(c *account.Client) error {
			return c.AnswerForEmail(t.Context(), "acme", "painter", "grn:root/iam/user/mina")
		},
		"DELETE " + botEmailPath: func(c *account.Client) error {
			return c.DeleteUnownedEmail(t.Context(), "acme", "painter")
		},
	} {
		t.Run(want, func(t *testing.T) {
			s := &keptServer{}
			c := s.client(t)
			require.NoError(t, do(c))
			assert.Equal(t, want, s.asked[len(s.asked)-1])

			s.status, s.refusal = http.StatusConflict, map[string]any{"detail": "no", "reason": "email.has_responsible"}
			code, _, _ := errorx.CodeOf(do(c))
			assert.Equal(t, "email.has_responsible", code)

			for name, lost := range map[string]*keptServer{
				"no answer": {lost: true}, "a proxy's answer": {status: http.StatusBadGateway},
			} {
				code, _, _ = errorx.CodeOf(do(lost.client(t)))
				assert.Equal(t, "email.answer_unknown", code, name)
			}
			forbidden := &keptServer{status: http.StatusForbidden, refusal: map[string]any{"detail": "no"}}
			code, _, _ = errorx.CodeOf(do(forbidden.client(t)))
			assert.Empty(t, code)
		})
	}
}
