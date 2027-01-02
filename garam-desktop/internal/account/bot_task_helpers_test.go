package account_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// Helpers go over the version read, and naming someone the task does
// not name asks for the action of writing to them.
func TestBotTasks_SetsWhoHelps(t *testing.T) {
	const noor = "grn:acme/iam/user/noor"
	for name, c := range map[string]struct{ helper, scope string }{
		"someone new":   {noor, "iam:task.write iam:message.send"},
		"someone named": {kimGRN, "iam:task.write"},
	} {
		t.Run(name, func(t *testing.T) {
			var sent string
			garam := taskGaram(map[string]string{})
			client, g := botClient(t, func(w http.ResponseWriter, r *http.Request, path string) {
				if r.Method == http.MethodPut {
					body, _ := io.ReadAll(r.Body)
					sent = string(body)
				}
				garam(w, r, path)
			})
			tasks := account.RegisteredBots{Client: client}.Tasks(keeper{}).As("keeper", "")

			_, err := tasks.SetHelpers(t.Context(), "t", "m1", []string{c.helper})
			require.ErrorIs(t, err, tasktool.ErrMoved)
			assert.Empty(t, sent, "a stale change is not sent")

			_, err = tasks.SetHelpers(t.Context(), "t", "m2", []string{c.helper})
			require.NoError(t, err)
			assert.JSONEq(t, `{"helpers":["`+c.helper+`"],"version":3}`, sent)
			var scope []string
			for _, call := range g.seen() {
				if call.Route == "PUT /v1/orgs/acme/tasks/t/helpers" {
					scope = call.Scope
				}
			}
			assert.ElementsMatch(t, strings.Fields(c.scope), scope)
		})
	}
}
