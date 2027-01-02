package bottasks_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/hubtool/hubtooltest"
	"github.com/garamsh/garam/bot/operator/internal/bottasks"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

func TestService_ReadsAndSendsEmailAsTheDesktopDoes(t *testing.T) {
	hubtooltest.RunEmail(t, func(t *testing.T, garam http.Handler) hubtooltest.Subject {
		handler, scopes := scoped(garam)
		s := serve(t, handler, both(), &delegation{}, &clock{now: time.Now()})
		return hubtooltest.Subject{Scopes: scopes, Call: func(tool, arguments string) (string, error) {
			got, err := opened(t, s, aWay, "run-1").CallTool(t.Context(), &mcp.CallToolParams{
				Name: tool, Arguments: json.RawMessage(arguments),
			})
			if err != nil {
				return "", err
			}
			require.Len(t, got.Content, 1)
			text := got.Content[0].(*mcp.TextContent).Text
			if got.IsError {
				return "", errors.New(text)
			}
			return text, nil
		}}
	})
}

// emailOn is the email of a bot whose addresses are none that send.
const emailOn = `{"on":true}`

// mailing is garam with the email box of keeper, or a refusal of status.
type mailing struct {
	box    string
	status int
	asked  int
}

func (m *mailing) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method+" "+r.URL.Path != emailRoute:
		http.NotFound(w, r)
	case m.status != 0:
		m.asked++
		http.Error(w, `{"kind":"k"}`, m.status)
	default:
		m.asked++
		_, _ = io.WriteString(w, m.box)
	}
}

func TestService_ListsTheToolsForEmailOfABotWhoseEmailIsOn(t *testing.T) {
	reads := []string{hubtool.ListEmailThreads, hubtool.ReadEmailThread, hubtool.ReadEmailAttachment}
	writes := []string{hubtool.SendEmail, hubtool.AnswerEmail}
	for name, test := range map[string]struct {
		box             string
		reading, writes bool
	}{
		"on":                            {`{"on":true,"addresses":[{"id":"ad1","address":"a@b.example","kind":"own"}]}`, true, true},
		"on, no address sees to arrive": {`{"on":true,"addresses":[{"id":"ad1","address":"a@b.example","kind":"forwarded"}]}`, true, false},
		"off":                           {`{"on":false,"addresses":[{"id":"ad1","address":"a@b.example","kind":"own"}]}`, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			garam := &mailing{box: test.box}
			s := serve(t, garam, both(), &delegation{}, &clock{now: time.Now()})

			tools := toolsOf(t, opened(t, s, aWay, "run-1"))

			for _, tool := range reads {
				assert.Equal(t, test.reading, tools[tool] != nil, tool)
			}
			for _, tool := range writes {
				assert.Equal(t, test.writes, tools[tool] != nil, tool)
			}
			asked := garam.asked
			assert.Nil(t, toolsOf(t, opened(t, s, aWay, ""))[hubtool.ListEmailThreads], "in no run")
			assert.Equal(t, asked, garam.asked, "garam was asked of no run")
		})
	}
}

func TestService_TellsOfAGaramThatKnowsNoActionForEmail(t *testing.T) {
	garam := &mailing{box: emailOn}
	s := serve(t, garam, both(), &delegation{refused: "iam:email.read"}, &clock{now: time.Now()})

	text, failed := calledBy(t, s, aWay, "run-1", hubtool.ListEmailThreads, map[string]any{})

	assert.True(t, failed)
	assert.Equal(t, hubtool.ErrEmailNotAnswered.Error(), text)
}

func TestService_TakesNoToolForEmailOfNoRun(t *testing.T) {
	garam := &mailing{box: `{"on":true,"addresses":[{"id":"ad1","address":"a@b.example","kind":"own"}]}`}
	s := serve(t, garam, both(), &delegation{}, &clock{now: time.Now()})

	for _, name := range []string{hubtool.ListEmailThreads, hubtool.SendEmail} {
		_, err := s.CallControllerTool(t.Context(), keeper, bottasks.Tool, name, json.RawMessage(`{}`))
		assert.ErrorIs(t, err, toolproxy.ErrUnknownTool, name)
	}
	assert.Zero(t, garam.asked)
}

func TestService_KeepsNothingOfTheEmailOfABotThatIsGone(t *testing.T) {
	at, held := &clock{now: time.Now()}, both()
	s := serve(t, &mailing{box: emailOn}, held, &delegation{}, at)
	opened(t, s, aWay, "run-1")
	require.Contains(t, s.Kept(), keeperGRN)

	delete(held, keeper)
	at.now = at.now.Add(time.Hour)
	_, _ = said(t, s, other, hubtool.ListInbox, `{}`)

	assert.NotContains(t, s.Kept(), keeperGRN)
}

func TestService_TellsABotThatItsEmailCannotBeRead(t *testing.T) {
	garam, at := &mailing{status: http.StatusServiceUnavailable}, &clock{now: time.Now()}
	s := serve(t, garam, both(), &delegation{}, at)

	session := opened(t, s, aWay, "run-1")

	assert.Contains(t, toolsOf(t, session), hubtool.SendMail)
	assert.Contains(t, session.InitializeResult().Instructions, "Whether you have email with people outside your organization cannot be read now")
	assert.Equal(t, 1, garam.asked, "one that fails is not asked for at each request")

	garam.status, garam.box = 0, emailOn
	at.now = at.now.Add(10 * time.Second)
	session = opened(t, s, aWay, "run-1")
	assert.Contains(t, toolsOf(t, session), hubtool.ReadEmailThread)
	assert.NotContains(t, session.InitializeResult().Instructions, "cannot be read now")

	garam.status = http.StatusServiceUnavailable
	at.now = at.now.Add(time.Minute)
	assert.Contains(t, toolsOf(t, opened(t, s, aWay, "run-1")), hubtool.ReadEmailThread, "what was read before in the run stands")
	assert.NotContains(t, toolsOf(t, opened(t, s, "b", "run-2")), hubtool.ReadEmailThread, "and not in another")
}
