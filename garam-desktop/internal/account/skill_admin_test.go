package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/lib/errorx"
)

// orgFake answers the paths under the organization acme by answer,
// keeps what it was asked, and answers everything else as garam does.
func orgFake(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) (*account.Client, *[]seatCall) {
	t.Helper()
	garam := newFake()
	calls := &[]seatCall{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/me" {
			reply(w, http.StatusOK, `{"grn":"grn:u/1","nickname":"Kim"}`)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/v1/orgs/acme/") {
			garam.ServeHTTP(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		*calls = append(*calls, seatCall{r.Method, strings.TrimPrefix(r.URL.Path, "/api/v1/orgs/acme/"), r.URL.Query().Encode(), string(body)})
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	signIn(t, client, srv)
	return client, calls
}

func skillsFake(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) (account.SkillAdmin, *[]seatCall) {
	t.Helper()
	client, calls := orgFake(t, answer)
	return account.SkillAdmin{Client: client}, calls
}

const applied = `{"id":"k1","name":"Review","summary":"How we review.","on":true,"page":"here","version":2,` +
	`"target":{"teams":["grn:acme/iam/group/dev"],"others":true},"changed":true,"changedBy":"grn:u/2","changedAt":"2026-12-03T00:00:00Z"}`

func TestSkillAdmin_ReadsEveryPageOfTheList(t *testing.T) {
	skills, _ := skillsFake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pageToken") == "" {
			reply(w, http.StatusOK, `{"mayApply":true,"items":[`+applied+`],"nextPageToken":"2"}`)
			return
		}
		reply(w, http.StatusOK, `{"mayApply":true,"items":[{"id":"k2","name":"Draft","summary":"","on":false,"page":"trash"}]}`)
	})

	list, err := skills.Skills(t.Context(), kim, "acme")

	require.NoError(t, err)
	assert.Equal(t, organization.SkillList{MayApply: true, Items: []organization.Skill{{
		ID: "k1", Name: "Review", Summary: "How we review.", On: true, Page: "here", Version: 2,
		Target:  &organization.SkillTarget{Teams: []string{"grn:acme/iam/group/dev"}, Others: true},
		Changed: true, ChangedBy: "grn:u/2", ChangedAt: "2026-12-03T00:00:00Z",
	}, {ID: "k2", Name: "Draft", Page: "trash"}}}, list)
}

func TestSkillAdmin_ReadsASkillItsVersionsAndWhatWaits(t *testing.T) {
	skills, _ := skillsFake(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/versions/1"):
			reply(w, http.StatusOK, `{"version":1,"name":"Review","summary":"s","body":"old","appliedBy":"grn:u/2","appliedAt":"2026-12-01T00:00:00Z"}`)
		case strings.Contains(r.URL.Path, "/seats/"):
			reply(w, http.StatusOK, `{"items":[{"skill":"k1","version":2,"name":"Review","body":"new","appliedBy":"grn:u/2","appliedAt":"2026-12-02T00:00:00Z",`+
				`"accepted":{"version":1,"name":"Review","body":"old"}}]}`)
		default:
			reply(w, http.StatusOK, strings.TrimSuffix(applied, "}")+
				`,"draft":{"name":"Review","summary":"s","body":"newer","pageVersion":7,"left":1},`+
				`"versions":[{"version":2,"appliedBy":"grn:u/2","appliedAt":"2026-12-02T00:00:00Z"}]}`)
		}
	})

	detail, err := skills.Skill(t.Context(), kim, "acme", "k1")
	require.NoError(t, err)
	old, err := skills.SkillVersion(t.Context(), kim, "acme", "k1", 1)
	require.NoError(t, err)
	waiting, err := skills.SeatSkills(t.Context(), kim, "acme", "s1")
	require.NoError(t, err)

	assert.Equal(t, "k1", detail.ID)
	assert.Equal(t, &organization.SkillDraft{Name: "Review", Summary: "s", Body: "newer", PageVersion: 7, Left: 1}, detail.Draft)
	assert.Equal(t, []organization.SkillApplied{{Version: 2, AppliedBy: "grn:u/2", AppliedAt: "2026-12-02T00:00:00Z"}}, detail.Versions)
	assert.Equal(t, organization.SkillText{Name: "Review", Summary: "s", Body: "old"}, old)
	assert.Equal(t, []organization.WaitingSkill{{
		Skill: "k1", Version: 2, Name: "Review", Body: "new", AppliedBy: "grn:u/2", AppliedAt: "2026-12-02T00:00:00Z",
		Accepted: &organization.AcceptedSkill{Version: 1, Name: "Review", Body: "old"},
	}}, waiting)
}

