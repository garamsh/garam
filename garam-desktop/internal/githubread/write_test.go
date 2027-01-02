package githubread_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/githubread"
	"github.com/garamsh/garam/garam-desktop/internal/githubread/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

var (
	first  = strings.Repeat("a", 40)
	second = strings.Repeat("b", 40)
	third  = strings.Repeat("c", 40)
)

// daemon records what it was asked to fetch and push, and moves the
// branch of the fake as a push does.
type daemon struct {
	g       *github
	fetches []githubread.Fetch
	pushes  []githubread.Push
	tokens  []string
	err     error
}

func (d *daemon) FetchGitHub(
	_ context.Context, _ string, f githubread.Fetch, token string,
) (githubread.Fetched, error) {
	d.fetches, d.tokens = append(d.fetches, f), append(d.tokens, token)
	return githubread.Fetched{DefaultBranch: "main"}, d.err
}

func (d *daemon) PushGitHub(
	_ context.Context, _ string, p githubread.Push, token string,
) (githubread.Pushed, error) {
	d.pushes, d.tokens = append(d.pushes, p), append(d.tokens, token)
	if d.err != nil {
		return githubread.Pushed{}, d.err
	}
	d.g.at(p.Branch, p.Commit)
	return githubread.Pushed{Branch: p.Branch, Commit: p.Commit}, nil
}

// at puts GitHub's branch at commit, unprotected and under no rule.
func (g *github) at(branch, commit string) {
	g.set(func() {
		g.rest["/repos/O/R/git/ref/heads/"+branch] = object{
			"ref": "refs/heads/" + branch, "object": object{"type": "commit", "sha": commit},
		}
		g.rest["/repos/O/R/branches/"+branch] = object{"protected": false}
		g.rest["/repos/O/R/rules/branches/"+branch] = []object{}
	})
}

// sent is a write GitHub was sent.
type sent struct {
	method, path string
	body         map[string]any
}

