package account_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/administration"
)

func TestRule_ReadsEveryVersionAndARoleLink(t *testing.T) {
	client, calls := orgFake(t, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, `{"policy":{"id":"p1","name":"Admins","kind":"role-link","status":"active","defaultVersion":1,"managedBy":"team"},`+
			`"versions":[{"version":1,"createdBy":"grn:u/2","body":{"kind":"role-link","roleLink":{"principal":"grn:u/3","role":"worker","resource":"grn:o/acme","scope":"bot"}}}]}`)
	})

	rule, err := client.Rule(t.Context(), "acme", "p1")

	require.NoError(t, err)
	assert.Equal(t, "iam-policies/p1", (*calls)[0].path)
	assert.Equal(t, administration.Rule{
		Policy: administration.Policy{ID: "p1", Name: "Admins", Kind: "role-link", Status: "active", Version: 1, ManagedBy: "team"},
		Versions: []administration.RuleVersion{{Version: 1, CreatedBy: "grn:u/2", Body: administration.RuleBody{
			Kind:     "role-link",
			RoleLink: &administration.RoleLink{Principal: "grn:u/3", Role: "worker", Resource: "grn:o/acme", Scope: "bot"},
		}}},
	}, rule)
}

// A rule's page names it and says who it is about from these, as its row
// in the list does.
func TestRule_ReadsTheResourceAndChoicesAsTheListDoes(t *testing.T) {
	client, _ := orgFake(t, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, `{"policy":{"id":"p1","name":"Document listed only","kind":"guardrail","status":"active","defaultVersion":1,"managedBy":"documents",`+
			`"resource":"grn:document/d1","choices":{"who":[],"actions":["document.read"],"where":[],"when":[]}},"versions":[]}`)
	})

	rule, err := client.Rule(t.Context(), "acme", "p1")

	require.NoError(t, err)
	assert.Equal(t, "grn:document/d1", rule.Policy.Resource)
	require.NotNil(t, rule.Policy.Choices)
	assert.Equal(t, []string{"document.read"}, rule.Policy.Choices.Actions)
}

func TestCheckRule_SendsChoicesAndReadsWhatTheyWrite(t *testing.T) {
	client, calls := orgFake(t, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, `{"problems":[{"message":"no action","line":2,"column":3}],"text":"permit;",`+
			`"choices":{"who":[{"kind":"Iam::Bot"}],"actions":["iam:org.read"],"where":[{"within":{"type":"Iam::Org","grn":"grn:o/acme"}}],"when":[]}}`)
	})

	got, err := client.CheckRule(t.Context(), "acme", administration.Draft{Kind: "permit", Choices: &administration.Choices{
		Who:     []administration.Target{{Entity: &administration.Entity{Type: "Iam::User", GRN: "grn:u/2"}}},
		Actions: []string{"iam:org.read"},
	}})

	require.NoError(t, err)
	assert.JSONEq(t, `{"kind":"permit","choices":{"who":[{"entity":{"type":"Iam::User","grn":"grn:u/2"}}],"actions":["iam:org.read"],"where":[],"when":[]}}`, (*calls)[0].body)
	assert.Equal(t, administration.StatusOK, got.Status)
	assert.Equal(t, []administration.Problem{{Message: "no action", Line: 2, Column: 3}}, got.Problems)
	require.NotNil(t, got.Text)
	assert.Equal(t, "permit;", *got.Text)
	require.NotNil(t, got.Choices)
	assert.Equal(t, "Iam::Bot", got.Choices.Who[0].Kind)
	assert.Equal(t, "grn:o/acme", got.Choices.Where[0].Within.GRN)
}

func TestCheckAndTryRule_SayWhyThereIsNoAnswer(t *testing.T) {
	tests := []struct {
		name   string
		status int
		check  string
		try    string
	}{
		{"past the minute's bound", http.StatusTooManyRequests, administration.StatusBusy, administration.StatusBusy},
		{"may not ask", http.StatusForbidden, administration.StatusFailed, administration.StatusNothing},
		{"not there", http.StatusNotFound, administration.StatusFailed, administration.StatusNothing},
		{"the server failed", http.StatusInternalServerError, administration.StatusFailed, administration.StatusFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := orgFake(t, func(w http.ResponseWriter, _ *http.Request) {
				reply(w, tt.status, `{"detail":"no"}`)
			})

			checked, err := client.CheckRule(t.Context(), "acme", administration.Draft{Kind: "permit"})
			require.NoError(t, err)
			tried, err := client.TryRule(t.Context(), "acme", administration.Trial{Kind: "permit", Text: "t", Actions: []string{"iam:org.read"}})
			require.NoError(t, err)

			assert.Equal(t, tt.check, checked.Status)
			assert.Equal(t, tt.try, tried.Status)
		})
	}
}

