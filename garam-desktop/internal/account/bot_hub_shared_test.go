package account_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool/hubtooltest"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// toolsOver are the tools of the registered bot keeper over garam.
func toolsOver(t *testing.T, garam http.Handler) (func(name, arguments string) bottool.Answer, *botGaram) {
	t.Helper()
	do, taken, _ := toolsAndMail(t, garam)
	return do, taken
}

// toolsAndMail is toolsOver with what carries keeper's mail here.
func toolsAndMail(t *testing.T, garam http.Handler) (func(name, arguments string) bottool.Answer, *botGaram, func()) {
	t.Helper()
	client, taken := botClient(t, func(w http.ResponseWriter, r *http.Request, path string) {
		r.URL.Path, r.URL.RawPath = path, ""
		garam.ServeHTTP(w, r)
	})
	bots := account.RegisteredBots{Client: client}
	here := &carried{remotes: map[string]string{}}
	registered := registeredbot.NewService(here, bots, here, noOrganizations{}, time.Now, registeredbot.PC{})
	s := bottool.NewService(here, nil, nil, nil, bottool.Coworks{
		Organization: bots.Cowork(keeper{}), OrganizationTasks: bots.Tasks(keeper{}), OrganizationComments: bots.Comments(keeper{}),
	}, nil, nil, func(context.Context, string) (bool, error) { return true, nil },
		bottool.WithChannels(func(context.Context, string) (string, error) { return "org:acme", nil }),
		bottool.WithRemotes(registered.Remote),
		bottool.WithContacts(bots.Contacts(keeper{})), bottool.WithSkills(bots.Skills(keeper{})))
	return func(name, arguments string) bottool.Answer {
		return s.Call(t.Context(), bottool.Call{Bot: hubtooltest.Slug, Task: "t1", Name: name, Arguments: json.RawMessage(arguments)})
	}, taken, func() { require.NoError(t, registered.Deliver(t.Context())) }
}

// carried is the hub's messages and the rows of the mail that crossed,
// of the one registered bot keeper.
type carried struct {
	post
	registeredbot.Repository
	registeredbot.Hub
	inbox   []message.Mail
	remotes map[string]string
}

func (c *carried) List(context.Context) ([]registeredbot.Registration, error) {
	r, _, err := c.ByBot(context.Background(), hubtooltest.Slug)
	return []registeredbot.Registration{r}, err
}

func (*carried) ByBot(context.Context, string) (registeredbot.Registration, bool, error) {
	return registeredbot.Registration{
		ID: "r1", Organization: hubtooltest.Org, Slug: hubtooltest.Slug, Bot: hubtooltest.Slug, State: registeredbot.StateActive,
	}, true, nil
}

func (*carried) Delivered(context.Context, string, string) (bool, error) { return false, nil }

func (c *carried) AddMail(_ context.Context, _, message, remote string, _ bool) error {
	c.remotes[message] = remote
	return nil
}

func (c *carried) Remote(_ context.Context, _, message string) (string, bool, error) {
	remote, ok := c.remotes[message]
	return remote, ok, nil
}

func (*carried) Correspondent(_ context.Context, org string) (string, error) {
	return "org:" + org, nil
}

func (c *carried) Receive(_ context.Context, bot, from, body, _ string) (message.Message, error) {
	m := message.Message{ID: fmt.Sprintf("local-%d", len(c.inbox)), Sender: from, Recipient: bot, Body: body}
	c.inbox = append(c.inbox, message.Mail{Message: m})
	return m, nil
}

func (*carried) Replies(context.Context, string) ([]message.Message, error) { return nil, nil }

func (c *carried) Inbox(context.Context, string) ([]message.Mail, error) { return c.inbox, nil }

func (*carried) MarkRead(context.Context, string, string) error { return nil }

// TestBotHub_WorksInTheCoworkAsTheClustersDo holds the tools for the
// Cowork and what is said about it to the examples the cluster
// connector's are held to (ADR-0389).
func TestBotHub_WorksInTheCoworkAsTheClustersDo(t *testing.T) { hubtooltest.Run(t, subject) }

func TestBotHub_WritesToTeamsAndReceivesForThemAsTheClustersDo(t *testing.T) {
	hubtooltest.RunTeamMail(t, subject)
}

func TestBotHub_ReadsTheSkillsAsTheClustersDo(t *testing.T) { hubtooltest.RunSkills(t, subject) }

// subject is keeper's tools over garam.
func subject(t *testing.T, garam http.Handler) hubtooltest.Subject {
	do, taken, carry := toolsAndMail(t, garam)
	return hubtooltest.Subject{
		Carry:        carry,
		RefuseScopes: func() { taken.issuer.RefusesScope = func([]string) bool { return true } },
		RefuseScope: func(action string) {
			taken.issuer.RefusesScope = func(scope []string) bool { return slices.Contains(scope, action) }
		},
		Call: func(tool, arguments string) (string, error) {
			a := do(tool, arguments)
			if a.Failed {
				return "", errors.New(a.Text)
			}
			// A registered bot is told what to do with a request where
			// a cluster's is told it is material (ADR-0394 decision 17).
			if slices.Contains([]string{bottool.ListComments, bottool.CommentOnPage, bottool.ResolveConversation, bottool.MarkNoticesRead}, tool) {
				return strings.ReplaceAll(a.Text, bottool.SeatNote, tasktool.Note), nil
			}
			return a.Text, nil
		},
		Scopes: func() [][]string {
			var out [][]string
			for _, c := range taken.seen() {
				out = append(out, c.Scope)
			}
			return out
		},
	}
}

func (c *carried) Given(context.Context, string) ([]registeredbot.Given, error) { return nil, nil }

func (c *carried) Hold(context.Context, string) (func(context.Context) error, error) {
	return func(context.Context) error { return nil }, nil
}

func (c *carried) KeepsMemory() bool { return false }