// The screens offer applying to whom the server answers versions, so
// the empty list of a skill never applied reaches them as a list.
func TestSkillAdmin_KeepsTheEmptyVersionsOfASkillNeverApplied(t *testing.T) {
	for name, answered := range map[string]string{
		"one who may apply": `,"versions":[]`,
		"one who may not":   ``,
	} {
		t.Run(name, func(t *testing.T) {
			skills, _ := skillsFake(t, func(w http.ResponseWriter, _ *http.Request) {
				reply(w, http.StatusOK, `{"id":"k1","name":"Review","summary":"","on":false,"page":"here"`+answered+`}`)
			})

			detail, err := skills.Skill(t.Context(), kim, "acme", "k1")
			require.NoError(t, err)
			sent, err := json.Marshal(detail)
			require.NoError(t, err)

			assert.Equal(t, answered != "", strings.Contains(string(sent), `"versions":[]`), string(sent))
			assert.Equal(t, answered != "", strings.Contains(string(sent), `"versions"`), string(sent))
		})
	}
}

func TestSkillAdmin_SendsEachStep(t *testing.T) {
	off, seen, version := false, 2, 1
	for name, step := range map[string]struct {
		do   func(t *testing.T, a account.SkillAdmin) error
		want seatCall
		code int
		body string
	}{
		"create": {
			do: func(t *testing.T, a account.SkillAdmin) error {
				id, err := a.CreateSkill(t.Context(), kim, "acme", "Review")
				assert.Equal(t, "k1", id)
				return err
			},
			want: seatCall{method: "POST", path: "skills", body: `{"title":"Review"}`},
			code: http.StatusCreated, body: applied,
		},
		"first apply": {
			do: func(t *testing.T, a account.SkillAdmin) error {
				return a.ApplySkill(t.Context(), kim, "acme", "k1", organization.SkillApplication{
					PageVersion: 7, Target: &organization.SkillTarget{All: true}})
			},
			want: seatCall{method: "POST", path: "skills/k1/versions", body: `{"pageVersion":7,"seen":0,"target":{"all":true}}`},
			code: http.StatusCreated, body: applied,
		},
		"switch off": {
			do: func(t *testing.T, a account.SkillAdmin) error {
				return a.ChangeSkill(t.Context(), kim, "acme", "k1", organization.SkillChange{On: &off})
			},
			want: seatCall{method: "PATCH", path: "skills/k1", body: `{"on":false}`},
			code: http.StatusOK, body: applied,
		},
		"take up a version": {
			do: func(t *testing.T, a account.SkillAdmin) error {
				return a.ChangeSkill(t.Context(), kim, "acme", "k1", organization.SkillChange{Seen: &seen, Version: &version})
			},
			want: seatCall{method: "PATCH", path: "skills/k1", body: `{"seen":2,"version":1}`},
			code: http.StatusOK, body: applied,
		},
		"choose teams": {
			do: func(t *testing.T, a account.SkillAdmin) error {
				return a.ChangeSkill(t.Context(), kim, "acme", "k1", organization.SkillChange{
					Seen: &seen, Target: &organization.SkillTarget{Teams: []string{}, Others: true}})
			},
			want: seatCall{method: "PATCH", path: "skills/k1", body: `{"seen":2,"target":{"teams":[]}}`},
			code: http.StatusOK, body: applied,
		},
		"choose teams keeping named bots": {
			do: func(t *testing.T, a account.SkillAdmin) error {
				return a.ChangeSkill(t.Context(), kim, "acme", "k1", organization.SkillChange{
					Seen: &seen, Target: &organization.SkillTarget{Bots: []string{"grn:acme/iam/bot/ada"}}})
			},
			want: seatCall{method: "PATCH", path: "skills/k1",
				body: `{"seen":2,"target":{"bots":["grn:acme/iam/bot/ada"],"teams":[]}}`},
			code: http.StatusOK, body: applied,
		},
		"remove": {
			do: func(t *testing.T, a account.SkillAdmin) error {
				return a.RemoveSkill(t.Context(), kim, "acme", "k1")
			},
			want: seatCall{method: "DELETE", path: "skills/k1"},
			code: http.StatusNoContent,
		},
		"accept": {
			do: func(t *testing.T, a account.SkillAdmin) error {
				return a.AcceptSeatSkill(t.Context(), kim, "acme", "s1", "k1", 2)
			},
			want: seatCall{method: "POST", path: "seats/s1/skills/acceptance", body: `{"items":[{"skill":"k1","version":2}]}`},
			code: http.StatusNoContent,
		},
	} {
		t.Run(name, func(t *testing.T) {
			skills, calls := skillsFake(t, func(w http.ResponseWriter, _ *http.Request) {
				reply(w, step.code, step.body)
			})

			require.NoError(t, step.do(t, skills))

			require.Len(t, *calls, 1)
			got := (*calls)[0]
			assert.Equal(t, step.want.method, got.method)
			assert.Equal(t, step.want.path, got.path)
			if step.want.body == "" {
				assert.Empty(t, got.body)
			} else {
				assert.JSONEq(t, step.want.body, got.body)
			}
		})
	}
}

