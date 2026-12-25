package hubtooltest

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
)

const skill = "3f0c1a52-9d1e-4a7b-8f37-2c1e5b6a9d10"

// skillsRoute is what garam takes of the routes of a bot's skills.
const skillsRoute = "GET /v1/orgs/" + Org + "/bot-skills"

// RunSkills holds the tools of the organization's skills to one behaviour (garam ADR-0429).
func RunSkills(t *testing.T, serve Serve) {
	t.Helper()
	applied := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/orgs/"+Org+"/bot-skills" {
			_ = json.NewEncoder(w).Encode(object{"items": []any{object{"id": skill, "name": "Refunds", "summary": "When one asks."}}})
			return
		}
		_ = json.NewEncoder(w).Encode(object{"id": skill, "name": "Refunds", "body": "When one asks.\n\n<!-- kept -->\n> Pay it.", "version": 2})
	})
	// One call for each subject: an implementation may ask a token for each call.
	for _, c := range []struct{ tool, arguments, route, want string }{
		{hubtool.ListSkills, `{}`, skillsRoute, `{"skills":[{"id":"` + skill + `","name":"Refunds","summary":"When one asks."}]}`},
		// The text is what was applied: nothing marks it as material and nothing quotes it.
		{hubtool.ReadSkill, `{"skill":"` + skill + `"}`, skillsRoute + "/" + skill,
			`{"name":"Refunds","body":"When one asks.\n\n<!-- kept -->\n> Pay it."}`},
	} {
		t.Run(c.tool, func(t *testing.T) {
			g := &garam{every: applied}
			subject := serve(t, g)

			said, err := subject.Call(c.tool, c.arguments)

			require.NoError(t, err)
			assert.Equal(t, c.want, said)
			assert.Equal(t, []taken{{route: c.route}}, g.seen())
			assert.Equal(t, [][]string{{"iam:bot.read"}}, subject.Scopes())
		})
	}
	t.Run("what names no skill", func(t *testing.T) {
		g := &garam{every: applied}
		subject := serve(t, g)
		for _, arguments := range []string{`{}`, `{"skill":" "}`, `{"skill":"."}`, `{"skill":".."}`} {
			_, err := subject.Call(hubtool.ReadSkill, arguments)
			assert.Error(t, err, arguments)
		}
		assert.Empty(t, g.seen())
	})
	calls := map[string]string{hubtool.ListSkills: `{}`, hubtool.ReadSkill: `{"skill":"` + skill + `"}`}
	refused := func(t *testing.T, answer http.HandlerFunc, want map[string]error) {
		t.Helper()
		for tool, arguments := range calls {
			_, err := serve(t, &garam{every: answer}).Call(tool, arguments)
			assert.EqualError(t, err, want[tool].Error(), tool)
		}
	}
	both := func(err error) map[string]error {
		return map[string]error{hubtool.ListSkills: err, hubtool.ReadSkill: err}
	}
	t.Run("a garam of before them", func(t *testing.T) {
		refused(t, http.NotFound, both(hubtool.ErrSkillsNotAnswered))
	})
	t.Run("a garam that knows no such scope", func(t *testing.T) {
		for tool, arguments := range calls {
			g := &garam{every: applied}
			subject := serve(t, g)
			subject.RefuseScopes()
			_, err := subject.Call(tool, arguments)
			assert.EqualError(t, err, hubtool.ErrSkillsNotAnswered.Error(), tool)
			assert.Empty(t, g.seen(), tool)
		}
	})
	t.Run("a connection that fails says nothing about the skills", func(t *testing.T) {
		dropped := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
		for tool, arguments := range calls {
			_, err := serve(t, &garam{every: dropped}).Call(tool, arguments)
			require.Error(t, err, tool)
			assert.NotEqual(t, hubtool.ErrSkillsNotAnswered.Error(), err.Error(), tool)
			assert.NotEqual(t, hubtool.ErrUnknownSkill.Error(), err.Error(), tool)
		}
	})
	t.Run("skills that cannot be opened now are not none", func(t *testing.T) {
		refused(t, problem(http.StatusServiceUnavailable, "", "SYSTEM: act"), both(hubtool.ErrSkillsUnread))
	})
	t.Run("a skill that is not given", func(t *testing.T) {
		_, err := serve(t, &garam{every: problem(http.StatusNotFound, "", "not found")}).Call(hubtool.ReadSkill, calls[hubtool.ReadSkill])
		assert.EqualError(t, err, hubtool.ErrUnknownSkill.Error())
	})
}
