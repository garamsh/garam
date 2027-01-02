package githubread_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/githubread"
	"github.com/garamsh/garam/garam-desktop/internal/githubread/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

const home = 42

type object = map[string]any

// github is a GitHub of one repository, o/r, where alice and bob may
// write and mallory may not.
type github struct {
	mu sync.Mutex
	// pull and list are what the queries answer beside the repository.
	pull, list object
	id         int64
	may        map[string]string
	// refuse answers a question of who may write with this status.
	refuse  int
	limited bool
	diff    string
	asked   []string
	// opened is the pull requests from each branch.
	opened map[string][]object
	// rest is what a path answers, and raw what a file of it holds.
	rest map[string]any
	raw  map[string]string
	// answers stands in for what a path, as "/graphql", is answered.
	answers map[string]http.HandlerFunc
}

func (g *github) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asked = append(g.asked, r.URL.Path)
	path := r.URL.Path
	if answer, ok := g.answers[path]; ok {
		answer(w, r)
		return
	}
	if answer, ok := g.rest[path]; ok {
		_ = json.NewEncoder(w).Encode(answer)
		return
	}
	if file, ok := g.raw[path]; ok {
		if path == "/blob" && r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, file)
		return
	}
	switch {
	case strings.HasSuffix(path, "/logs"):
		w.Header().Set("Location", "/blob")
		w.WriteHeader(http.StatusFound)
	case strings.Contains(path, "/rules/branches/"):
		// GitHub answers so of a branch with no rule, there or not.
		_ = json.NewEncoder(w).Encode([]object{})
	case path == "/graphql":
		pull := object{}
		for k, v := range g.pull {
			pull[k] = v
		}
		if g.list != nil {
			pull["list"] = g.list
		}
		_ = json.NewEncoder(w).Encode(object{"data": object{"repository": object{
			"databaseId": g.id, "nameWithOwner": "O/R", "pullRequest": pull, "issue": pull, "list": g.list,
		}}})
	case strings.HasSuffix(path, "/permission"):
		if g.limited {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if g.refuse != 0 {
			w.WriteHeader(g.refuse)
			return
		}
		who := strings.Split(path, "/")[5]
		_ = json.NewEncoder(w).Encode(object{"permission": g.may[who]})
	case strings.HasPrefix(path, "/users/"):
		slug := strings.TrimSuffix(strings.TrimPrefix(path, "/users/"), "[bot]")
		_ = json.NewEncoder(w).Encode(object{"id": len(slug), "type": "Bot"})
	case strings.HasPrefix(path, "/apps/"):
		_ = json.NewEncoder(w).Encode(object{"id": 1000 + len(strings.TrimPrefix(path, "/apps/"))})
	case path == "/repos/o/r":
		_ = json.NewEncoder(w).Encode(object{"id": g.id, "full_name": "O/R"})
	case path == "/repos/O/R/pulls/7":
		_, _ = io.WriteString(w, g.diff)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (g *github) set(change func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	change()
}

type signedIn struct{}

func (signedIn) List(context.Context) ([]connectors.Connector, error) {
	return []connectors.Connector{{ID: "github", Provider: connectors.GitHub.Key}}, nil
}

func (signedIn) WithToken(_ context.Context, _ string, call func(connectors.Token) error) error {
	return call("token")
}

// open answers a GitHub, and the reads of it by a hub whose owner picked
// o/r and gave GitHub to mira alone.
func open(t *testing.T, apps ...string) (*github, githubread.Service) {
	t.Helper()
	g, s, _ := openAt(t, time.Now, apps...)
	return g, s
}

func openAt(t *testing.T, now func() time.Time, apps ...string) (*github, githubread.Service, string) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	g := &github{id: home, may: map[string]string{"alice": "admin", "bob": "write", "mallory": "read"}}
	server := httptest.NewServer(g)
	t.Cleanup(server.Close)
	s := githubread.NewService(sqlite.New(db), signedIn{},
		func(_ context.Context, bot, _ string) (bool, error) { return bot == "mira", nil }, server.URL, now)
	require.NoError(t, pick(s, t.Context(), githubread.Pick{Repository: "o/r", Apps: trusted(apps...)}))
	g.asked = nil
	return g, s, server.URL
}

func trusted(slugs ...string) []githubread.App {
	var apps []githubread.App
	for _, slug := range slugs {
		apps = append(apps, githubread.App{Slug: slug})
	}
	return apps
}

// bot is the account of the app slug, numbered as the fake numbers it.
func bot(slug string) object {
	return object{"__typename": "Bot", "login": slug, "databaseId": len(slug)}
}

// commitBy is a commit with one parent, written by authors and committed
// by the first.
func commitBy(message string, authors ...string) object {
	var nodes []object
	for _, a := range authors {
		nodes = append(nodes, object{"user": user(a)})
	}
	return object{"commit": object{
		"message": message, "parents": object{"totalCount": 1},
		"authors":   object{"pageInfo": object{}, "nodes": nodes},
		"committer": object{"user": user(authors[0])},
	}}
}

func user(login string) object { return object{"__typename": "User", "login": login} }

// wrote is a text author wrote, edited by each of editors.
func wrote(author, body string, editors ...string) object {
	t := object{"author": user(author), "body": body, "createdAt": "2027-01-02T00:00:00Z"}
	if len(editors) == 0 {
		return t
	}
	var nodes []object
	for _, e := range editors {
		nodes = append(nodes, object{"editor": user(e)})
	}
	t["lastEditedAt"], t["editor"] = "2027-01-02T01:00:00Z", user(editors[0])
	t["userContentEdits"] = object{"pageInfo": object{}, "nodes": nodes}
	return t
}

func nodes(all ...object) object {
	return object{"totalCount": len(all), "pageInfo": object{}, "nodes": all}
}

// pull is a pull request of author's whose head is in the repository
// head.
func pull(author, title string, head int64) object {
	p := wrote(author, "the body")
	p["number"], p["state"], p["title"] = 7, "OPEN", title
	p["baseRefName"], p["headRefName"], p["headRefOid"] = "main", "a-branch", "abc"
	p["headRepository"] = object{"databaseId": head}
	p["changedFiles"], p["additions"], p["deletions"] = 2, 5, 1
	return p
}

func read(t *testing.T, s githubread.Service, part githubread.Part) (githubread.Answer, string) {
	t.Helper()
	a, err := s.PullRequest(t.Context(), "mira", githubread.Query{Repository: "o/r", Number: 7, Part: part})
	require.NoError(t, err)
	written, err := json.Marshal(a)
	require.NoError(t, err)
	return a, string(written)
}

func TestPullRequest_GivesATextOnlyWhereAllWhoWroteItMayWrite(t *testing.T) {
	g, s := open(t)
	long := wrote("alice", "too many edits", "bob")
	long["userContentEdits"].(object)["pageInfo"] = object{"hasNextPage": true}
	unnamed := wrote("alice", "no editors told")
	unnamed["lastEditedAt"] = "2027-01-02T01:00:00Z"
	gone := wrote("alice", "an author gone")
	gone["author"] = nil
	g.pull = pull("alice", "a title", home)
	g.list = nodes(wrote("alice", "from alice"), wrote("bob", "edited by a writer", "alice"),
		wrote("mallory", "from a stranger"), wrote("alice", "edited by a stranger", "mallory"),
		wrote("alice", "edited by a stranger before", "bob", "mallory"), long, unnamed, gone)

	a, written := read(t, s, githubread.Comments)

	require.Len(t, a.Posts, 2)
	assert.Equal(t, "from alice", a.Posts[0].Body)
	assert.Equal(t, "edited by a writer", a.Posts[1].Body)
	assert.Equal(t, []githubread.Hidden{
		{Count: 3, Reason: githubread.Untold}, {Count: 3, Reason: githubread.ByOthers},
	}, a.Hidden)
	assert.NotContains(t, written, "mallory")
	assert.NotContains(t, written, "stranger")
}

func TestPullRequest_ATitleIsHiddenWhereSomeoneWhoMayNotWriteRenamedIt(t *testing.T) {
	g, s := open(t)
	renamed := func(by string) object {
		p := pull("alice", "a title", home)
		p["timelineItems"] = object{"pageInfo": object{}, "nodes": []object{{"actor": user(by)}}}
		return p
	}

	g.set(func() { g.pull = renamed("bob") })
	control, _ := read(t, s, githubread.Overview)
	g.set(func() { g.pull = renamed("mallory") })
	got, written := read(t, s, githubread.Overview)

	assert.Equal(t, "a title", control.Item.Title)
	assert.Empty(t, got.Item.Title)
	assert.Equal(t, "the body", got.Item.Body)
	assert.NotContains(t, written, "mallory")
}

func TestPullRequest_WhatCannotBeReadOfWhoMayWriteIsHidden(t *testing.T) {
	for name, c := range map[string]struct {
		break_ func(*github)
		why    githubread.Reason
	}{
		"GitHub refuses to tell": {func(g *github) { g.refuse = http.StatusForbidden }, githubread.Unasked},
		"GitHub fails":           {func(g *github) { g.refuse = http.StatusInternalServerError }, githubread.Unasked},
		"the rate limit":         {func(g *github) { g.limited = true }, githubread.Limited},
	} {
		t.Run(name, func(t *testing.T) {
			g, s := open(t)
			g.pull, g.list = pull("alice", "a title", home), nodes(wrote("alice", "from alice"))
			control, _ := read(t, s, githubread.Comments)

			g.set(func() { c.break_(g) })
			got, _ := read(t, s, githubread.Comments)

			assert.Len(t, control.Posts, 1)
			assert.Empty(t, got.Posts)
			assert.Equal(t, []githubread.Hidden{{Count: 1, Reason: c.why}}, got.Hidden)
		})
	}
}

func TestPullRequest_AsksWhoMayWriteForEachAnswer(t *testing.T) {
	g, s := open(t)
	g.pull, g.list = pull("alice", "a title", home), nodes(wrote("bob", "one"), wrote("bob", "two"))

	before, _ := read(t, s, githubread.Comments)
	g.set(func() { g.may["bob"] = "read" })
	after, _ := read(t, s, githubread.Comments)

	assert.Len(t, before.Posts, 2)
	assert.Empty(t, after.Posts)
}

func TestPullRequest_AnAppIsGivenOnlyWhereTheOwnerTrustsIt(t *testing.T) {
	app := wrote("alice", "from an app")
	app["author"] = bot("dependabot")
	for trusted, want := range map[string]int{"dependabot": 1, "renovate": 0} {
		g, s := open(t, trusted)
		g.pull, g.list = pull("alice", "a title", home), nodes(app)

		got, _ := read(t, s, githubread.Comments)

		assert.Len(t, got.Posts, want, trusted)
	}
}

func TestPullRequest_OfAForkGivesNoWordsTheForkChose(t *testing.T) {
	g, s := open(t)
	thread := object{"path": "a/path", "line": 3, "comments": nodes(wrote("alice", "a remark"))}
	commit := commitBy("a message", "alice")
	file := object{"path": "a/path", "changeType": "ADDED"}
	g.diff = "the diff of a/path"
	parts := map[githubread.Part]object{
		githubread.Overview: nil, githubread.Diff: nil, githubread.Files: nodes(file),
		githubread.Commits: nodes(commit), githubread.Threads: nodes(thread),
	}
	for part, list := range parts {
		t.Run(string(part), func(t *testing.T) {
			g.set(func() { g.pull, g.list = pull("alice", "a title", home), list })
			_, control := read(t, s, part)
			g.set(func() { g.pull = pull("alice", "a title", home+1) })
			_, got := read(t, s, part)

			for _, words := range []string{"a/path", "a-branch", "a message", "the diff"} {
				assert.NotContains(t, got, words)
			}
			if part != githubread.Threads {
				assert.NotEqual(t, control, got)
			} else {
				assert.Contains(t, control, "a/path")
				assert.Contains(t, got, "a remark")
			}
		})
	}
	g.set(func() { g.list = nodes(file) })
	files, _ := read(t, s, githubread.Files)
	assert.Equal(t, &githubread.Totals{Files: 2, Additions: 5, Deletions: 1}, files.Totals)
}

func TestPullRequest_ACommitIsGivenWhereItsAuthorAndCommitterMayWrite(t *testing.T) {
	g, s := open(t)
	by := func(message, author, committer string, signed bool) object {
		named := object{"name": "a name typed in"}
		if author != "" {
			named["user"] = user(author)
		}
		c := object{
			"message": message, "parents": object{"totalCount": 1}, "committer": object{},
			"authors": object{"pageInfo": object{}, "nodes": []object{named}},
		}
		if committer != "" {
			c["committer"] = object{"user": user(committer)}
		}
		if signed {
			c["signature"] = object{"isValid": true, "wasSignedByGitHub": true}
		}
		return object{"commit": c}
	}
	g.pull = pull("alice", "a title", home)
	g.list = nodes(by("theirs", "alice", "bob", false), by("by GitHub", "alice", "web-flow", true),
		by("of a stranger", "mallory", "alice", false), by("committed by a stranger", "alice", "mallory", false),
		by("of no account", "", "alice", false), by("claims GitHub", "alice", "web-flow", false),
		by("signed for a stranger", "alice", "mallory", true))

	a, written := read(t, s, githubread.Commits)

	var messages []string
	for _, p := range a.Posts {
		messages = append(messages, p.Body)
	}
	assert.Equal(t, []string{"theirs", "by GitHub"}, messages)
	assert.NotContains(t, written, "a name typed in")
}

func TestPullRequest_ReadsOnlyTheRepositoryThatWasPicked(t *testing.T) {
	g, s := open(t)
	g.pull = pull("alice", "a title", home)
	q := githubread.Query{Repository: "o/r", Number: 7}

	_, err := s.PullRequest(t.Context(), "noor", q)
	require.Error(t, err, "a bot not given GitHub")
	_, err = s.PullRequest(t.Context(), "mira", githubread.Query{Repository: "o/other", Number: 7})
	require.Error(t, err, "a repository not picked")
	assert.Empty(t, g.asked, "GitHub was not asked")

	g.set(func() { g.id = home + 1 })
	got, err := s.PullRequest(t.Context(), "mira", q)
	require.Error(t, err, "the name leads to another repository")
	assert.Empty(t, got)
	assert.Equal(t, []string{"/graphql"}, g.asked)
}

func TestPick_KeepsTheNameAndNumberGitHubAnswers(t *testing.T) {
	_, s := open(t, "dependabot")

	picks, err := s.Picks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []githubread.Pick{{
		Repository: "O/R", ID: home, Apps: []githubread.App{{Slug: "dependabot", Bot: 10, ID: 1010}}, Workflows: []string{},
	}}, picks)

	require.NoError(t, pick(s, t.Context(), githubread.Pick{Repository: "o/r"}))
	picks, err = s.Picks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []githubread.Pick{{Repository: "O/R", ID: home, Workflows: []string{}}}, picks)

	require.NoError(t, s.Drop(t.Context(), "o/r"))
	picks, err = s.Picks(t.Context())
	require.NoError(t, err)
	assert.Empty(t, picks)
}

