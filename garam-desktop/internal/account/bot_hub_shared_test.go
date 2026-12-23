package account_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/garamsh/garam/bot/api/hubtool/hubtooltest"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// toolsOver are the tools of the registered bot keeper over garam.
func toolsOver(t *testing.T, garam http.Handler) (func(name, arguments string) bottool.Answer, *botGaram) {
	t.Helper()
	client, taken := botClient(t, func(w http.ResponseWriter, r *http.Request, path string) {
		r.URL.Path, r.URL.RawPath = path, ""
		garam.ServeHTTP(w, r)
	})
	bots := account.RegisteredBots{Client: client}
	s := bottool.NewService(&post{}, nil, nil, nil, bottool.Coworks{
		Organization: bots.Cowork(keeper{}), OrganizationTasks: bots.Tasks(keeper{}), OrganizationComments: bots.Comments(keeper{}),
	}, nil, nil, func(context.Context, string) (bool, error) { return true, nil },
		bottool.WithChannels(func(context.Context, string) (string, error) { return "acme-channel", nil }),
		bottool.WithContacts(bots.Contacts(keeper{})))
	return func(name, arguments string) bottool.Answer {
		return s.Call(t.Context(), bottool.Call{Bot: hubtooltest.Slug, Task: "t1", Name: name, Arguments: json.RawMessage(arguments)})
	}, taken
}

// TestBotHub_WorksInTheCoworkAsTheClustersDo holds the tools for the
// Cowork and what is said about it to the examples the cluster
// connector's are held to (ADR-0389).
func TestBotHub_WorksInTheCoworkAsTheClustersDo(t *testing.T) { hubtooltest.Run(t, subject) }

func TestBotHub_WritesToTeamsAndReceivesForThemAsTheClustersDo(t *testing.T) {
	hubtooltest.RunTeamMail(t, subject)
}

// subject is keeper's tools over garam.
func subject(t *testing.T, garam http.Handler) hubtooltest.Subject {
	do, taken := toolsOver(t, garam)
	return hubtooltest.Subject{
		RefuseScopes: func() { taken.issuer.RefusesScope = func([]string) bool { return true } },
		Call: func(tool, arguments string) (string, error) {
			a := do(tool, arguments)
			if a.Failed {
				return "", errors.New(a.Text)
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