// takes has GitHub answer path with status, and keeps what it was sent.
func (g *github) takes(into *[]sent, path string, status int) {
	g.set(func() {
		g.answers[path] = func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				_ = json.NewEncoder(w).Encode(object{"node_id": "PR_1", "number": 7})
				return
			}
			got := sent{method: r.Method, path: r.URL.Path}
			data, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(data, &got.body)
			*into = append(*into, got)
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"number":12,"message":"words of another's"}`)
		}
	})
}

// writable is a hub whose owner picked o/r, whose default branch is main,
// and gave GitHub to mira alone.
func writable(t *testing.T) (*github, githubread.Service, *daemon) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	g := &github{
		id: home, may: map[string]string{"alice": "admin", "mallory": "read"},
		rest:    map[string]any{"/repos/O/R": object{"id": home, "full_name": "O/R", "default_branch": "main"}},
		answers: map[string]http.HandlerFunc{},
	}
	server := httptest.NewServer(g)
	t.Cleanup(server.Close)
	d := &daemon{g: g}
	s := githubread.NewService(sqlite.New(db), signedIn{},
		func(_ context.Context, bot, _ string) (bool, error) { return bot == "mira", nil }, server.URL, time.Now,
		githubread.WithTransfers(d))
	require.NoError(t, pick(s, t.Context(), githubread.Pick{Repository: "o/r"}))
	return g, s, d
}

func push(s githubread.Service, t *testing.T, branch, commit, replaces string) error {
	t.Helper()
	_, err := s.Push(t.Context(), "mira", githubread.Push{
		Repository: "o/r", Folder: "r", Branch: branch, Commit: commit, Replaces: replaces,
	})
	return err
}

func TestPush_ForcesOnlyABranchTheBotMadeAndNobodyMoved(t *testing.T) {
	g, s, d := writable(t)

	require.NoError(t, push(s, t, "mine", first, ""), "makes it")
	require.NoError(t, push(s, t, "mine", second, first), "forces its own")
	assert.Equal(t, first, d.pushes[1].Replaces)
	assert.Equal(t, "token", d.tokens[1])

	assert.Error(t, push(s, t, "mine", third, first), "not the commit it is at")
	g.at("mine", third)
	assert.Error(t, push(s, t, "mine", first, third), "another moved it")
	require.NoError(t, push(s, t, "mine", first, ""), "moving it forward is no force")
	assert.Error(t, push(s, t, "mine", second, first), "what another put there stays theirs")

	g.at("theirs", first)
	require.NoError(t, push(s, t, "theirs", second, ""))
	assert.Error(t, push(s, t, "theirs", third, second), "a branch it did not make")
	assert.Len(t, d.pushes, 4)
}

func TestPush_ForcesNoProtectedBranch(t *testing.T) {
	for name, change := range map[string]func(g *github){
		"protected": func(g *github) { g.rest["/repos/O/R/branches/mine"] = object{"protected": true} },
		"under a rule": func(g *github) {
			g.rest["/repos/O/R/rules/branches/mine"] = []object{{"type": "non_fast_forward"}}
		},
		"not said to be protected or not": func(g *github) { g.rest["/repos/O/R/branches/mine"] = object{} },
		"with rules that are not read": func(g *github) {
			g.answers["/repos/O/R/rules/branches/mine"] = func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadGateway)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			g, s, d := writable(t)
			require.NoError(t, push(s, t, "mine", first, ""))
			g.set(func() { change(g) })

			assert.Error(t, push(s, t, "mine", second, first))
			assert.Len(t, d.pushes, 1)
		})
	}
}

func TestPush_ChangesNeitherTheDefaultBranchNorAQueues(t *testing.T) {
	g, s, d := writable(t)
	g.at("main", first)

	assert.Error(t, push(s, t, "main", second, ""))
	assert.Error(t, push(s, t, "main", second, first))
	assert.Error(t, push(s, t, "gh-readonly-queue/main/pr-7-"+first, second, ""))
	assert.Error(t, push(s, t, "refs/heads/main", second, ""))
	assert.Empty(t, d.pushes)
}

// A push whose end was not heard of may have been made, so the branch is
// the bot's own where it is at the commit of that push, and else not.
func TestPush_KeepsTheBranchOfAPushThatWasNotSaid(t *testing.T) {
	for name, c := range map[string]struct {
		at   string
		owns bool
	}{"made": {at: first, owns: true}, "another's is there": {at: third}} {
		t.Run(name, func(t *testing.T) {
			g, s, d := writable(t)
			d.err = githubread.ErrUnsettled
			require.ErrorIs(t, push(s, t, "mine", first, ""), githubread.ErrUnsettled)
			g.at("mine", c.at)
			d.err = nil

			assert.Equal(t, c.owns, push(s, t, "mine", second, c.at) == nil)
		})
	}
}

// refuses has GitHub refuse the question of path, as a plan with no rules
// does.
func (g *github) refuses(path string) {
	g.set(func() {
		g.answers[path] = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }
	})
}

func TestPush_ForwardPassesNoProtection(t *testing.T) {
	const branch, rules = "/repos/O/R/branches/release", "/repos/O/R/rules/branches/release"
	ruleSet := object{"protected": true, "protection": object{"enabled": false}}
	kept := []object{{"type": "deletion"}, {"type": "non_fast_forward"}}
	for name, c := range map[string]struct {
		change func(g *github)
		goes   bool
	}{
		"protected": {change: func(g *github) { g.rest[branch] = object{"protected": true} }},
		"protected itself, beside a rule": {change: func(g *github) {
			g.rest[branch], g.rest[rules] = object{"protected": true, "protection": object{"enabled": true}}, kept
		}},
		"under a rule set that a push passes": {goes: true, change: func(g *github) {
			g.rest[branch], g.rest[rules] = ruleSet, kept
		}},
		"under a rule set that shows no rule": {change: func(g *github) { g.rest[branch] = ruleSet }},
		"under another rule": {change: func(g *github) {
			g.rest[branch], g.rest[rules] = ruleSet, []object{{"type": "deletion"}, {"type": "pull_request"}}
		}},
		"under a rule, said not to be protected": {change: func(g *github) {
			g.rest[rules] = []object{{"type": "required_status_checks"}}
		}},
		"with rules in more than one page": {change: func(g *github) {
			g.answers[rules] = func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Link", `<https://api.github.com/x?page=2>; rel="next"`)
				_, _ = io.WriteString(w, "[]")
			}
		}},
		"with rules that are not shown": {goes: true, change: func(g *github) {
			g.answers[rules] = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }
		}},
		"protected, with rules that are not shown": {change: func(g *github) {
			g.rest[branch] = object{"protected": true, "protection": object{"enabled": false}}
			g.answers[rules] = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }
		}},
		"with rules that are not read": {change: func(g *github) {
			g.answers[rules] = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }
		}},
	} {
		t.Run(name, func(t *testing.T) {
			g, s, d := writable(t)
			g.at("release", first)
			g.set(func() { c.change(g) })

			assert.Equal(t, c.goes, push(s, t, "release", second, "") == nil)
			assert.Equal(t, c.goes, len(d.pushes) == 1)
		})
	}
}

