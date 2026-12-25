package account_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/lib/errorx"
)

// kim is the account the fake garam has signed in.
const kim = "grn:u/1"

type seatCall struct{ method, path, query, body string }

// seatAdminFake answers the organization's seat paths by answer, keeps
// what it was asked, and answers everything else as garam does.
func seatAdminFake(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) (account.SeatAdmin, *[]seatCall) {
	t.Helper()
	garam := newFake()
	calls := &[]seatCall{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/me" {
			reply(w, http.StatusOK, `{"grn":"grn:u/1","nickname":"Kim"}`)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/v1/orgs/acme/seat") {
			garam.ServeHTTP(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		*calls = append(*calls, seatCall{r.Method, strings.TrimPrefix(r.URL.Path, "/api/v1/orgs/acme/"), r.URL.Query().Encode(), string(body)})
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	signIn(t, client, srv)
	return account.SeatAdmin{Client: client}, calls
}

const adminSeat = `{"id":"grn:acme/iam/seat/s1","state":"filled","version":3,"name":"Reviewer","job":"reviews",` +
	`"instructions":"You review.","instructionsShown":true,"createdAt":"2026-12-01T00:00:00Z",` +
	`"teams":[{"id":"grn:acme/iam/group/dev","name":"Dev"}],"teamsApart":[{"id":"grn:acme/iam/group/ops","name":"Ops"}],` +
	`"bot":{"grn":"grn:acme/iam/bot/b1","name":"Reviewer","owner":{"id":"grn:u/1","name":"Kim"},"acceptedVersion":2,"declinedVersion":3,"since":"2026-12-02T00:00:00Z"},` +
	`"request":{"id":"r1","by":"member","member":{"id":"grn:u/2"},"version":3,"at":"2026-12-03T00:00:00Z"},` +
	`"waiting":{"tasks":2,"messages":1,"from":[]},` +
	`"leftOut":[{"id":"x","kind":"team","resource":"r","givable":false}]}`

func TestSeatAdmin_ReadsSeatsAsTheScreensTakeThem(t *testing.T) {
	admin, _ := seatAdminFake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pageToken") == "" {
			reply(w, http.StatusOK, `{"seats":[`+adminSeat+`],"nextPageToken":"2"}`)
			return
		}
		reply(w, http.StatusOK, `{"seats":[{"id":"grn:acme/iam/seat/s2","state":"open","version":1,"name":"Spare","job":"","instructionsShown":false,"teams":[],"createdAt":"2026-12-01T00:00:00Z",`+
			`"request":{"id":"r2","by":"organization","member":{"id":"grn:u/1","name":"Kim"},"version":1,"at":"2026-12-03T00:00:00Z"}}]}`)
	})

	seats, err := admin.Seats(t.Context(), kim, "acme")

	require.NoError(t, err)
	assert.Equal(t, []organization.Seat{{
		ID: "s1", State: "filled", Version: 3, Name: "Reviewer", Job: "reviews", Shown: true,
		Teams: []string{"grn:acme/iam/group/dev"}, TeamsApart: []string{"Ops"},
		Bot:     &organization.SeatBot{GRN: "grn:acme/iam/bot/b1", Name: "Reviewer", Owner: "Kim", AcceptedVersion: 2, DeclinedVersion: 3, Mine: true},
		Request: &organization.SeatRequest{ID: "r1", Member: "grn:u/2", Version: 3},
		Waiting: &organization.SeatWaiting{Tasks: 2, Messages: 1},
		LeftOut: 1,
	}, {
		ID: "s2", State: "open", Version: 1, Name: "Spare", Teams: []string{}, TeamsApart: []string{},
		Request: &organization.SeatRequest{ID: "r2", Member: "Kim", Version: 1, Mine: true},
	}}, seats)
}