func TestSkillAdmin_NamesTheRefusalTheScreensWord(t *testing.T) {
	for reason, want := range map[string]struct {
		status int
		extra  string
		code   string
		params map[string]string
	}{
		"skill.changed":     {status: http.StatusConflict, code: "organization.skill_changed"},
		"skill.too_many":    {status: http.StatusConflict, code: "organization.skill_too_many"},
		"skill.page_exists": {status: http.StatusConflict, code: "organization.skill_page_exists"},
		"skill.text":        {status: http.StatusBadRequest, extra: `,"line":4`, code: "organization.skill_line", params: map[string]string{"line": "4"}},
	} {
		t.Run(reason, func(t *testing.T) {
			skills, _ := skillsFake(t, func(w http.ResponseWriter, _ *http.Request) {
				reply(w, want.status, `{"title":"x","kind":"x","reason":"`+reason+`","detail":"no"`+want.extra+`}`)
			})

			err := skills.ApplySkill(t.Context(), kim, "acme", "k1", organization.SkillApplication{PageVersion: 1})

			code, params, ok := errorx.CodeOf(err)
			require.True(t, ok)
			assert.Equal(t, want.code, code)
			assert.Equal(t, want.params, params)
		})
	}
}

// A server from before the skills answers their route with no problem.
func TestSkillAdmin_TellsAServerWithoutSkillsApart(t *testing.T) {
	skills, _ := skillsFake(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })

	_, err := skills.Skills(t.Context(), kim, "acme")

	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "server.unsupported", code)
}

