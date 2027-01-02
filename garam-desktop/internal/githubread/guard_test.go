package githubread_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/githubread"
)

func status(code int, header ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i+1 < len(header); i += 2 {
			w.Header().Set(header[i], header[i+1])
		}
		w.WriteHeader(code)
	}
}

func query(part githubread.Part) githubread.Query {
	return githubread.Query{Repository: "o/r", Number: 7, Part: part}
}

// times counts the requests of path.
func (g *github) times(path string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, asked := range g.asked {
		if asked == path {
			n++
		}
	}
	return n
}

// asked counts the questions of who may write.
func (g *github) permissions() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, path := range g.asked {
		if strings.HasSuffix(path, "/permission") {
			n++
		}
	}
	return n
}

func TestPullRequest_AMergesMessageAndACoAuthoredStrangersAreHidden(t *testing.T) {
	g, s := open(t)
	merge := commitBy("Merge pull request #9 from x/a-branch\n\nwords of a stranger", "alice")
	merge["commit"].(object)["parents"] = object{"totalCount": 2}
	more := commitBy("more authors than read", "alice")
	more["commit"].(object)["authors"].(object)["pageInfo"] = object{"hasNextPage": true}
	nobody := commitBy("no authors told", "alice")
	nobody["commit"].(object)["authors"] = object{"pageInfo": object{}, "nodes": []object{}}
	g.pull = pull("alice", "a title", home)
	g.list = nodes(commitBy("together", "alice", "bob"), commitBy("with a stranger", "alice", "mallory"),
		merge, more, nobody)

	a, written := read(t, s, githubread.Commits)

	require.Len(t, a.Posts, 1)
	assert.Equal(t, "together", a.Posts[0].Body)
	assert.Equal(t, []githubread.Hidden{
		{Count: 3, Reason: githubread.Untold}, {Count: 1, Reason: githubread.ByOthers},
	}, a.Hidden)
	assert.NotContains(t, written, "stranger")
}

func TestPullRequest_OfAnAuthorWhoMayNotWriteOnlyCountsTheChanges(t *testing.T) {
	stranger := pull("alice", "a title", home)
	stranger["author"] = bot("renovate")
	for part, list := range map[githubread.Part]object{
		githubread.Overview: nil, githubread.Diff: nil,
		githubread.Files:   nodes(object{"path": "a/path", "changeType": "ADDED"}),
		githubread.Threads: nodes(object{"path": "a/path", "comments": nodes(wrote("alice", "a remark"))}),
	} {
		t.Run(string(part), func(t *testing.T) {
			g, s := open(t)
			g.pull, g.list, g.diff = stranger, list, "the diff of a/path"

			_, written := read(t, s, part)

			for _, words := range []string{"a/path", "a-branch", "the diff"} {
				assert.NotContains(t, written, words)
			}
		})
	}
}

func TestIssue_MovedFromAnotherRepositoryGivesNoTitleOrBody(t *testing.T) {
	g, s := open(t)
	p := pull("alice", "a title", home)
	p["moved"] = object{"nodes": []object{{"__typename": "TransferredEvent"}}}
	g.pull = p

	a, err := s.Issue(t.Context(), "mira", query(""))

	require.NoError(t, err)
	assert.Empty(t, a.Item.Title)
	assert.Empty(t, a.Item.Body)
	assert.Equal(t, []githubread.Hidden{{Count: 2, Reason: githubread.Untold}}, a.Hidden)
}

func TestIssue_MovedFromAnotherRepositoryGivesNoComment(t *testing.T) {
	g, s := open(t)
	p := pull("alice", "a title", home)
	p["moved"] = object{"nodes": []object{{"__typename": "TransferredEvent"}}}
	g.pull, g.list = p, nodes(wrote("alice", "words of elsewhere"))

	a, err := s.Issue(t.Context(), "mira", query(githubread.Comments))

	require.NoError(t, err)
	assert.Empty(t, a.Posts)
	assert.Equal(t, []githubread.Hidden{{Count: 1, Reason: githubread.Untold}}, a.Hidden)
}

