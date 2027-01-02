package bottasks_test

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/bot/api/tasktool/tasktooltest"
)

// Helpers go over the version read, and naming someone the task does not name asks for the action of
// writing to them.
func TestService_SetsWhoHelps(t *testing.T) {
	const task = `{"id":"t1","version":3,"title":"Ship","status":"planned","stage":"yours",` +
		`"assignee":{"id":"` + kim + `"},"requestedBy":{"id":"` + kim + `"},"last":{"id":"m2","move":"assign","status":"planned"}}`
	for name, c := range map[string]struct {
		helper string
		scope  []string
	}{
		"someone new":   {otherGRN, []string{"iam:task.write", "iam:message.send"}},
		"someone named": {kim, []string{"iam:task.write"}},
	} {
		t.Run(name, func(t *testing.T) {
			var sent string
			handler, scopes := scoped(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPut {
					body, _ := io.ReadAll(r.Body)
					sent = r.URL.Path + " " + string(body)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, task)
			}))
			s := serve(t, handler, both(), &delegation{}, &clock{now: time.Now()})
			tasks, err := s.TasksOf(tasktooltest.Bot)
			require.NoError(t, err)

			_, err = tasks.SetHelpers(t.Context(), "t1", "m1", []string{c.helper})
			require.ErrorIs(t, err, tasktool.ErrMoved)
			assert.Empty(t, sent, "a stale change is not sent")

			_, err = tasks.SetHelpers(t.Context(), "t1", "m2", []string{c.helper})
			require.NoError(t, err)
			assert.Equal(t, `/v1/orgs/acme/tasks/t1/helpers {"helpers":["`+c.helper+`"],"version":3}`, sent)
			took := scopes()
			assert.ElementsMatch(t, c.scope, took[len(took)-1])
		})
	}
}
