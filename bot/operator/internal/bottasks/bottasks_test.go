package bottasks_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/hubtool/hubtooltest"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/bot/api/tasktool/tasktooltest"
	"github.com/garamsh/garam/bot/operator/internal/bottasks"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

const (
	kim           = "grn:acme/iam/user/kim"
	botsNamespace = "bots"
)

var (
	keeper = toolproxy.Bot{Namespace: botsNamespace, Name: "keeper", UID: "u-1"}
	other  = toolproxy.Bot{Namespace: botsNamespace, Name: "other", UID: "u-2"}
)

// secret marks every token, so that one that leaks is found.
const secret = "s3cret"

type exchange struct {
	bot, run, audience, jkt string
	scope                   []string
}

// delegation signs a token named for its exchange, or refuses with err.
type delegation struct {
	mu   sync.Mutex
	took []exchange
	err  error
}

func (d *delegation) Exchange(_ context.Context, bot, run string, _ any, jkt, audience string, scope []string) (machinetoken.Delegated, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.err != nil {
		return machinetoken.Delegated{}, d.err
	}
	d.took = append(d.took, exchange{bot: bot, run: run, audience: audience, jkt: jkt, scope: scope})
	return machinetoken.Delegated{AccessToken: secret + "." + base64.RawURLEncoding.EncodeToString([]byte(bot+" "+strings.Join(scope, " ")))}, nil
}

func (d *delegation) exchanges() []exchange {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]exchange(nil), d.took...)
}

// bots holds the Bots this cluster has.
type bots map[toolproxy.Bot]bottasks.Bot

func (b bots) Bot(_ context.Context, bot toolproxy.Bot) (bottasks.Bot, bool, error) {
	held, ok := b[bot]
	return held, ok, nil
}

type clock struct{ now time.Time }

func (c *clock) read() time.Time { return c.now }

func serve(t *testing.T, handler http.Handler, held bots, d *delegation, at *clock) *bottasks.Service {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	service, err := bottasks.NewService(bottasks.Config{
		Bots: held, Delegation: d, Garam: server.URL, HTTP: server.Client(), Now: at.read,
	})
	require.NoError(t, err)
	return service
}

func both() bots {
	return bots{keeper: {GRN: tasktooltest.Bot}, other: {GRN: "grn:acme/iam/bot/other"}}
}

// said is what a call of the MCP tool name by bot is answered.
func said(t *testing.T, s *bottasks.Service, bot toolproxy.Bot, name, arguments string) (string, bool) {
	t.Helper()
	answer, err := s.CallControllerTool(t.Context(), bot, bottasks.Tool, name, json.RawMessage(arguments))
	require.NoError(t, err)
	require.Len(t, answer.Content, 1)
	var block struct{ Type, Text string }
	require.NoError(t, json.Unmarshal(answer.Content[0], &block))
	require.Equal(t, "text", block.Type)
	return block.Text, answer.IsError
}

// scoped is garam with the scope of each request's token kept, in the requests' order.
func scoped(garam http.Handler) (http.Handler, func() [][]string) {
	var (
		mu   sync.Mutex
		took [][]string
	)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, token, _ := strings.Cut(r.Header.Get("Authorization"), ".")
			read, _ := base64.RawURLEncoding.DecodeString(token)
			mu.Lock()
			took = append(took, strings.Fields(string(read))[1:])
			mu.Unlock()
			garam.ServeHTTP(w, r)
		}), func() [][]string {
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(took)
		}
}

func TestService_ActsAsTheDesktopDoes(t *testing.T) {
	tasktooltest.Run(t, func(t *testing.T, garam http.Handler) tasktooltest.Subject {
		handler, scopes := scoped(garam)
		s := serve(t, handler, both(), &delegation{}, &clock{now: time.Now()})
		tasks, err := s.TasksOf(tasktooltest.Bot)
		require.NoError(t, err)
		return tasktooltest.Subject{Tasks: tasks, Scopes: scopes}
	})
}

func TestService_WorksInTheCoworkAsTheDesktopDoes(t *testing.T) { hubtooltest.Run(t, subject) }

func TestService_WritesToTeamsAndReceivesForThemAsTheDesktopDoes(t *testing.T) {
	hubtooltest.RunTeamMail(t, subject)
}