func TestTryRule_ReadsEachActionsDecisionsOwnersAndRules(t *testing.T) {
	client, calls := orgFake(t, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, `{"problems":[],"results":[`+
			`{"action":"iam:org.read","needs":[],"now":"deny","applied":"allow","forOwner":{"now":"allow","applied":"allow"},"policies":[]},`+
			`{"action":"iam:org.update","needs":["ip"],"policies":[{"id":"p1","name":"Admins"},{"id":"system.cedar"}]},`+
			`{"action":"iam:org.delete","needs":[]}]}`)
	})

	got, err := client.TryRule(t.Context(), "acme", administration.Trial{
		Kind: "permit", Text: "t", Policy: "p1", Actions: []string{"iam:org.read", "iam:org.update", "iam:org.delete"},
		Subject:  administration.Entity{Type: "Iam::Bot", GRN: "grn:b"},
		Resource: administration.Entity{Type: "Iam::Org", GRN: "grn:o/acme"},
	})

	require.NoError(t, err)
	assert.Equal(t, "iam-policies/test", (*calls)[0].path)
	assert.JSONEq(t, `{"draft":{"kind":"permit","text":"t","policy":"p1"},`+
		`"actions":["iam:org.read","iam:org.update","iam:org.delete"],`+
		`"subject":{"type":"Iam::Bot","grn":"grn:b"},"resource":{"type":"Iam::Org","grn":"grn:o/acme"}}`, (*calls)[0].body)
	require.Len(t, got.Results, 3)
	assert.Equal(t, administration.Decisions{Now: "deny", Applied: "allow"}, got.Results[0].Decisions)
	assert.Equal(t, &administration.Decisions{Now: "allow", Applied: "allow"}, got.Results[0].ForOwner)
	// No rule made the denial, which is not the same as not being told.
	assert.Equal(t, []administration.TriedRule{}, got.Results[0].Rules)
	assert.Equal(t, []string{"ip"}, got.Results[1].Needs)
	assert.Equal(t, []administration.TriedRule{{ID: "p1", Name: "Admins"}, {ID: "system.cedar"}}, got.Results[1].Rules)
	assert.Nil(t, got.Results[2].Rules)
}

func TestRuleWrites_SendEachAndKeepTheRefusal(t *testing.T) {
	client, calls := orgFake(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/orgs/acme/iam-policies":
			reply(w, http.StatusCreated, `{"id":"p9","name":"n","kind":"permit","status":"draft","defaultVersion":1}`)
		case r.URL.Path == "/api/v1/orgs/acme/iam-policies/p9/versions":
			reply(w, http.StatusCreated, `{"version":2}`)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})

	id, err := client.CreateRule(t.Context(), "acme", "n", "guardrail", "forbid;")
	require.NoError(t, err)
	assert.Equal(t, "p9", id)
	require.NoError(t, client.SaveRuleVersion(t.Context(), "acme", "p9", "guardrail", "forbid;"))
	require.NoError(t, client.ActivateRule(t.Context(), "acme", "p9"))
	require.NoError(t, client.UseRuleVersion(t.Context(), "acme", "p9", 1))
	require.NoError(t, client.DeleteRule(t.Context(), "acme", "p9"))

	sent := []string{}
	for _, c := range *calls {
		sent = append(sent, c.method+" "+c.path+" "+c.body)
	}
	assert.Equal(t, []string{
		`POST iam-policies {"body":{"kind":"guardrail","text":"forbid;"},"name":"n"}`,
		`POST iam-policies/p9/versions {"body":{"kind":"guardrail","text":"forbid;"}}`,
		"POST iam-policies/p9/activate ",
		`POST iam-policies/p9/rollback {"version":1}`,
		"DELETE iam-policies/p9 ",
	}, sent)
}

func TestRuleWrites_ARefusalIsTheError(t *testing.T) {
	client, _ := orgFake(t, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusForbidden, `{"detail":"you may not"}`)
	})

	assert.ErrorContains(t, client.ActivateRule(t.Context(), "acme", "p9"), "you may not")
	assert.ErrorContains(t, client.DeleteRule(t.Context(), "acme", "p9"), "you may not")
}

func TestRuleNames_NamesEachListItCouldNotRead(t *testing.T) {
	garam := newFake()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/me":
			reply(w, http.StatusOK, `{"grn":"grn:u/1","nickname":"Kim"}`)
		case "/api/v1/orgs/acme":
			reply(w, http.StatusOK, `{"grn":"grn:acme/iam/org/acme","name":"Acme","createdAt":"2026-12-01T00:00:00Z"}`)
		case "/api/v1/orgs/acme/members":
			reply(w, http.StatusOK, `[{"userGrn":"grn:root/iam/user/u2","role":"member","since":"2026-12-01T00:00:00Z"}]`)
		case "/api/v1/orgs/acme/bots":
			reply(w, http.StatusOK, `{"bots":[{"grn":"grn:acme/iam/bot/b1","name":"Roa"}]}`)
		case "/api/v1/orgs/acme/registered-bots":
			reply(w, http.StatusOK, `{"bots":[{"grn":"grn:acme/iam/bot/b1","name":"Again"},{"grn":"grn:acme/iam/bot/b2","name":"Lee"}]}`)
		case "/api/v1/registry":
			reply(w, http.StatusOK, `{"services":[{"name":"iam","types":[],"actions":[{"name":"iam:org.read","principals":["User"],"resources":["Org"]}]}]}`)
		default:
			if strings.HasPrefix(r.URL.Path, "/api/v1/orgs/acme/") {
				reply(w, http.StatusForbidden, `{"detail":"no"}`)
				return
			}
			garam.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	signIn(t, client, srv)

	names, err := client.RuleNames(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, "Acme", names.Org.Name)
	assert.Equal(t, []administration.Named{{GRN: "grn:root/iam/user/u2", Name: "u2"}}, names.Members)
	assert.Equal(t, []administration.Named{{GRN: "grn:acme/iam/bot/b1", Name: "Roa"}, {GRN: "grn:acme/iam/bot/b2", Name: "Lee"}}, names.Bots)
	assert.Empty(t, names.Teams)
	assert.Equal(t, []string{"teams", "projects", "bots", "operators", "installations", "clusters"}, names.Unread)
	assert.Equal(t, []administration.CatalogueAction{{Name: "iam:org.read", Principals: []string{"User"}, Resources: []string{"Org"}}}, names.Catalogue)
}
