package account_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	aRequest = "0197a000-0000-7000-8000-000000000001"
	aRun     = "0197a000-0000-7000-8000-0000000000a1"
	before   = "0197a000-0000-7000-8000-0000000000a0"
)

// personOfRuns is a signed-in person of a garam whose routes of runs
// answer with status and body, and the requests they were asked.
func personOfRuns(t *testing.T, answer func(w http.ResponseWriter, route string)) (account.RegisteredBots, *[]string) {
	t.Helper()
	asked := &[]string{}
	client, garam := botClient(t, func(w http.ResponseWriter, _ *http.Request, path string) {
		assert.Fail(t, "a run was told as the bot", path)
		w.WriteHeader(http.StatusInternalServerError)
	})
	garam.person = func(w http.ResponseWriter, r *http.Request, path string) {
		body, _ := io.ReadAll(r.Body)
		*asked = append(*asked, r.Method+" "+path+" "+string(body))
		w.Header().Set("Content-Type", "application/json")
		answer(w, r.Method+" "+path)
	}
	return account.RegisteredBots{Client: client}, asked
}

func TestRuns_AreToldAsThePersonAtTheBotsOwnPath(t *testing.T) {
	p, asked := personOfRuns(t, func(w http.ResponseWriter, route string) {
		switch {
		case strings.HasSuffix(route, "/end"):
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(route, "/renew"):
			_, _ = io.WriteString(w, `{"stop":true}`)
		default:
			_, _ = io.WriteString(w, `{"run":"`+aRun+`","kind":"owner","stop":true,"outside":false}`)
		}
	})
	r := botrun.Run{Organization: "acme", Slug: "keeper", Request: aRequest}

	held, err := p.BeginRun(t.Context(), r)
	require.NoError(t, err)
	assert.Equal(t, botrun.Held{ID: aRun, Kind: botrun.KindOwner, Stop: true}, held)
	r.ByPerson, r.Outside = true, true
	_, err = p.BeginRun(t.Context(), r)
	require.NoError(t, err)
	r.After = before
	_, err = p.BeginRun(t.Context(), r)
	require.NoError(t, err)
	r.ID = aRun
	stop, err := p.RenewRun(t.Context(), r, false)
	require.NoError(t, err)
	assert.True(t, stop)
	_, err = p.RenewRun(t.Context(), r, true)
	require.NoError(t, err)
	require.NoError(t, p.EndRun(t.Context(), r, botrun.EndedNotBegun))

	runs := "POST /v1/orgs/acme/registered-bots/keeper/runs"
	assert.Equal(t, []string{
		runs + ` {"byPerson":false,"id":"` + aRequest + `","owner":true}`,
		runs + ` {"byPerson":true,"id":"` + aRequest + `","outside":true,"owner":true}`,
		runs + ` {"after":"` + before + `","id":"` + aRequest + `","outside":true}`,
		runs + "/" + aRun + "/renew {}",
		runs + "/" + aRun + `/renew {"outside":true}`,
		runs + "/" + aRun + `/end {"how":"not_begun"}`,
	}, *asked)
}

// TestBeginRun_OfGivenWorkNamesItsRowsAndReadsWhoAsked holds the other
// side of beginBotRun, which starts from rows.
func TestBeginRun_OfGivenWorkNamesItsRowsAndReadsWhoAsked(t *testing.T) {
	p, asked := personOfRuns(t, func(w http.ResponseWriter, _ string) {
		_, _ = io.WriteString(w, `{"run":"`+aRun+`","kind":"given","stop":false,"outside":true,"rows":["a"],`+
			`"conversation":"c1","askers":[{"id":"grn:garam/iam/user/kim","name":"Kim","bot":false},`+
			`{"id":"grn:acme/iam/bot/helper","name":"Helper","bot":true}]}`)
	})

	held, err := p.BeginRun(t.Context(), botrun.Run{
		Organization: "acme", Slug: "keeper", Request: aRequest, Rows: []string{"a", "b"},
	})

	require.NoError(t, err)
	assert.Equal(t, botrun.Held{
		ID: aRun, Kind: botrun.KindGiven, Outside: true, Rows: []string{"a"}, Conversation: "c1",
		Askers: []botrun.Asker{
			{ID: "grn:garam/iam/user/kim", Name: "Kim"}, {ID: "grn:acme/iam/bot/helper", Name: "Helper", Bot: true},
		},
	}, held)
	assert.Equal(t, []string{`POST /v1/orgs/acme/registered-bots/keeper/runs {"id":"` + aRequest + `","rows":["a","b"]}`}, *asked)
}

func TestBeginRun_ASplitOneNamesTheRunItIsSplitFromAndNoOwner(t *testing.T) {
	p, asked := personOfRuns(t, func(w http.ResponseWriter, _ string) {
		_, _ = io.WriteString(w, `{"run":"`+aRun+`","kind":"given","stop":false}`)
	})

	_, err := p.BeginRun(t.Context(), botrun.Run{
		Organization: "acme", Slug: "keeper", Request: aRequest, SplitFrom: aRun, ByPerson: true,
	})

	require.NoError(t, err)
	assert.Equal(t, []string{`POST /v1/orgs/acme/registered-bots/keeper/runs {"id":"` + aRequest +
		`","splitFrom":"` + aRun + `"}`}, *asked)
}