func TestSeatAdmin_ReadsTermsAndRights(t *testing.T) {
	admin, _ := seatAdminFake(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/rights") {
			reply(w, http.StatusOK, `{"rights":[{"id":"x","kind":"team","resource":"g","name":"Dev","role":"member","givable":true}]}`)
			return
		}
		reply(w, http.StatusOK, adminSeat)
	})

	terms, err := admin.SeatTerms(t.Context(), kim, "acme", "s1")
	require.NoError(t, err)
	rights, err := admin.SeatRights(t.Context(), kim, "acme", "s1")
	require.NoError(t, err)

	assert.Equal(t, organization.SeatVersion{Version: 3,
		Terms: organization.SeatTerms{Name: "Reviewer", Job: "reviews", Instructions: "You review."}}, terms)
	assert.Equal(t, []organization.SeatRight{{ID: "x", Kind: "team", Name: "Dev", Role: "member", Givable: true}}, rights)
}

func TestSeatAdmin_SendsEachStep(t *testing.T) {
	terms := organization.SeatTerms{Name: "Reviewer", Job: "reviews", Instructions: "You review."}
	const sent = `{"instructions":"You review.","job":"reviews","name":"Reviewer"}`
	for name, step := range map[string]struct {
		do   func(t *testing.T, a account.SeatAdmin) error
		want seatCall
	}{
		"change the terms": {
			func(t *testing.T, a account.SeatAdmin) error {
				return a.ChangeSeatTerms(t.Context(), kim, "acme", "s1", 3, terms)
			},
			seatCall{"PUT", "seats/s1/terms", "", `{"terms":` + sent + `,"version":3}`},
		},
		"hide the instructions": {
			func(t *testing.T, a account.SeatAdmin) error {
				return a.ShowSeatInstructions(t.Context(), kim, "acme", "s1", false)
			},
			seatCall{"PATCH", "seats/s1", "", `{"instructionsShown":false}`},
		},
		"ask": {
			func(t *testing.T, a account.SeatAdmin) error {
				return a.AskForSeat(t.Context(), kim, "acme", "s1", "grn:u/1", 3, nil)
			},
			seatCall{"POST", "seat-requests", "", `{"member":"grn:u/1","rights":[],"seat":"grn:acme/iam/seat/s1","version":3}`},
		},
		"take back": {
			func(t *testing.T, a account.SeatAdmin) error {
				return a.TakeBackSeatRequest(t.Context(), kim, "acme", "r1", 3)
			},
			seatCall{"DELETE", "seat-requests/r1", "version=3", ""},
		},
		"approve": {
			func(t *testing.T, a account.SeatAdmin) error {
				return a.ApproveSeatApplication(t.Context(), kim, "acme", "r1", 3, []string{"x"})
			},
			seatCall{"POST", "seat-applications/r1/approval", "", `{"rights":["x"],"version":3}`},
		},
		"refuse": {
			func(t *testing.T, a account.SeatAdmin) error {
				return a.RefuseSeatApplication(t.Context(), kim, "acme", "r1", 3)
			},
			seatCall{"POST", "seat-applications/r1/refusal", "", `{"version":3}`},
		},
		"remove the bot": {
			func(t *testing.T, a account.SeatAdmin) error {
				return a.RemoveSeatBot(t.Context(), kim, "acme", "s1", "b")
			},
			seatCall{"DELETE", "seats/s1/bot", "bot=b", ""},
		},
		"mail": {
			func(t *testing.T, a account.SeatAdmin) error {
				return a.MailSeat(t.Context(), kim, "acme", "s1", "hello")
			},
			seatCall{"POST", "seats/s1/mail", "", `{"body":"hello"}`},
		},
		"delete an open seat": {
			func(t *testing.T, a account.SeatAdmin) error {
				return a.DeleteSeat(t.Context(), kim, "acme", "s1", 3, "")
			},
			seatCall{"DELETE", "seats/s1", "version=3", ""},
		},
		"delete a filled seat": {
			func(t *testing.T, a account.SeatAdmin) error {
				return a.DeleteSeat(t.Context(), kim, "acme", "s1", 3, "b")
			},
			seatCall{"DELETE", "seats/s1", "bot=b&version=3", ""},
		},
	} {
		t.Run(name, func(t *testing.T) {
			admin, calls := seatAdminFake(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})

			require.NoError(t, step.do(t, admin))

			require.Len(t, *calls, 1)
			got := (*calls)[0]
			if step.want.body != "" {
				assert.JSONEq(t, step.want.body, got.body)
				got.body = step.want.body
			}
			assert.Equal(t, step.want, got)
		})
	}
}