func TestPush_MakesNoBranchThatARuleKeeps(t *testing.T) {
	g, s, d := writable(t)
	g.set(func() { g.rest["/repos/O/R/rules/branches/new"] = []object{{"type": "creation"}} })

	assert.Error(t, push(s, t, "new", first, ""))
	assert.Empty(t, d.pushes)

	g.refuses("/repos/O/R/rules/branches/other")
	assert.NoError(t, push(s, t, "other", first, ""), "a plan with no rules keeps none")
}

func TestPush_SaysWhyARepositoryWithoutRulesIsNotForced(t *testing.T) {
	g, s, _ := writable(t)
	require.NoError(t, push(s, t, "mine", first, ""))
	g.refuses("/repos/O/R/rules/branches/mine")

	assert.ErrorContains(t, push(s, t, "mine", second, first), "rules of that branch")
}

func TestControlRun_RunsAgainOnlyWhatReleasesNothing(t *testing.T) {
	const run = "/repos/O/R/actions/runs/9"
	for name, c := range map[string]struct {
		event, branch string
		tagged, goes  bool
	}{
		"of a pull request":               {event: "pull_request", branch: "topic", goes: true},
		"of a push to a branch":           {event: "push", branch: "topic", goes: true},
		"of a push to the default branch": {event: "push", branch: "main"},
		"of a push of a tag":              {event: "push", branch: "v1.0"},
		"of a name that a tag has too":    {event: "push", branch: "topic", tagged: true},
		"of a release":                    {event: "release", branch: "topic"},
		"of a start by hand":              {event: "workflow_dispatch", branch: "topic"},
		"of a schedule":                   {event: "schedule", branch: "topic"},
		"of an event that is not said":    {branch: "topic"},
	} {
		t.Run(name, func(t *testing.T) {
			g, s, _ := writable(t)
			var got []sent
			g.takes(&got, run+"/rerun", http.StatusCreated)
			g.takes(&got, run+"/rerun-failed-jobs", http.StatusCreated)
			g.takes(&got, run+"/cancel", http.StatusAccepted)
			g.at("topic", first)
			g.at("main", first)
			g.set(func() {
				g.rest[run] = object{"event": c.event, "head_branch": c.branch}
				if c.tagged {
					g.rest["/repos/O/R/git/ref/tags/topic"] = object{"ref": "refs/tags/topic"}
				}
			})

			for _, action := range []string{githubread.RerunAll, githubread.RerunFailed} {
				_, err := s.ControlRun(t.Context(), "mira", githubread.RunControl{Repository: "o/r", Run: 9, Action: action})
				assert.Equal(t, c.goes, err == nil, err)
			}
			assert.Equal(t, c.goes, len(got) == 2)

			_, err := s.ControlRun(t.Context(), "mira", githubread.RunControl{
				Repository: "o/r", Run: 9, Action: githubread.CancelRun,
			})
			assert.NoError(t, err, "any run is cancelled")
		})
	}
}

