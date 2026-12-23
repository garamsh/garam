package daemon

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

func TestAccessServer_ABotThatRequiresASandboxRunsInNoWorkspaceWithout_OBJ10(t *testing.T) {
	const confined = "confined"
	for value, runs := range map[string]bool{"": true, `"true"`: false, `"a later value"`: false, `""`: false, `"false"`: true, confined: false} {
		t.Run(value, func(t *testing.T) {
			s, place, _, svc := socketAccess(t, v1alpha1.PlacePC, "")
			kept := svc.(*service)
			kept.opts.UnsandboxedProvider = "container"
			s.providers["container"].Unsandboxed = true
			annotations, agent := "", `{"harness":"claude-code"}`
			switch value {
			case "":
			case confined:
				agent = `{"harness":"claude-code"},"permissions":{"egress":[{"host":"api.anthropic.com"}]}`
			default:
				annotations = `,"annotations":{"` + v1alpha1.SandboxAnnotation + `":` + value + `}`
			}
			_, _, err := svc.PutObject(v1alpha1.KindBot, "ada", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"ada"`+annotations+`},`+
				`"spec":{"persona":{"role":"Helper"},"agent":`+agent+`,"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), Precondition{})
			require.NoError(t, err)
			bornConfined(kept, "ada", value == confined)
			key := newKey(t)
			reason, message := conditionOf(t, kept, "ada")
			answer := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
			if runs {
				assert.Equal(t, http.StatusOK, answer.Code)
				assert.NotEqual(t, v1alpha1.ReasonSandboxRequired, reason)
				return
			}
			assert.Equal(t, http.StatusServiceUnavailable, answer.Code)
			assert.Contains(t, answer.Body.String(), noSandbox)
			assert.Equal(t, v1alpha1.ReasonSandboxRequired, reason)
			assert.Equal(t, noSandbox, message)
			all, err := s.providers["container"].Provider.List(t.Context())
			require.NoError(t, err)
			assert.Empty(t, all)

			// The place runs it once its provider has a sandbox again.
			kept.opts.UnsandboxedProvider = ""
			s.providers["container"].Unsandboxed = false
			acquired(t, s, place, key)
		})
	}
}