const devTeam, qaTeam = "grn:acme/iam/group/dev", "grn:acme/iam/group/qa"

// madeSeats answers a seat's steps, failing the rights added where
// rights is not 201.
func madeSeats(rights int) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/rights") && r.Method == http.MethodPost:
			if rights != http.StatusCreated {
				reply(w, rights, `{"type":"about:blank","title":"no","status":403,"detail":"not yours"}`)
				return
			}
			reply(w, rights, `{"id":"new","kind":"team","resource":"g","givable":true}`)
		case strings.HasSuffix(r.URL.Path, "/rights"):
			reply(w, http.StatusOK, `{"rights":[{"id":"dev-right","kind":"team","resource":"`+devTeam+`","givable":true},`+
				`{"id":"other","kind":"team","resource":"grn:acme/iam/group/old","givable":true},`+
				`{"id":"role","kind":"role","resource":"`+devTeam+`","givable":true}]}`)
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost:
			reply(w, http.StatusCreated, adminSeat)
		default:
			reply(w, http.StatusOK, adminSeat)
		}
	}
}

func assertCalls(t *testing.T, want, got []seatCall) {
	t.Helper()
	require.Len(t, got, len(want))
	for i, w := range want {
		if w.body != "" {
			assert.JSONEq(t, w.body, got[i].body)
			got[i].body = w.body
		}
		assert.Equal(t, w, got[i])
	}
}

func addRight(team string) seatCall {
	return seatCall{"POST", "seats/s1/rights", "", `{"kind":"team","resource":"` + team + `"}`}
}

func TestSeatAdmin_MakesASeatWithItsTeamsRights(t *testing.T) {
	draft := organization.SeatDraft{
		Terms: organization.SeatTerms{Name: "Reviewer", Job: "reviews", Instructions: "You review."},
		About: "a", Teams: []string{devTeam},
	}
	create := seatCall{"POST", "seats", "", `{"about":"a","teams":["` + devTeam + `"],"terms":{"instructions":"You review.","job":"reviews","name":"Reviewer"}}`}
	for name, step := range map[string]struct {
		rights int
		want   organization.SeatMade
	}{
		"rights added":   {http.StatusCreated, organization.SeatMade{}},
		"rights refused": {http.StatusForbidden, organization.SeatMade{TeamsFailed: true}},
	} {
		t.Run(name, func(t *testing.T) {
			admin, calls := seatAdminFake(t, madeSeats(step.rights))

			made, err := admin.CreateSeat(t.Context(), kim, "acme", draft)

			require.NoError(t, err)
			assert.Equal(t, step.want, made)
			assertCalls(t, []seatCall{create, addRight(devTeam)}, *calls)
		})
	}
}

func TestSeatAdmin_SetsTheSeatsTeamsAndTheirRights(t *testing.T) {
	read := seatCall{"GET", "seats/s1", "", ""}
	list := seatCall{"GET", "seats/s1/rights", "", ""}
	offDev := seatCall{"DELETE", "seats/s1/rights/dev-right", "", ""}
	write := func(teams string) seatCall { return seatCall{"PATCH", "seats/s1", "", `{"teams":` + teams + `}`} }
	for name, step := range map[string]struct {
		teams []string
		want  []seatCall
	}{
		"add one": {[]string{devTeam, qaTeam},
			[]seatCall{read, write(`["` + devTeam + `","` + qaTeam + `"]`), addRight(devTeam), addRight(qaTeam)}},
		"swap": {[]string{qaTeam}, []seatCall{read, write(`["` + qaTeam + `"]`), list, offDev, addRight(qaTeam)}},
		"none": {nil, []seatCall{read, write(`[]`), list, offDev}},
	} {
		t.Run(name, func(t *testing.T) {
			admin, calls := seatAdminFake(t, madeSeats(http.StatusCreated))

			require.NoError(t, admin.SetSeatTeams(t.Context(), kim, "acme", "s1", step.teams))

			assertCalls(t, step.want, *calls)
		})
	}

	t.Run("rights refused", func(t *testing.T) {
		admin, _ := seatAdminFake(t, madeSeats(http.StatusForbidden))

		err := admin.SetSeatTeams(t.Context(), kim, "acme", "s1", []string{qaTeam})

		assert.Equal(t, errorx.KindPermissionDenied, errorx.KindOf(err))
	})
}

