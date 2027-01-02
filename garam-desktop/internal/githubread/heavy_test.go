package githubread_test

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/githubread"
)

// open7 puts pull request 7 at first, in the state of GitHub's word.
func (g *github) open7(state string, change func(object)) {
	pull := object{
		"node_id": "PR_7", "state": "open", "draft": false, "mergeable_state": state,
		"head": object{"sha": first, "repo": object{"id": home}},
	}
	if change != nil {
		change(pull)
	}
	g.set(func() { g.rest["/repos/O/R/pulls/7"] = pull })
}

func merge(s githubread.Service, t *testing.T, head, how string) error {
	t.Helper()
	_, err := s.Merge(t.Context(), "mira", githubread.Merge{Repository: "o/r", Number: 7, Head: head, How: how})
	return err
}

func TestMerge_MergesTheReviewedHeadWhereTheProtectionLets(t *testing.T) {
	for name, c := range map[string]struct {
		state, head string
		change      func(object)
		goes        bool
	}{
		"clean":                     {state: "clean", head: first, goes: true},
		"with a check not required": {state: "unstable", head: first, goes: true},
		"blocked":                   {state: "blocked", head: first},
		"behind":                    {state: "behind", head: first},
		"not worked out":            {state: "unknown", head: first},
		"its head moved":            {state: "clean", head: second},
		"a draft":                   {state: "clean", head: first, change: func(p object) { p["draft"] = true }},
		"closed":                    {state: "clean", head: first, change: func(p object) { p["state"] = "closed" }},
	} {
		t.Run(name, func(t *testing.T) {
			g, s, _ := writable(t)
			var got []sent
			g.open7(c.state, c.change)
			g.takes(&got, "/repos/O/R/pulls/7/merge", http.StatusOK)

			err := merge(s, t, c.head, githubread.SquashMerge)

			assert.Equal(t, c.goes, err == nil, err)
			if !c.goes {
				assert.Empty(t, got)
				return
			}
			require.Len(t, got, 1)
			assert.Equal(t, map[string]any{"sha": first, "merge_method": "squash"}, got[0].body)
		})
	}
}

func TestMerge_PutsTheReviewedHeadInTheQueue(t *testing.T) {
	g, s, _ := writable(t)
	var got []sent
	g.open7("blocked", nil)
	g.takes(&got, "/graphql", http.StatusOK)

	require.NoError(t, merge(s, t, first, githubread.Enqueue))
	assert.Error(t, merge(s, t, second, githubread.Enqueue))

	require.Len(t, got, 1)
	assert.Equal(t, map[string]any{"id": "PR_7", "head": first}, got[0].body["variables"])
}

func TestUnseen_KeepsAForkAndHiddenWordsForTheOwner(t *testing.T) {
	g, s, _ := writable(t)
	unseen := func() string {
		why, err := s.Unseen(t.Context(), "mira", "o/r", 7)
		require.NoError(t, err)
		return why
	}
	g.open7("clean", nil)
	g.set(func() { g.pull, g.list = pull("alice", "a title", home), object{"nodes": []object{}} })
	require.Empty(t, unseen())

	g.set(func() { g.pull = pull("mallory", "a title", home) })
	assert.Contains(t, unseen(), "hidden")

	g.set(func() { g.pull = pull("alice", "a title", home) })
	g.open7("clean", func(p object) { p["head"] = object{"sha": first, "repo": object{"id": home + 1}} })
	assert.Contains(t, unseen(), "fork")
}

func TestApprove_ApprovesTheHeadThatWasRead(t *testing.T) {
	g, s, _ := writable(t)
	var got []sent
	g.open7("clean", nil)
	g.takes(&got, "/repos/O/R/pulls/7/reviews", http.StatusOK)

	_, err := s.Approve(t.Context(), "mira", githubread.Approval{Repository: "o/r", Number: 7, Commit: second})
	require.Error(t, err)
	require.Empty(t, got)
	_, err = s.Approve(t.Context(), "mira", githubread.Approval{Repository: "o/r", Number: 7, Commit: first})

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, map[string]any{"event": "APPROVE", "commit_id": first}, got[0].body)
}

func TestStartWorkflow_StartsAnAllowedOneOnTheDefaultBranch(t *testing.T) {
	g, s, _ := writable(t)
	var got []sent
	require.NoError(t, pick(s, t.Context(), githubread.Pick{
		Repository: "o/r", Workflows: []string{".github/workflows/nightly.yml"},
	}))
	g.takes(&got, "/repos/O/R/actions/workflows/nightly.yml/dispatches", http.StatusNoContent)
	g.takes(&got, "/repos/O/R/actions/workflows/deploy.yml/dispatches", http.StatusNoContent)
	start := func(workflow string) error {
		_, err := s.StartWorkflow(t.Context(), "mira", githubread.Start{Repository: "o/r", Workflow: workflow})
		return err
	}

	require.Error(t, start("deploy.yml"))
	require.Empty(t, got)
	require.NoError(t, start("nightly.yml"))

	require.Len(t, got, 1)
	assert.Equal(t, map[string]any{"ref": "main"}, got[0].body)
}

func TestRelease_MakesATagOnTheDefaultBranchAndChangesOneThatIsThere(t *testing.T) {
	g, s, _ := writable(t)
	var got []sent
	g.takes(&got, "/repos/O/R/releases", http.StatusCreated)
	g.takes(&got, "/repos/O/R/releases/9", http.StatusOK)
	g.set(func() {
		g.answers["/repos/O/R/releases/tags/v2"] = func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"Not Found"}`)
		}
		g.rest["/repos/O/R/releases/tags/v1"] = object{"id": 9}
	})
	name := "two"
	release := func(tag string) error {
		_, err := s.Release(t.Context(), "mira", githubread.ReleaseWrite{Repository: "o/r", Tag: tag, Name: &name})
		return err
	}

	require.NoError(t, release("v2"))
	require.NoError(t, release("v1"))
	require.Error(t, release("../main"))

	require.Len(t, got, 2)
	assert.Equal(t, map[string]any{"tag_name": "v2", "target_commitish": "main", "name": "two"}, got[0].body)
	assert.Equal(t, http.MethodPatch, got[1].method)
}