func TestService_ReadsTheSkillsAsTheDesktopDoes(t *testing.T) { hubtooltest.RunSkills(t, subject) }

// subject is keeper's tools over garam.
func subject(t *testing.T, garam http.Handler) hubtooltest.Subject {
	handler, scopes := scoped(garam)
	d := &delegation{}
	s := serve(t, handler, both(), d, &clock{now: time.Now()})
	refuse := func() {
		d.err = &machinetoken.DelegationError{Status: http.StatusBadRequest, Code: "invalid_scope"}
	}
	return hubtooltest.Subject{Scopes: scopes, RefuseScopes: refuse, Call: func(tool, arguments string) (string, error) {
		text, failed := said(t, s, keeper, tool, arguments)
		assert.Len(t, d.exchanges(), len(distinct(scopes())), "a tool call asks for one token of each scope")
		if failed {
			return "", errors.New(text)
		}
		return text, nil
	}}
}

func distinct(scopes [][]string) map[string]bool {
	out := map[string]bool{}
	for _, one := range scopes {
		out[strings.Join(one, " ")] = true
	}
	return out
}

func TestService_CountsToTheHoursLimitWhatTheDesktopChecks(t *testing.T) {
	tasktooltest.RunLimit(t, func(t *testing.T, garam http.Handler) func(tool, arguments string) error {
		s := serve(t, garam, both(), &delegation{}, &clock{now: time.Now()})
		tasks, err := s.TasksOf(tasktooltest.Bot)
		require.NoError(t, err)
		return func(tool, arguments string) error {
			_, err := tasktool.Call(t.Context(), tasks, tool, json.RawMessage(arguments))
			return err
		}
	})
}

func TestService_OffersTheToolsToADeclaredBotAlone(t *testing.T) {
	s := serve(t, http.NotFoundHandler(), both(), &delegation{}, &clock{now: time.Now()})

	offered, err := s.ControllerTools(t.Context(), keeper, bottasks.Tool)

	require.NoError(t, err)
	names := make([]string, 0, len(offered))
	for _, tool := range offered {
		names = append(names, tool.Name)
	}
	tools := slices.Concat(tasktool.Tools(), hubtool.Tools(),
		[]hubtool.Tool{hubtool.AskTool(hubtool.AskChoose, hubtool.AskContact)})
	want := make([]string, 0, len(tools))
	for _, tool := range tools {
		want = append(want, tool.Name)
	}
	assert.Equal(t, want, names)
	assert.NotContains(t, names, "create_bot")
	// A Bot that is gone, one of the name made again, and another entry hold nothing.
	for _, gone := range []toolproxy.Bot{{Namespace: botsNamespace, Name: "gone", UID: "u-1"}, {Namespace: botsNamespace, Name: "keeper", UID: "u-3"}} {
		_, err = s.ControllerTools(t.Context(), gone, bottasks.Tool)
		assert.ErrorIs(t, err, toolproxy.ErrUnknown)
		for _, name := range []string{tasktool.ListTasks, hubtool.SendMail, hubtool.ListInbox, hubtool.EditNode} {
			_, err = s.CallControllerTool(t.Context(), gone, bottasks.Tool, name, json.RawMessage(`{}`))
			assert.ErrorIs(t, err, toolproxy.ErrUnknown, name)
		}
	}
	_, err = s.ControllerTools(t.Context(), keeper, "other")
	assert.ErrorIs(t, err, toolproxy.ErrUnknown)
	_, err = s.CallControllerTool(t.Context(), keeper, bottasks.Tool, "list_participants", json.RawMessage(`{}`))
	assert.ErrorIs(t, err, toolproxy.ErrUnknownTool)
}