func TestSeatAdmin_PassesTheServersRefusalOn(t *testing.T) {
	refusing := false
	admin, calls := seatAdminFake(t, func(w http.ResponseWriter, _ *http.Request) {
		if !refusing {
			reply(w, http.StatusOK, `{"seats":[]}`)
			return
		}
		reply(w, http.StatusForbidden, `{"type":"about:blank","title":"Forbidden","status":403,"detail":"not yours"}`)
	})

	_, err := admin.Seats(t.Context(), kim, "acme")
	require.NoError(t, err)
	refusing, *calls = true, nil

	_, listed := admin.Seats(t.Context(), kim, "acme")
	set := admin.SetSeatTeams(t.Context(), kim, "acme", "s1", nil)
	deleted := admin.DeleteSeat(t.Context(), kim, "acme", "s1", 1, "")

	for _, err := range []error{listed, set, deleted} {
		assert.Equal(t, errorx.KindPermissionDenied, errorx.KindOf(err))
		assert.ErrorContains(t, err, "not yours")
	}
	assert.Len(t, *calls, 3, "a seat that could not be read is not written")
}

func TestSeatAdmin_IsSignedOutWithoutAnAccount(t *testing.T) {
	signedIn, _ := seatAdminFake(t, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, `{"seats":[]}`)
	})
	_, err := signedIn.Seats(t.Context(), kim, "acme")
	require.NoError(t, err)

	_, err = account.SeatAdmin{}.Seats(t.Context(), kim, "acme")

	assert.ErrorIs(t, err, organization.ErrSignedOut)
}

func TestSeatAdmin_AsksNothingForAnotherAccountThanTheScreens(t *testing.T) {
	admin, calls := seatAdminFake(t, madeSeats(http.StatusCreated))
	require.NoError(t, admin.DeleteSeat(t.Context(), kim, "acme", "s1", 3, ""))
	*calls = nil

	mailed := admin.MailSeat(t.Context(), "grn:u/2", "acme", "s1", "hello")
	set := admin.SetSeatTeams(t.Context(), "grn:u/2", "acme", "s1", []string{qaTeam})
	_, listed := admin.Seats(t.Context(), "grn:u/2", "acme")

	for _, err := range []error{mailed, set, listed} {
		assert.ErrorIs(t, err, organization.ErrOtherAccount)
	}
	assert.Empty(t, *calls)
}

func TestSeatAdmin_SaysWhereASeatOrMailMayHaveBeenDone(t *testing.T) {
	for name, step := range map[string]struct {
		answer     http.HandlerFunc
		unanswered bool
	}{
		"the answer is lost": {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, true},
		"the server fails": {func(w http.ResponseWriter, _ *http.Request) {
			reply(w, http.StatusInternalServerError, `{"type":"about:blank","title":"x","status":500,"detail":"broke"}`)
		}, true},
		"the server refuses": {func(w http.ResponseWriter, _ *http.Request) {
			reply(w, http.StatusForbidden, `{"type":"about:blank","title":"x","status":403,"detail":"not yours"}`)
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			admin, _ := seatAdminFake(t, step.answer)

			_, made := admin.CreateSeat(t.Context(), kim, "acme", organization.SeatDraft{})
			mailed := admin.MailSeat(t.Context(), kim, "acme", "s1", "hello")

			for _, err := range []error{made, mailed} {
				require.Error(t, err)
				assert.Equal(t, step.unanswered, errors.Is(err, organization.ErrUnanswered), "%v", err)
				code, _, _ := errorx.CodeOf(err)
				assert.Equal(t, step.unanswered, code == "organization.unanswered", "%v", err)
			}
		})
	}
}