func TestFetch_BringsOnlyBranchesThatMayBeRead(t *testing.T) {
	g, s, d := writable(t)
	fetch := func(branches ...string) error {
		_, err := s.Fetch(t.Context(), "mira", githubread.Fetch{Repository: "o/r", Folder: "r", Branches: branches})
		return err
	}
	g.list = object{"associatedPullRequests": nodes()}

	require.NoError(t, fetch("main", "dev"))
	assert.Equal(t, []string{"main", "dev"}, d.fetches[0].Branches)
	assert.Equal(t, "O/R", d.fetches[0].Repository)

	g.set(func() { g.list = object{"associatedPullRequests": nodes(pull("mallory", "t", home))} })
	assert.Error(t, fetch("dev"), "a pull request of one who may not write is from it")
	assert.Error(t, fetch("gh-readonly-queue/main/pr-7-"+first))
	assert.Error(t, fetch())
	assert.Len(t, d.fetches, 1)
}

func TestWrites_AreMadeOnlyToThePickedRepositoryByABotGivenGitHub(t *testing.T) {
	g, s, _ := writable(t)
	var got []sent
	g.takes(&got, "/repos/O/R/issues/7/comments", http.StatusCreated)
	comment := func(bot, repository string) error {
		_, err := s.Comment(t.Context(), bot, githubread.Comment{Repository: repository, Number: 7, Body: "done"})
		return err
	}

	require.NoError(t, comment("mira", "o/r"))
	assert.Error(t, comment("noor", "o/r"), "not given GitHub")
	assert.Error(t, comment("mira", "o/other"), "not picked")
	g.set(func() {
		g.rest["/repos/O/R"] = object{"id": home + 1, "full_name": "O/R", "default_branch": "main"}
	})
	assert.Error(t, comment("mira", "o/r"), "the name leads to another repository")

	assert.Equal(t, []sent{{
		method: http.MethodPost, path: "/repos/O/R/issues/7/comments", body: map[string]any{"body": "done"},
	}}, got)
}

func TestWrites_SendWhatWasAskedAndAnswerNoWordOfGitHubs(t *testing.T) {
	g, s, _ := writable(t)
	var got []sent
	for _, path := range []string{
		"/repos/O/R/pulls", "/repos/O/R/issues", "/repos/O/R/pulls/7/reviews", "/repos/O/R/actions/runs/9/rerun-failed-jobs",
	} {
		g.takes(&got, path, http.StatusCreated)
	}
	g.set(func() { g.rest["/repos/O/R/actions/runs/9"] = object{"event": "pull_request"} })
	title := "T"

	made, err := s.WritePull(t.Context(), "mira", githubread.PullWrite{
		Repository: "o/r", Title: &title, Head: "h", Base: "main",
	})
	require.NoError(t, err)
	assert.Equal(t, githubread.Written{Number: 12, URL: "https://github.com/O/R/pull/12"}, made)
	made, err = s.WriteIssue(t.Context(), "mira", githubread.IssueWrite{Repository: "o/r", Title: &title})
	require.NoError(t, err)
	assert.Equal(t, "https://github.com/O/R/issues/12", made.URL)
	_, err = s.Review(t.Context(), "mira", githubread.Review{
		Repository: "o/r", Number: 7, Verdict: githubread.ChangesRequested, Commit: first, Body: "B",
		Lines: []githubread.LineComment{{Path: "a.go", Line: 3, Body: "no"}},
	})
	require.NoError(t, err)
	_, err = s.ControlRun(t.Context(), "mira", githubread.RunControl{
		Repository: "o/r", Run: 9, Action: githubread.RerunFailed,
	})
	require.NoError(t, err)

	require.Len(t, got, 4)
	assert.Equal(t, map[string]any{"title": "T", "head": "h", "base": "main"}, got[0].body)
	assert.Equal(t, "REQUEST_CHANGES", got[2].body["event"])
	assert.Equal(t, first, got[2].body["commit_id"])
}