func TestSkillAdmin_AsksNothingForAnotherAccount(t *testing.T) {
	skills, calls := skillsFake(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	err := skills.AcceptSeatSkill(t.Context(), "grn:u/2", "acme", "s1", "k1", 2)

	assert.ErrorIs(t, err, organization.ErrOtherAccount)
	assert.Empty(t, *calls)
}

func TestOrgPages_KeepsTheSkillsPageAndWhatIsUnderIt(t *testing.T) {
	under := orgPage("s1", "s", "Review")
	reserved := func(id, value string) map[string]any {
		page := orgPage(id, "", value)
		page["reserved"] = value
		return page
	}
	pages := []any{reserved("m", "memory"), orgPage("m1", "m", "Note"), reserved("s", "skills"), under,
		reserved("z", "later"), orgPage("z1", "z", "Later")}
	for name, tree := range map[string]bool{"a server with the tree": true, "a server without": false} {
		t.Run(name, func(t *testing.T) {
			client, _ := orgFake(t, func(w http.ResponseWriter, r *http.Request) {
				var list []any
				switch {
				case strings.HasSuffix(r.URL.Path, "/page-tree") && tree:
					list = pages
				case strings.HasSuffix(r.URL.Path, "/page-tree"):
					http.NotFound(w, r)
					return
				case r.URL.Query().Get("parent") == "s":
					list = []any{under}
				case r.URL.Query().Get("parent") == "":
					list = []any{pages[0], pages[2], pages[4]}
				}
				body, err := json.Marshal(map[string]any{"pages": list})
				assert.NoError(t, err)
				reply(w, http.StatusOK, string(body))
			})

			got, err := client.OrgPages(t.Context(), "acme", false)

			require.NoError(t, err)
			require.ElementsMatch(t, []string{"/skills", "s/Review"}, titled(got.Pages))
			assert.Equal(t, "skills", got.Pages[0].Reserved)
		})
	}
}

func TestSkillAdmin_SaysWhetherTheServerTakesPublicSkills(t *testing.T) {
	for status, takes := range map[int]bool{
		http.StatusOK: true, http.StatusServiceUnavailable: true, http.StatusNotFound: false,
	} {
		garam := newFake()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/me":
				reply(w, http.StatusOK, `{"grn":"grn:u/1","nickname":"Kim"}`)
			case "/api/v1/public-skills":
				reply(w, status, `{"asOf":"2026-12-26T00:00:00Z","items":[]}`)
			default:
				garam.ServeHTTP(w, r)
			}
		}))
		t.Cleanup(srv.Close)
		getenv, _ := sessionEnvironment(t, srv.URL)
		client := fromEnvironment(t, getenv, newRing(true))
		signIn(t, client, srv)

		got, err := account.SkillAdmin{Client: client}.TakesPublic(t.Context(), kim)

		require.NoError(t, err, status)
		assert.Equal(t, takes, got, status)
	}
}

func TestSkillAdmin_AppliesAPublicSkill(t *testing.T) {
	status, answer := http.StatusCreated, applied
	skills, calls := skillsFake(t, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, status, answer)
	})
	of := organization.PublicAddition{
		Skill: "mail", Version: 3, SHA256: "abc", Language: "ko",
		Target: organization.SkillTarget{Teams: []string{"grn:acme/iam/group/dev"}},
	}

	require.NoError(t, skills.AddPublic(t.Context(), kim, "acme", of))

	require.Len(t, *calls, 1)
	assert.Equal(t, "skills/public", (*calls)[0].path)
	assert.JSONEq(t, `{"skill":"mail","version":3,"sha256":"abc","language":"ko",`+
		`"target":{"teams":["grn:acme/iam/group/dev"]}}`, (*calls)[0].body)

	status, answer = http.StatusConflict, `{"reason":"skill.exists"}`
	assert.ErrorIs(t, skills.AddPublic(t.Context(), kim, "acme", of), organization.ErrSkillExists)
}

func TestSkillAdmin_ReadsNoVersionButTheAcceptedOne(t *testing.T) {
	skills, _ := skillsFake(t, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, `{"name":"Review","summary":"s","body":"newer","version":3,"latest":3}`)
	})

	as, err := skills.SignedIn(t.Context())
	require.NoError(t, err)
	assert.Equal(t, kim, as.Account())

	unaccepted, err := as.Current(t.Context(), "acme", "k1", 2)
	require.Error(t, err)
	assert.Empty(t, unaccepted)

	got, err := as.Current(t.Context(), "acme", "k1", 3)
	require.NoError(t, err)
	assert.Equal(t, "newer", got.Body)
	got, err = as.Current(t.Context(), "acme", "k1", 0)
	require.NoError(t, err)
	assert.Equal(t, 3, got.Version)
}