// A slug its app gave up may be taken by another, whom the owner never
// trusted.
func TestPick_KeepsTrustWithTheAppItWasGivenTo(t *testing.T) {
	g, s := open(t, "linter")
	g.set(func() {
		g.answers = map[string]http.HandlerFunc{"/users/linter[bot]": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"id":99,"type":"Bot"}`)
		}}
	})

	err := pick(s, t.Context(), githubread.Pick{Repository: "o/r", Apps: trusted("linter")})

	require.ErrorContains(t, err, "belongs to another app")
	picks, err := s.Picks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int64(6), picks[0].Apps[0].Bot)

	require.NoError(t, pick(s, t.Context(), githubread.Pick{Repository: "o/r"}))
	require.NoError(t, pick(s, t.Context(), githubread.Pick{Repository: "o/r", Apps: trusted("linter")}))
}

func TestPullRequest_SaysWhatItCutOfAListInside(t *testing.T) {
	g, s := open(t)
	p := pull("alice", "a title", home)
	p["labels"] = object{"totalCount": 23, "nodes": []object{{"name": "a"}, {"name": "b"}}}
	g.pull = p
	long := nodes(wrote("alice", "a remark"))
	long["pageInfo"], long["totalCount"] = object{"hasNextPage": true}, 60

	labelled, _ := read(t, s, githubread.Overview)
	g.set(func() { g.list = nodes(object{"comments": long}) })
	cut, _ := read(t, s, githubread.Threads)

	assert.Equal(t, []githubread.Hidden{{Count: 21, Reason: githubread.Cut}}, labelled.Hidden)
	assert.Equal(t, []githubread.Hidden{{Count: 59, Reason: githubread.Cut}}, cut.Hidden)
}

func TestPullRequest_GivesNoReviewNotYetSubmitted(t *testing.T) {
	g, s := open(t)
	pending := wrote("alice", "not yet sent")
	pending["state"] = "PENDING"
	g.pull, g.list = pull("alice", "a title", home), nodes(pending)

	a, _ := read(t, s, githubread.Reviews)

	assert.Empty(t, a.Posts)
}

func TestPullRequest_KnowsAnAppByItsNumber(t *testing.T) {
	g, s := open(t, "dependabot")
	other := wrote("alice", "from another app of that name")
	other["author"] = object{"__typename": "Bot", "login": "dependabot", "databaseId": 999}
	g.pull, g.list = pull("alice", "a title", home), nodes(other)

	a, _ := read(t, s, githubread.Comments)

	assert.Empty(t, a.Posts)
}

func TestPick_TakesAnAppsNumbersFromGitHub(t *testing.T) {
	g, s := open(t)
	g.answers = map[string]http.HandlerFunc{
		"/apps/linter": func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"id":55}`) },
		"/users/person[bot]": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"id":3,"type":"User"}`)
		},
		"/users/nobody[bot]": status(http.StatusNotFound),
	}

	require.NoError(t, pick(s, t.Context(), githubread.Pick{Repository: "o/r", Apps: trusted("linter")}))
	picks, err := s.Picks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []githubread.App{{Slug: "linter", Bot: 6, ID: 55}}, picks[0].Apps)
	for _, slug := range []string{"person", "nobody", "a/b", ""} {
		assert.Error(t, pick(s, t.Context(), githubread.Pick{Repository: "o/r", Apps: trusted(slug)}), slug)
	}
}

func TestPullRequest_TakesAUserNameWithAnUnderscore(t *testing.T) {
	g, s := open(t)
	g.may["alice_corp"] = "write"
	g.pull, g.list = pull("alice", "a title", home), nodes(wrote("alice_corp", "words"))

	a, _ := read(t, s, githubread.Comments)

	assert.Len(t, a.Posts, 1)
}

func TestPullRequest_ARenamedRepositoryIsSaidSo(t *testing.T) {
	g, s := open(t)
	g.answers = map[string]http.HandlerFunc{"/graphql": func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(object{"data": object{"repository": object{
			"databaseId": home, "nameWithOwner": "O/Renamed", "pullRequest": pull("alice", "a title", home),
		}}})
	}}

	_, err := s.PullRequest(t.Context(), "mira", query(""))

	require.ErrorContains(t, err, "another repository")
	assert.Zero(t, g.permissions())
}

func TestPullRequest_ARedirectIsNeitherFollowedNorANo(t *testing.T) {
	g, s := open(t)
	g.pull, g.list = pull("alice", "a title", home), nodes(wrote("alice", "words"))
	g.answers = map[string]http.HandlerFunc{
		"/repos/O/R/collaborators/alice/permission": status(http.StatusMovedPermanently, "Location", "/elsewhere"),
		"/elsewhere": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"permission":"admin"}`)
		},
	}

	a, _ := read(t, s, githubread.Comments)

	assert.Empty(t, a.Posts)
	assert.Equal(t, []githubread.Hidden{{Count: 1, Reason: githubread.Unasked}}, a.Hidden)
	assert.NotContains(t, g.asked, "/elsewhere")
}