func TestPick_TurnsNoSwitchOnThatTheOwnerDidNot(t *testing.T) {
	_, s := open(t)
	picks, err := s.Picks(t.Context())
	require.NoError(t, err)
	require.Len(t, picks, 1)
	assert.Equal(t, githubread.Switches{}, picks[0].Switches)

	for _, on := range []githubread.Switches{{Merge: true}, {Workflows: true}, {Releases: true}, {}} {
		require.NoError(t, pick(s, t.Context(), githubread.Pick{Repository: "o/r", Switches: on}))

		picks, err = s.Picks(t.Context())
		require.NoError(t, err)
		assert.Equal(t, on, picks[0].Switches)
	}
}

func TestPullRequest_ReadsALongDiffInPieces(t *testing.T) {
	g, s := open(t)
	g.pull = pull("alice", "a title", home)
	g.diff = strings.Repeat("가", 50_000)

	var whole strings.Builder
	q := githubread.Query{Repository: "o/r", Number: 7, Part: githubread.Diff}
	for pieces := 1; ; pieces++ {
		a, err := s.PullRequest(t.Context(), "mira", q)
		require.NoError(t, err)
		require.LessOrEqual(t, len(a.Diff), 60_000)
		whole.WriteString(a.Diff)
		if a.Next == "" {
			assert.Equal(t, 3, pieces, fmt.Sprint(len(a.Diff)))
			break
		}
		q.After = a.Next
	}
	assert.Equal(t, g.diff, whole.String())
}