// An approval is a heavy write, and a head with an owner is another
// repository's.
func TestWrites_RefuseWhatTheyDoNotMake(t *testing.T) {
	g, s, _ := writable(t)
	var got []sent
	g.takes(&got, "/repos/O/R/pulls", http.StatusCreated)
	g.takes(&got, "/repos/O/R/pulls/7/reviews", http.StatusCreated)
	title := "T"

	for _, verdict := range []string{"approve", "APPROVE", ""} {
		_, err := s.Review(t.Context(), "mira", githubread.Review{
			Repository: "o/r", Number: 7, Verdict: verdict, Commit: first, Body: "B",
		})
		assert.Error(t, err, verdict)
	}
	_, err := s.WritePull(t.Context(), "mira", githubread.PullWrite{
		Repository: "o/r", Title: &title, Head: "mallory:h", Base: "main",
	})

	assert.Error(t, err)
	assert.Empty(t, got)
}

func TestWrites_SayWhetherAWriteMayHaveBeenMade(t *testing.T) {
	for status, unsettled := range map[int]bool{
		http.StatusInternalServerError: true, http.StatusBadGateway: true,
		http.StatusUnprocessableEntity: false, http.StatusForbidden: false, http.StatusNotFound: false,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			g, s, _ := writable(t)
			var got []sent
			g.takes(&got, "/repos/O/R/issues/7/comments", status)

			_, err := s.Comment(t.Context(), "mira", githubread.Comment{Repository: "o/r", Number: 7, Body: "b"})

			require.Error(t, err)
			assert.Equal(t, unsettled, errors.Is(err, githubread.ErrUnsettled), err)
			assert.NotContains(t, err.Error(), "words of another's")
			assert.Len(t, got, 1, "a write is sent once")
		})
	}
}

// A change of several steps that stops part way is not one that was not
// made.
func TestWritePull_SaysAPartWasMade(t *testing.T) {
	g, s, _ := writable(t)
	var got []sent
	g.takes(&got, "/repos/O/R/pulls/7", http.StatusOK)
	g.takes(&got, "/repos/O/R/issues/7/labels", http.StatusUnprocessableEntity)
	title := "T"

	_, err := s.WritePull(t.Context(), "mira", githubread.PullWrite{
		Repository: "o/r", Number: 7, Title: &title, Labels: &[]string{"x"},
	})

	require.ErrorIs(t, err, githubread.ErrUnsettled)
	assert.Len(t, got, 2)
}

func TestPush_OwnOnlyMovesNoOtherBranch(t *testing.T) {
	g, s, d := writable(t)
	only := func(branch, commit string) error {
		_, err := s.Push(t.Context(), "mira", githubread.Push{
			Repository: "o/r", Folder: "r", Branch: branch, Commit: commit, OwnOnly: true,
		})
		return err
	}
	g.at("theirs", first)

	assert.Error(t, only("theirs", second))
	assert.Empty(t, d.pushes)

	require.NoError(t, only("new", first))
	g.at("new", first)
	require.NoError(t, only("new", second))
	g.at("new", third)
	assert.Error(t, only("new", first), "another moved it")
}

// What was judged of one repository reaches no other that its name was
// picked again for.
func TestOf_ReachesTheRepositoryOfThatNumberAlone(t *testing.T) {
	g, s, _ := writable(t)
	var got []sent
	g.takes(&got, "/repos/O/R/issues/7/comments", http.StatusCreated)
	comment := githubread.Comment{Repository: "o/r", Number: 7, Body: "done"}
	id, err := s.Identify(t.Context(), "mira", "o/r")
	require.NoError(t, err)

	_, err = s.Comment(githubread.Of(t.Context(), id+1), "mira", comment)
	require.Error(t, err)
	assert.Empty(t, got)
	_, err = s.Comment(githubread.Of(t.Context(), id), "mira", comment)

	require.NoError(t, err)
	assert.Len(t, got, 1)
}