// TestService_ActsAsTheCallersBotAlone holds that the token alone names who acts: no argument does.
// The instructions name the Bot as it is held at this call, so a change is told from the next one, and
// carry nothing of where garam is reached or of the token it is reached by (garam ADR-0386).
func TestService_TellsABotWhoItIs(t *testing.T) {
	held := bots{keeper: {
		GRN: tasktooltest.Bot, Name: keeper.Name, Role: "librarian", Organization: "Acme", Cluster: "seoul",
	}}
	s := serve(t, http.NotFoundHandler(), held, &delegation{}, &clock{now: time.Now()})

	said, err := s.ControllerInstructions(t.Context(), keeper, bottasks.Tool)

	require.NoError(t, err)
	for _, value := range []string{
		`"keeper"`, `"librarian"`, `"organization":"Acme"`, `"owner":"Acme"`, "the bot cluster seoul",
		tasktool.ListTasks, "garam", "no tool that makes a new bot", "call list_skills before a piece of work",
	} {
		assert.Contains(t, said, value)
	}
	for _, private := range []string{"://", "@", "127.0.0.1", "token.", tasktooltest.Bot} {
		assert.NotContains(t, said, private)
	}

	held[keeper] = bottasks.Bot{GRN: tasktooltest.Bot, Name: keeper.Name, Role: "editor"}
	said, err = s.ControllerInstructions(t.Context(), keeper, bottasks.Tool)

	require.NoError(t, err)
	assert.Contains(t, said, `"editor"`)
	assert.NotContains(t, said, "librarian")
	_, err = s.ControllerInstructions(t.Context(), other, bottasks.Tool)
	assert.ErrorIs(t, err, toolproxy.ErrUnknown)
}

func TestService_ActsAsTheCallersBotAlone(t *testing.T) {
	d := &delegation{}
	var proofs, authorizations []string
	s := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proofs = append(proofs, r.Header.Get("DPoP"))
		authorizations = append(authorizations, r.Header.Get("Authorization"))
		_, _ = io.WriteString(w, `{"tasks":[]}`)
	}), both(), d, &clock{now: time.Now()})

	_, failed := said(t, s, keeper, tasktool.ListTasks, `{}`)
	require.False(t, failed)
	_, failed = said(t, s, other, tasktool.ListTasks, `{}`)
	require.False(t, failed)
	text, failed := said(t, s, keeper, tasktool.ListTasks, `{"bot":"other"}`)

	assert.True(t, failed, "an argument naming a bot is none of the tool's: %s", text)
	took := d.exchanges()
	require.Len(t, took, 2)
	assert.Equal(t, []string{tasktooltest.Bot, "grn:acme/iam/bot/other"}, []string{took[0].bot, took[1].bot})
	require.Len(t, proofs, 2)
	// The proof is by the key the token was asked to be bound to, for this request and token.
	signed, err := jose.ParseSignedCompact(proofs[0], []jose.SignatureAlgorithm{jose.ES256})
	require.NoError(t, err)
	key := signed.Signatures[0].Header.JSONWebKey
	require.NotNil(t, key)
	payload, err := signed.Verify(key)
	require.NoError(t, err)
	var claims struct{ HTM, HTU, ATH, JTI string }
	require.NoError(t, json.Unmarshal(payload, &claims))
	assert.Equal(t, "GET", claims.HTM)
	assert.Equal(t, took[0].audience+"/v1/orgs/acme/registered-bots/keeper/cowork/tasks", claims.HTU)
	assert.NotEmpty(t, claims.ATH)
	assert.NotEmpty(t, claims.JTI)
	assert.True(t, strings.HasPrefix(authorizations[0], "DPoP "))
}

func TestService_HoldsABotToItsHourOfGivingToOthers(t *testing.T) {
	var writes int
	at := &clock{now: time.Now()}
	s := serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writes++
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"page":"p"}`)
	}), both(), &delegation{}, at)
	give := func(bot toolproxy.Bot, to string) (string, bool) {
		return said(t, s, bot, tasktool.GiveTask, `{"to":"`+to+`","title":"Ship"}`)
	}

	for range 30 {
		_, failed := give(keeper, kim)
		require.False(t, failed)
	}
	text, failed := give(keeper, kim)

	assert.True(t, failed)
	assert.Contains(t, text, "so nothing was done")
	assert.Equal(t, 30, writes)
	// Its own tasks and another bot's are not held, and the hour passes.
	_, failed = give(keeper, "me")
	assert.False(t, failed)
	_, failed = give(other, kim)
	assert.False(t, failed)
	at.now = at.now.Add(time.Hour)
	_, failed = give(keeper, kim)
	assert.False(t, failed)
}

// TestService_CountsAQuestionToSomeoneNewAlone holds that asking whom a task names already reaches nobody
// new, and asking anyone else counts and asks for the message scope's limit.
func TestService_CountsAQuestionToSomeoneNewAlone(t *testing.T) {
	s := serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"page":"p","assignee":{"id":"`+kim+`"},"last":{"id":"m2"}}`)
	}), both(), &delegation{}, &clock{now: time.Now()})
	ask := func(to string) bool {
		_, failed := said(t, s, keeper, tasktool.AskAboutTask, `{"id":"p","over":"m2","question":"Now?","to":"`+to+`"}`)
		return failed
	}

	for range 40 {
		require.False(t, ask(kim), "a party of the task is asked without limit")
	}
	for range 30 {
		require.False(t, ask("grn:acme/iam/user/lee"))
	}
	assert.True(t, ask("grn:acme/iam/user/lee"))
}