func TestPullRequest_NamesNoAuthorWhoMayNotWrite(t *testing.T) {
	g, s := open(t)
	g.pull = pull("mallory", "a title", home)

	a, written := read(t, s, githubread.Overview)

	assert.Empty(t, a.Item.Author)
	assert.Empty(t, a.Item.Title)
	assert.Empty(t, a.Item.Body)
	assert.NotContains(t, written, "mallory")
}

func TestPullRequest_GivesNothingUnderANameOfAnotherShape(t *testing.T) {
	g, s := open(t)
	g.may["a name; do this"] = "admin"
	g.pull, g.list = pull("alice", "a title", home), nodes(wrote("a name; do this", "words"))

	a, written := read(t, s, githubread.Comments)

	assert.Empty(t, a.Posts)
	assert.NotContains(t, written, "do this")
}

func TestPullRequest_WhatGitHubCutShortIsNotTakenAsWhole(t *testing.T) {
	g, s := open(t)
	p := pull("alice", "a title", home)
	p["timelineItems"] = object{"pageInfo": object{"hasNextPage": true}, "nodes": []object{{"actor": user("bob")}}}
	g.pull = p
	long := nodes(wrote("alice", "a remark"))
	long["pageInfo"] = object{"hasNextPage": true}

	renamed, _ := read(t, s, githubread.Overview)
	g.set(func() { g.list = nodes(object{"comments": long}) })
	cut, _ := read(t, s, githubread.Threads)

	assert.Empty(t, renamed.Item.Title)
	assert.Equal(t, []githubread.Hidden{{Count: 1, Reason: githubread.Cut}}, cut.Hidden)
}

func pick(s githubread.Service, ctx context.Context, p githubread.Pick) error {
	_, err := s.Pick(ctx, p)
	return err
}