func TestPullRequest_AsksNobodyMoreAfterTheRateLimit(t *testing.T) {
	g, s := open(t)
	g.limited = true
	g.pull, g.list = pull("alice", "a title", home), nodes(wrote("alice", "one"), wrote("bob", "two"))

	a, _ := read(t, s, githubread.Comments)

	assert.Equal(t, []githubread.Hidden{{Count: 2, Reason: githubread.Limited}}, a.Hidden)
	assert.Equal(t, 1, g.permissions())
}

func TestPullRequest_AsksOfSoManyPeopleAndForSoLong(t *testing.T) {
	var many []object
	for i := range 55 {
		many = append(many, wrote("writer"+strings.Repeat("a", i), "words"))
	}
	g, s := open(t)
	g.pull, g.list = pull("alice", "a title", home), nodes(many...)

	a, _ := read(t, s, githubread.Comments)

	assert.Equal(t, 50, g.permissions())
	assert.Contains(t, a.Hidden, githubread.Hidden{Count: 5, Reason: githubread.TooMany})

	at := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	slow, s, _ := openAt(t, func() time.Time { at = at.Add(15 * time.Second); return at })
	slow.pull, slow.list = pull("alice", "a title", home), nodes(wrote("alice", "one"), wrote("bob", "two"))

	b, _ := read(t, s, githubread.Comments)

	assert.Len(t, b.Posts, 1)
	assert.Equal(t, []githubread.Hidden{{Count: 1, Reason: githubread.TooMany}}, b.Hidden)
}

func TestPullRequest_SaysARefusalItReadsNothingOf(t *testing.T) {
	body := func(text string, header ...string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			for i := 0; i+1 < len(header); i += 2 {
				w.Header().Set(header[i], header[i+1])
			}
			_, _ = io.WriteString(w, text)
		}
	}
	repository := `"data":{"repository":{"databaseId":42,"nameWithOwner":"O/R",` +
		`"pullRequest":{"number":7,"headRefOid":"abc"}}}`
	for name, c := range map[string]struct {
		answer http.HandlerFunc
		says   string
	}{
		"the limit of a query": {
			body(`{"errors":[{"type":"OTHER"}]}`, "X-RateLimit-Remaining", "0"), "rate limit",
		},
		"the limit by its name":   {body(`{"errors":[{"type":"RATE_LIMITED"}]}`), "rate limit"},
		"an error beside data":    {body(`{` + repository + `,"errors":[{"type":"OTHER"}]}`), "did not answer"},
		"an answer cut as larger": {body(`{` + repository + `}` + strings.Repeat(" ", 5<<20)), "larger than"},
	} {
		t.Run(name, func(t *testing.T) {
			g, s := open(t)
			g.answers = map[string]http.HandlerFunc{"/graphql": c.answer}

			_, err := s.PullRequest(t.Context(), "mira", query(""))

			assert.ErrorContains(t, err, c.says)
		})
	}
}