func TestSeatAdmin_GivesUpOnAServerThatDoesNotAnswer(t *testing.T) {
	release := make(chan struct{})
	silent := false
	admin, _ := seatAdminFake(t, func(w http.ResponseWriter, _ *http.Request) {
		if silent {
			<-release
		}
		w.WriteHeader(http.StatusNoContent)
	})
	t.Cleanup(func() { close(release) })
	require.NoError(t, admin.MailSeat(t.Context(), kim, "acme", "s1", "hello"))
	account.SetCallLimit(admin.Client, 200*time.Millisecond)
	silent = true
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	err := admin.MailSeat(ctx, kim, "acme", "s1", "hello")

	assert.ErrorIs(t, err, organization.ErrUnanswered)
	assert.NoError(t, ctx.Err(), "the call gave up by its own limit")
}

func TestSeatAdmin_PassesACodedConflictOn(t *testing.T) {
	changed := false
	admin, _ := seatAdminFake(t, func(w http.ResponseWriter, _ *http.Request) {
		if !changed {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		reply(w, http.StatusConflict, `{"type":"about:blank","title":"Conflict","status":409,`+
			`"reason":"bot_seat.changed","detail":"the seat was changed"}`)
	})
	require.NoError(t, admin.DeleteSeat(t.Context(), kim, "acme", "s1", 3, ""))
	changed = true

	err := admin.DeleteSeat(t.Context(), kim, "acme", "s1", 3, "")

	assert.Equal(t, errorx.KindFailedPrecondition, errorx.KindOf(err))
	assert.ErrorContains(t, err, "the seat was changed")
}

// movingSeat answers a seat that is in the teams last written, dev
// until then. fail names the step that is not done, once: the write of
// the teams refused or its answer lost after it was made, or the
// removal of a right.
func movingSeat(fail *string) http.HandlerFunc {
	moved := false
	problem := func(w http.ResponseWriter) {
		reply(w, http.StatusForbidden, `{"type":"about:blank","title":"no","status":403,"detail":"not yours"}`)
	}
	rest := madeSeats(http.StatusCreated)
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPatch && *fail == "write refused":
			*fail = ""
			problem(w)
		case r.Method == http.MethodPatch:
			moved = true
			if *fail == "write unanswered" {
				*fail = ""
				panic(http.ErrAbortHandler)
			}
			reply(w, http.StatusOK, adminSeat)
		case r.Method == http.MethodDelete && *fail == "removal":
			*fail = ""
			problem(w)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/orgs/acme/seats/s1" && moved:
			reply(w, http.StatusOK, strings.Replace(adminSeat, devTeam, qaTeam, 1))
		default:
			rest(w, r)
		}
	}
}

func TestSeatAdmin_TakesOffTheRightsOfATeamLeftOnlyOnceItIsLeft(t *testing.T) {
	offDev := seatCall{"DELETE", "seats/s1/rights/dev-right", "", ""}
	took := func(calls []seatCall) bool {
		return slices.ContainsFunc(calls, func(c seatCall) bool { return c.path == offDev.path })
	}
	for name, step := range map[string]struct {
		fail string
		// first says the call that failed took the right off.
		first bool
	}{
		"the write is refused":  {"write refused", false},
		"the write is not told": {"write unanswered", false},
		"the removal fails":     {"removal", true},
	} {
		t.Run(name, func(t *testing.T) {
			fail := step.fail
			admin, calls := seatAdminFake(t, movingSeat(&fail))

			require.Error(t, admin.SetSeatTeams(t.Context(), kim, "acme", "s1", []string{qaTeam}))
			assert.Equal(t, step.first, took(*calls))

			*calls = nil
			require.NoError(t, admin.SetSeatTeams(t.Context(), kim, "acme", "s1", []string{qaTeam}))
			assert.True(t, took(*calls), "the same call again takes the right off")

			*calls = nil
			require.NoError(t, admin.SetSeatTeams(t.Context(), kim, "acme", "s1", []string{qaTeam}))
			assert.False(t, took(*calls), "once off, it is not taken off again")
		})
	}
}
