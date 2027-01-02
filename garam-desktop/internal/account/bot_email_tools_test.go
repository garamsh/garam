package account_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/garamsh/garam/bot/api/hubtool/hubtooltest"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// TestBotHub_ReadsAndSendsEmailAsTheClustersDo holds the tools for a
// bot's email to the examples the cluster connector's are held to.
func TestBotHub_ReadsAndSendsEmailAsTheClustersDo(t *testing.T) {
	hubtooltest.RunEmail(t, func(t *testing.T, garam http.Handler) hubtooltest.Subject {
		client, taken := botClient(t, func(w http.ResponseWriter, r *http.Request, path string) {
			r.URL.Path, r.URL.RawPath = path, ""
			garam.ServeHTTP(w, r)
		})
		s := bottool.NewService(&carried{}, nil, nil, nil, bottool.Coworks{}, nil, nil,
			func(context.Context, string) (bool, error) { return true, nil },
			bottool.WithOrganizationEmail(account.RegisteredBots{Client: client}.Email(keeper{})),
			bottool.WithRuns(func(ctx context.Context, _, _ string) (context.Context, error) {
				return botrun.WithID(ctx, "r1"), nil
			}))
		return hubtooltest.Subject{
			Call: func(tool, arguments string) (string, error) {
				a := s.Call(t.Context(), bottool.Call{Bot: hubtooltest.Slug, Task: "t1", Name: tool, Arguments: json.RawMessage(arguments)})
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
	})
}
