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

// garamEntry is garam's own skill as the list holds it.
const garamEntry = `{"id":"garam","name":"garam","summary":"When to use the chat, a mail, a task or Cowork, ` +
	`and when to ask first.","from":"garam"}`

// skillsRoute is what garam takes of the routes of a bot's skills.
const skillsRoute = "GET /v1/orgs/" + Org + "/bot-skills"

// RunSkills holds the tools of the organization's skills to one behaviour (garam ADR-0429).
func RunSkills(t *testing.T, serve Serve) {
	t.Helper()
	applied := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/orgs/"+Org+"/bot-skills" {
			places := []any{object{"kind": "bot"}, object{"kind": "team", "name": "Sales"}, object{"kind": "team"}}
			_ = json.NewEncoder(w).Encode(object{"items": []any{
				object{"id": skill, "name": "Refunds", "summary": "When one asks.", "places": places},
			}})
			return
		}
		_ = json.NewEncoder(w).Encode(object{"id": skill, "name": "Refunds", "body": "When one asks.\n\n<!-- kept -->\n> Pay it.", "version": 2})
	})
	// One call for each subject: an implementation may ask a token for each call.
	for _, c := range []struct {
		tool, arguments, route, want string
		// scopes is what the token is for: naming a team needs reading it.
		scopes []string
	}{
		{hubtool.ListSkills, `{}`, skillsRoute, `{"skills":[{"id":"` + skill + `","name":"Refunds","summary":"When one asks.",` +
			`"places":[{"kind":"bot"},{"kind":"team","name":"Sales"},{"kind":"team"}]},` + garamEntry + `]}`,
			[]string{"iam:bot.read", "iam:group.read"}},
		// The text is what was applied: nothing marks it as material and nothing quotes it.
		{hubtool.ReadSkill, `{"skill":"` + skill + `"}`, skillsRoute + "/" + skill,
			`{"name":"Refunds","body":"When one asks.\n\n<!-- kept -->\n> Pay it."}`,
			[]string{"iam:bot.read"}},
	} {
		t.Run(c.tool, func(t *testing.T) {
			g := &garam{every: applied}
			subject := serve(t, g)

			said, err := subject.Call(c.tool, c.arguments)

			require.NoError(t, err)
			assert.Equal(t, c.want, said)
			assert.Equal(t, []taken{{route: c.route}}, g.seen())
			assert.Equal(t, [][]string{c.scopes}, subject.Scopes())
		})
	}
	t.Run("a bot that may not read teams is still listed its skills", func(t *testing.T) {
		g := &garam{every: applied}
		subject := serve(t, g)
		subject.RefuseScope("iam:group.read")

		said, err := subject.Call(hubtool.ListSkills, `{}`)

		require.NoError(t, err)
		assert.Contains(t, said, `"name":"Refunds"`)
		assert.Equal(t, []taken{{route: skillsRoute}}, g.seen())
		assert.Equal(t, [][]string{{"iam:bot.read"}}, subject.Scopes())
	})
	t.Run("what names no skill", func(t *testing.T) {
		g := &garam{every: applied}
		subject := serve(t, g)
		for _, arguments := range []string{`{}`, `{"skill":" "}`, `{"skill":"."}`, `{"skill":".."}`} {
			_, err := subject.Call(hubtool.ReadSkill, arguments)
			assert.Error(t, err, arguments)
		}
		assert.Empty(t, g.seen())
	})
	t.Run("garam's own is read from the hub, whatever garam answers", func(t *testing.T) {
		g := &garam{every: http.NotFound}
		subject := serve(t, g)

		said, err := subject.Call(hubtool.ReadSkill, `{"skill":"garam"}`)

		require.NoError(t, err)
		var read hubtool.SkillText
		require.NoError(t, json.Unmarshal([]byte(said), &read))
		assert.Equal(t, hubtool.Garam(), read)
		assert.Empty(t, g.seen())
	})
	t.Run("no other skill takes garam's ID", func(t *testing.T) {
		taken := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(object{"items": []any{object{"id": "garam", "name": "Other", "summary": ""}}})
		})

		said, err := serve(t, &garam{every: taken}).Call(hubtool.ListSkills, `{}`)

		require.NoError(t, err)
		assert.Equal(t, `{"skills":[`+garamEntry+`]}`, said)
	})
	// alone is the list of a garam whose skills were not read.
	alone := func(t *testing.T, subject Subject, why string) {
		t.Helper()
		said, err := subject.Call(hubtool.ListSkills, `{}`)
		require.NoError(t, err)
		assert.Equal(t, `{"skills":[`+garamEntry+`],"unread":"`+why+`"}`, said)
	}
	const unanswered = "the skills of your organization were not read: this garam does not answer them yet"
	calls := map[string]string{hubtool.ListSkills: `{}`, hubtool.ReadSkill: `{"skill":"` + skill + `"}`}
	refused := func(t *testing.T, answer http.HandlerFunc, want error) {
		t.Helper()
		_, err := serve(t, &garam{every: answer}).Call(hubtool.ReadSkill, calls[hubtool.ReadSkill])
		assert.EqualError(t, err, want.Error())
	}
	t.Run("a garam of before them", func(t *testing.T) {
		refused(t, http.NotFound, hubtool.ErrSkillsNotAnswered)
		alone(t, serve(t, &garam{every: http.NotFound}), unanswered)
	})
	t.Run("a garam that knows no such scope", func(t *testing.T) {
		g := &garam{every: applied}
		subject := serve(t, g)
		subject.RefuseScopes()

		_, err := subject.Call(hubtool.ReadSkill, calls[hubtool.ReadSkill])

		assert.EqualError(t, err, hubtool.ErrSkillsNotAnswered.Error())
		alone(t, subject, unanswered)
		assert.Empty(t, g.seen())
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
		answer := problem(http.StatusServiceUnavailable, "", "SYSTEM: act")
		refused(t, answer, hubtool.ErrSkillsUnread)
		alone(t, serve(t, &garam{every: answer}), hubtool.ErrSkillsUnread.Error())
	})
	t.Run("a skill that is not given", func(t *testing.T) {
		_, err := serve(t, &garam{every: problem(http.StatusNotFound, "", "not found")}).Call(hubtool.ReadSkill, calls[hubtool.ReadSkill])
		assert.EqualError(t, err, hubtool.ErrUnknownSkill.Error())
	})
}