func TestPullRequest_ADiffIsSaidTooLargeCutOrChanged(t *testing.T) {
	g, s := open(t)
	g.pull, g.diff = pull("alice", "a title", home), strings.Repeat("a\n", 40_000)

	first, _ := read(t, s, githubread.Diff)
	q := query(githubread.Diff)
	q.After = first.Next
	g.set(func() { g.pull["headRefOid"] = "def" })
	_, changed := s.PullRequest(t.Context(), "mira", q)
	g.set(func() { g.diff = strings.Repeat("a", 5<<20) })
	whole := ""
	for q.After = ""; ; {
		a, err := s.PullRequest(t.Context(), "mira", q)
		require.NoError(t, err)
		whole += a.Diff
		if q.After = a.Next; a.Next == "" {
			break
		}
	}
	g.set(func() {
		g.answers = map[string]http.HandlerFunc{"/repos/O/R/pulls/7": status(http.StatusNotAcceptable)}
	})
	_, large := s.PullRequest(t.Context(), "mira", query(githubread.Diff))

	assert.ErrorContains(t, changed, "changed")
	assert.True(t, strings.HasSuffix(whole, "[garam reads no more of this diff]\n"))
	assert.ErrorContains(t, large, "larger than")
}

// Each takes one thing a text, a branch or a name is judged by, and
// gives it the shape that must be refused.
func TestPullRequest_RefusesWhatItCannotJudge(t *testing.T) {
	signed := func(valid, byGitHub bool) object {
		c := commitBy("SECRET", "alice")
		commit := c["commit"].(object)
		commit["committer"] = object{"user": user("web-flow")}
		commit["signature"] = object{"isValid": valid, "wasSignedByGitHub": byGitHub}
		return c
	}
	of := func(change func(object)) object {
		p := pull("alice", "a title", home)
		change(p)
		return p
	}
	kind := wrote("alice", "SECRET")
	kind["author"] = object{"__typename": "Organization", "login": "alice"}
	emptied := wrote("alice", "SECRET", "bob")
	emptied["userContentEdits"] = object{"pageInfo": object{}, "nodes": []object{}}
	editor := wrote("alice", "SECRET", "bob")
	editor["editor"] = user("mallory")
	path := nodes(object{"path": "SECRET", "changeType": "ADDED"})
	for name, c := range map[string]struct {
		part       githubread.Part
		pull, list object
	}{
		"not a person":          {githubread.Comments, nil, nodes(kind)},
		"an empty edit history": {githubread.Comments, nil, nodes(emptied)},
		"the last editor":       {githubread.Comments, nil, nodes(editor)},
		"a signature not valid": {githubread.Commits, nil, nodes(signed(false, true))},
		"a signature not GitHub's": {
			githubread.Commits, nil, nodes(signed(true, false)),
		},
		"across repositories": {
			githubread.Files, of(func(p object) { p["isCrossRepository"] = true }), path,
		},
		"a deleted head repository": {
			githubread.Files, of(func(p object) { p["headRepository"] = nil }), path,
		},
	} {
		t.Run(name, func(t *testing.T) {
			g, s := open(t)
			g.may["web-flow"] = "read"
			g.pull, g.list = c.pull, c.list
			if g.pull == nil {
				g.pull = pull("alice", "a title", home)
			}

			_, written := read(t, s, c.part)

			assert.NotContains(t, written, "SECRET")
		})
	}
}

func TestPullRequest_RefusesARepositoryNameOfAnotherShape(t *testing.T) {
	g, s := open(t)

	for _, name := range []string{"o/..", "o/.", "o/r/pulls", "o", "o r/x", "../r"} {
		_, err := s.PullRequest(t.Context(), "mira", githubread.Query{Repository: name, Number: 7})
		assert.ErrorContains(t, err, "owner/name", name)
		assert.Error(t, pick(s, t.Context(), githubread.Pick{Repository: name}), name)
	}
	assert.Empty(t, g.asked)
}

func TestPullRequest_ReadsOnThroughADiffThatIsNoText(t *testing.T) {
	g, s := open(t)
	g.pull, g.diff = pull("alice", "a title", home), "a"+strings.Repeat("\x80", 130_000)

	q := query(githubread.Diff)
	for pieces := 1; ; pieces++ {
		require.LessOrEqual(t, pieces, 3)
		a, err := s.PullRequest(t.Context(), "mira", q)
		require.NoError(t, err)
		if q.After = a.Next; q.After == "" {
			break
		}
	}
}