// TestBeginRun_ALimitOnGivenWorkSaysHowLongToWait holds that it is told
// from a limit on the owner's turns, which has no wait of its own.
func TestBeginRun_ALimitOnGivenWorkSaysHowLongToWait(t *testing.T) {
	p, _ := personOfRuns(t, func(w http.ResponseWriter, _ string) {
		w.Header().Set("Retry-After", "90")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"type":"about:blank","title":"x","kind":"x","detail":"too many"}`)
	})
	r := botrun.Run{Organization: "acme", Slug: "keeper", Request: aRequest, Rows: []string{"a"}}

	_, err := p.BeginRun(t.Context(), r)
	var limit *botrun.LimitError
	require.ErrorAs(t, err, &limit)
	assert.Equal(t, 90*time.Second, limit.After)
	assert.True(t, errorx.IsKind(err, errorx.KindResourceExhausted))

	r.Rows = nil
	_, err = p.BeginRun(t.Context(), r)
	assert.NotErrorAs(t, err, &limit)
}

func TestRuns_ReadARefusalForWhatAPCDoesAboutIt(t *testing.T) {
	problem := func(reason string) string {
		return `{"type":"about:blank","title":"x","kind":"x","reason":"` + reason + `","detail":"the bot keeper"}`
	}
	for name, c := range map[string]struct {
		status int
		body   string
		is     func(error) bool
	}{
		"the run is over":              {409, problem("bot.run_over"), is(botrun.ErrOver)},
		"no run may follow":            {409, problem("bot.run_state"), is(botrun.ErrOver)},
		"garam has no such bot or run": {404, problem(""), is(botrun.ErrUnknown)},
		"garam is down":                {502, "<html>", ofKind(errorx.KindUnavailable)},
		"garam failed":                 {500, problem(""), ofKind(errorx.KindUnavailable)},
		"too many are open":            {429, problem(""), ofKind(errorx.KindResourceExhausted)},
		"the bot may not work":         {409, problem(""), ofKind(errorx.KindFailedPrecondition)},
		"the person may not":           {403, problem(""), ofKind(errorx.KindPermissionDenied)},
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := personOfRuns(t, func(w http.ResponseWriter, _ string) {
				if !strings.HasPrefix(c.body, "{") {
					w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				}
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, c.body)
			})
			r := botrun.Run{Organization: "acme", Slug: "keeper", Request: aRequest, ID: aRun}

			_, began := p.BeginRun(t.Context(), r)
			_, renewed := p.RenewRun(t.Context(), r, false)
			ended := p.EndRun(t.Context(), r, botrun.EndedDone)

			for did, err := range map[string]error{"begin": began, "renew": renewed, "end": ended} {
				assert.True(t, c.is(err), "%s: %v", did, err)
			}
		})
	}
}

func TestRuns_AnUntypedNotFoundIsAnOldGaramOnlyUntilGaramAnsweredForARun(t *testing.T) {
	away := false
	p, _ := personOfRuns(t, func(w http.ResponseWriter, _ string) {
		if away {
			http.NotFound(w, nil)
			return
		}
		_, _ = io.WriteString(w, `{"run":"`+aRun+`","kind":"owner","stop":false,"outside":false}`)
	})
	r := botrun.Run{Organization: "acme", Slug: "keeper", Request: aRequest}
	begin := func() error {
		_, err := p.BeginRun(t.Context(), r)
		return err
	}

	away = true
	require.ErrorIs(t, begin(), botrun.ErrUnsupported)
	away = false
	require.NoError(t, begin())
	away = true
	assert.True(t, ofKind(errorx.KindUnavailable)(begin()))
}

func TestRuns_AnUntypedNotFoundIsNoOldGaramsOnceOneRefusedARun(t *testing.T) {
	for name, refuse := range map[string]func(http.ResponseWriter){
		"none may follow": func(w http.ResponseWriter) { problem(w, http.StatusConflict, "bot.run_state", "none may follow it") },
		"no such bot":     func(w http.ResponseWriter) { problem(w, http.StatusNotFound, "bot.not_found", "the bot keeper") },
	} {
		t.Run(name, func(t *testing.T) {
			away := false
			p, _ := personOfRuns(t, func(w http.ResponseWriter, _ string) {
				if away {
					http.NotFound(w, nil)
					return
				}
				refuse(w)
			})
			r := botrun.Run{Organization: "acme", Slug: "keeper", Request: aRequest}
			_, err := p.BeginRun(t.Context(), r)
			require.Error(t, err)
			require.NotErrorIs(t, err, botrun.ErrUnsupported)
			away = true

			_, err = p.BeginRun(t.Context(), r)

			assert.True(t, ofKind(errorx.KindUnavailable)(err))
		})
	}
}

func TestRuns_AnUntypedNotFoundOfARunGaramBeganIsWaitedFor(t *testing.T) {
	r := botrun.Run{Organization: "acme", Slug: "keeper", Request: aRequest, ID: aRun}
	for name, ask := range map[string]func(account.RegisteredBots) error{
		"renew": func(p account.RegisteredBots) error {
			_, err := p.RenewRun(t.Context(), r, false)
			return err
		},
		"end": func(p account.RegisteredBots) error { return p.EndRun(t.Context(), r, botrun.EndedDone) },
	} {
		t.Run(name, func(t *testing.T) {
			p, _ := personOfRuns(t, func(w http.ResponseWriter, _ string) { http.NotFound(w, nil) })

			assert.True(t, ofKind(errorx.KindUnavailable)(ask(p)))
		})
	}
}

func TestReply_WaitsForATokenEndpointThatFailedOrWasAskedTooMuch(t *testing.T) {
	for status, kind := range map[int]errorx.Kind{
		503: errorx.KindUnavailable, 429: errorx.KindResourceExhausted, 400: errorx.KindUnknown,
	} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			client, garam := botClient(t, func(w http.ResponseWriter, _ *http.Request, path string) {
				assert.Fail(t, "asked with no token", path)
				w.WriteHeader(http.StatusInternalServerError)
			})
			garam.noToken = status

			err := account.RegisteredBots{Client: client}.Reply(t.Context(), "acme", "keeper", "m1", "yes")

			require.Error(t, err)
			assert.Equal(t, kind, errorx.KindOf(err))
		})
	}
}

func is(want error) func(error) bool {
	return func(err error) bool { return errors.Is(err, want) }
}

func ofKind(kind errorx.Kind) func(error) bool {
	return func(err error) bool {
		for _, other := range []error{botrun.ErrOver, botrun.ErrUnknown, botrun.ErrUnsupported} {
			if errors.Is(err, other) {
				return false
			}
		}
		return errorx.IsKind(err, kind)
	}
}

func TestRuns_ABotsRequestsNameTheRunOfTheirContext(t *testing.T) {
	client, garam := botClient(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
		_ = json.NewEncoder(w).Encode(map[string]any{"accessToken": "t", "hosts": []string{},
			"header": map[string]string{"name": "Authorization", "scheme": "Bearer"}})
	})
	p := account.RegisteredBots{Client: client}
	acting := registeredbot.Acting{Organization: "acme", Slug: "keeper"}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	point, err := key.PublicKey.Bytes()
	require.NoError(t, err)
	proof, err := json.Marshal(map[string]string{"kty": "EC", "crv": "P-256",
		"x": base64.RawURLEncoding.EncodeToString(point[1:33]), "y": base64.RawURLEncoding.EncodeToString(point[33:])})
	require.NoError(t, err)
	ask := func(run string) {
		ctx := botrun.WithID(t.Context(), run)
		_, err := p.ConnectionToken(ctx, acting, "mail")
		require.NoError(t, err)
		_, err = p.ExchangeForBot(ctx, "grn:acme/iam/bot/keeper", proof, "codehub", []string{"read"})
		require.NoError(t, err)
	}

	ask("")
	ask(aRun)
	p.ForgetRun(botrun.Run{Organization: "acme", Slug: "keeper", ID: aRun})
	ask(aRun)

	var named []string
	for _, e := range garam.issuer.Exchanges {
		named = append(named, e.Run)
	}
	assert.Equal(t, []string{"", "", aRun, aRun, aRun, aRun}, named, "a forgotten run's token is asked for again")
}

func TestReply_ARefusalOfTheRunIsNotARefusalOfTheAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		reason  string
		refused bool
	}{
		"the run is over": {"bot.run_over", false},
		"no run is named": {"bot.no_run", false},
		"the bot may not": {"", true},
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := botClient(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, `{"type":"about:blank","title":"x","kind":"x","reason":"`+c.reason+`","detail":"no"}`)
			})

			err := account.RegisteredBots{Client: client}.Reply(t.Context(), "acme", "keeper", "m1", "an answer")

			require.Error(t, err)
			_, refused := errors.AsType[*registeredbot.ReplyRefused](err)
			assert.Equal(t, c.refused, refused, "%v", err)
		})
	}
}

// TestBeginRun_ALimitSaysWhetherItIsOfWhoAsked holds that only a limit of
// who asked leaves the bot's other work to be tried.
func TestBeginRun_ALimitSaysWhetherItIsOfWhoAsked(t *testing.T) {
	for reason, ofAsker := range map[string]bool{"bot.asker_limit": true, "bot.limit": false} {
		p, _ := personOfRuns(t, func(w http.ResponseWriter, _ string) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"type":"about:blank","title":"x","kind":"x","reason":"`+reason+`","detail":"too many"}`)
		})

		_, err := p.BeginRun(t.Context(), botrun.Run{Organization: "acme", Slug: "keeper", Request: aRequest, Rows: []string{"a"}})

		var limit *botrun.LimitError
		require.ErrorAs(t, err, &limit, reason)
		assert.Equal(t, ofAsker, limit.Asker, reason)
	}
}
