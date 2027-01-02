package bottool_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/githubread"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// reading is what the GitHub tools asked.
type reading struct {
	pulls, issues []githubread.Query
	checks        []githubread.CheckQuery
	runs          []githubread.RunQuery
	repositories  []githubread.RepositoryQuery
}

func (r *reading) Identify(_ context.Context, _, repository string) (int64, error) {
	return pickedNumbers[repository], nil
}

func (r *reading) Read(_ context.Context, _ string, q githubread.RepositoryQuery) (githubread.RepositoryAnswer, error) {
	r.repositories = append(r.repositories, q)
	return githubread.RepositoryAnswer{}, nil
}

func (r *reading) Checks(_ context.Context, _ string, q githubread.CheckQuery) (githubread.CIAnswer, error) {
	r.checks = append(r.checks, q)
	return githubread.CIAnswer{}, nil
}

func (r *reading) Runs(_ context.Context, _ string, q githubread.RunQuery) (githubread.CIAnswer, error) {
	r.runs = append(r.runs, q)
	return githubread.CIAnswer{Log: "the log"}, nil
}

func (r *reading) PullRequest(_ context.Context, _ string, q githubread.Query) (githubread.Answer, error) {
	r.pulls = append(r.pulls, q)
	return githubread.Answer{Diff: "the change"}, nil
}

func (r *reading) Issue(_ context.Context, _ string, q githubread.Query) (githubread.Answer, error) {
	r.issues = append(r.issues, q)
	return githubread.Answer{}, nil
}

func githubOwned() *servers {
	return &servers{connectors: []connectors.Connector{
		{ID: "github", Name: "GitHub", Provider: connectors.GitHub.Key, Bots: []string{"mira"}},
		{ID: "linear", Name: "Linear", Bots: []string{"noor"}},
	}}
}

func TestGitHubTools_AreListedToABotGivenGitHubWhereTheyAreServed(t *testing.T) {
	served := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{},
		githubOwned(), nil, never, bottool.WithGitHubReads(&reading{}))
	unserved := bottool.NewService(&messages{}, participants{}, newDocuments(), newBoard(), bottool.Coworks{},
		githubOwned(), nil, never)

	with, err := served.Lists(t.Context())
	require.NoError(t, err)
	without, err := unserved.Lists(t.Context())
	require.NoError(t, err)

	assert.Subset(t, names(with.For("mira")), []string{
		bottool.ReadPullRequest, bottool.ReadIssue, bottool.ReadChecks, bottool.ReadCIRun, bottool.ReadRepository,
	})
	assert.NotContains(t, names(with.For("noor")), bottool.ReadPullRequest, "not given GitHub")
	assert.NotContains(t, names(without.For("mira")), bottool.ReadPullRequest, "not served")
	assert.True(t, unserved.Call(t.Context(), call(bottool.ReadIssue, `{"repository":"o/r"}`)).Failed)
}

func TestCall_AGitHubReadMarksItsTurnBeforeItIsAnswered(t *testing.T) {
	kept, github := &messages{}, &reading{}
	s := bottool.NewService(kept, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, githubOwned(), nil,
		never, bottool.WithGitHubReads(github))

	got := s.Call(t.Context(), call(bottool.ReadPullRequest, `{"repository":"o/r","number":7,"part":"diff"}`))
	issue := s.Call(t.Context(), call(bottool.ReadIssue, `{"repository":"o/r","state":"closed"}`))

	succeeded(t, got)
	succeeded(t, issue)
	assert.Contains(t, got.Text, "the change")
	assert.Equal(t, []githubread.Query{{Repository: "o/r", Number: 7, Part: githubread.Diff}}, github.pulls)
	assert.Equal(t, []githubread.Query{{Repository: "o/r", State: githubread.Closed}}, github.issues)
	assert.Equal(t, message.MarkOutside, kept.turns["mira/t1"])

	kept.turnFails = assert.AnError
	assert.True(t, s.Call(t.Context(), call(bottool.ReadIssue, `{"repository":"o/r"}`)).Failed)
	assert.Len(t, github.issues, 1, "nothing is read for a turn that cannot be marked")
}

func TestCall_AGitHubReadOfCIAsksWhatTheBotChose(t *testing.T) {
	kept, github := &messages{}, &reading{}
	s := bottool.NewService(kept, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, githubOwned(), nil,
		never, bottool.WithGitHubReads(github))

	checks := s.Call(t.Context(), call(bottool.ReadChecks, `{"repository":"o/r","sha":"abc","check":3,"after":"2"}`))
	run := s.Call(t.Context(), call(bottool.ReadCIRun, `{"repository":"o/r","run":1,"job":2,"branch":"b"}`))

	files := s.Call(t.Context(), call(bottool.ReadRepository,
		`{"repository":"o/r","part":"file","ref":"dev","base":"main","path":"a.go"}`))

	succeeded(t, files)
	assert.Equal(t, []githubread.RepositoryQuery{{
		Repository: "o/r", Part: githubread.PartFile, Ref: "dev", Base: "main", Path: "a.go",
	}}, github.repositories)
	succeeded(t, checks)
	succeeded(t, run)
	assert.Contains(t, run.Text, "the log")
	assert.Equal(t, []githubread.CheckQuery{{Repository: "o/r", SHA: "abc", Check: 3, After: "2"}}, github.checks)
	assert.Equal(t, []githubread.RunQuery{{Repository: "o/r", Run: 1, Job: 2, Branch: "b"}}, github.runs)
	assert.Equal(t, message.MarkOutside, kept.turns["mira/t1"])
}

// A bot with no sandbox, a turn that garam started and a turn of work that
// was given to the bot are given none of it.
func TestCall_AGitHubReadIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		woken, work bool
		opts        []bottool.Option
	}{
		"of a bot with no sandbox": {opts: []bottool.Option{bottool.WithUnisolated((&noSandbox{on: true}).of)}},
		"in a turn garam started":  {woken: true},
		"in a turn of given work":  {work: true},
	} {
		t.Run(name, func(t *testing.T) {
			github := &reading{}
			s := bottool.NewService(&messages{woken: c.woken, work: c.work}, participants{}, newDocuments(), newBoard(),
				bottool.Coworks{}, githubOwned(), nil, never, append(c.opts, bottool.WithGitHubReads(github))...)

			got := s.Call(t.Context(), call(bottool.ReadPullRequest, `{"repository":"o/r","number":7}`))

			assert.True(t, got.Failed, got.Text)
			assert.Empty(t, github.pulls)
		})
	}
}
