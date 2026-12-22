package account_test

import (
	"net/http"
	"testing"

	"github.com/garamsh/garam/bot/api/tasktool/tasktooltest"
	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// TestBotTasks_ActsAsTheClustersDo holds the tools to the examples the
// cluster connector's are held to (ADR-0383).
func TestBotTasks_ActsAsTheClustersDo(t *testing.T) {
	tasktooltest.Run(t, func(t *testing.T, garam http.Handler) tasktooltest.Subject {
		client, taken := botClient(t, func(w http.ResponseWriter, r *http.Request, path string) {
			r.URL.Path, r.URL.RawPath = path, ""
			garam.ServeHTTP(w, r)
		})
		return tasktooltest.Subject{
			Tasks: account.RegisteredBots{Client: client}.Tasks(keeper{}).As(tasktooltest.Slug, ""),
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