func TestService_SaysWhatCameOfAWriteAndATokenRefusal(t *testing.T) {
	cases := map[string]struct {
		delegation *delegation
		status     int
		want       string
	}{
		"failed":    {&delegation{}, http.StatusBadGateway, "it is not known whether it was done"},
		"no answer": {&delegation{}, 0, "it is not known whether it was done"},
		"refused":   {&delegation{}, http.StatusForbidden, "refused it: 403 Forbidden"},
		"no token": {&delegation{err: &machinetoken.DelegationError{Status: http.StatusBadRequest, Code: "invalid_scope"}},
			http.StatusOK, "refused this bot a token for that, so nothing was done"},
		"garam away": {&delegation{err: &machinetoken.DelegationError{Status: http.StatusServiceUnavailable}},
			http.StatusOK, "could not be reached, so nothing was done"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var sent atomic.Int32
			s := serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				sent.Add(1)
				if c.status == 0 {
					panic(http.ErrAbortHandler)
				}
				w.WriteHeader(c.status)
			}), both(), c.delegation, &clock{now: time.Now()})

			text, failed := said(t, s, keeper, tasktool.TakeTask, `{"id":"p","over":"m2"}`)

			assert.True(t, failed)
			assert.Contains(t, text, c.want)
			assert.LessOrEqual(t, sent.Load(), int32(1), "a write is never sent again")
			if name != "failed" && name != "no answer" {
				assert.NotContains(t, text, "not known")
			}
		})
	}
}

// garam keeps no task at the top for a bot with no person as its owner, and takes one under a page.
func TestService_SaysWhatToDoWhereATaskNeedsAPageAboveIt(t *testing.T) {
	var parents []string
	code := "cowork.no_manager"
	s := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var draft struct {
			Parent string `json:"parent"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&draft))
		parents = append(parents, draft.Parent)
		if draft.Parent == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, `{"kind":"invalid_argument","reason":%q}`, code)
			return
		}
		_, _ = io.WriteString(w, `{"page":"p","assignee":{"id":"`+kim+`"},"last":{"id":"m1"}}`)
	}), both(), &delegation{}, &clock{now: time.Now()})

	text, failed := said(t, s, keeper, tasktool.GiveTask, `{"to":"`+kim+`","title":"Cover"}`)

	assert.True(t, failed)
	assert.Contains(t, text, "A new task needs parent")

	_, failed = said(t, s, keeper, tasktool.GiveTask, `{"to":"`+kim+`","title":"Cover","parent":"home"}`)

	assert.False(t, failed)
	assert.Equal(t, []string{"", "home"}, parents)

	code = "cowork.task_unshared"
	text, failed = said(t, s, keeper, tasktool.GiveTask, `{"to":"`+kim+`","title":"Cover"}`)

	assert.True(t, failed)
	assert.Contains(t, text, "Name as parent a page they may already open")
}

func TestService_RefusesAnIdentifierThatNamesAnotherRoute(t *testing.T) {
	var took []string
	s := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		took = append(took, r.URL.EscapedPath())
		w.WriteHeader(http.StatusNotFound)
	}), both(), &delegation{}, &clock{now: time.Now()})

	for _, id := range []string{"..", "."} {
		text, failed := said(t, s, keeper, tasktool.ReadTask, `{"id":"`+id+`"}`)
		assert.True(t, failed)
		assert.Contains(t, text, "no identifier")
	}
	assert.Empty(t, took)
	said(t, s, keeper, tasktool.ReadTask, `{"id":"a/../../x?y=1"}`)
	assert.Equal(t, []string{"/v1/orgs/acme/cowork/pages/a%2F..%2F..%2Fx%3Fy=1/task"}, took)
}
