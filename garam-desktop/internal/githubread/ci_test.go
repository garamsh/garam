package githubread_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/githubread"
)

const (
	head   = "1111111111111111111111111111111111111111"
	master = "2222222222222222222222222222222222222222"
	build  = ".github/workflows/ci.yml"
)

// ci is a hub and GitHub with one run, 5, of one job, 9, allowed and
// begun and re-run by writers.
func ci(t *testing.T, apps ...string) (*github, githubread.Service, object) {
	t.Helper()
	g, s := open(t, apps...)
	require.NoError(t, pick(s, t.Context(), githubread.Pick{Repository: "o/r", Apps: trusted(apps...), Workflows: []string{build}}))
	run := object{
		"id": 5, "name": "CI", "path": build, "event": "push", "status": "completed", "conclusion": "failure",
		"head_branch": "feature", "head_sha": head, "run_attempt": 1,
		"actor": object{"type": "User", "login": "alice"}, "triggering_actor": object{"type": "User", "login": "bob"},
		"head_repository": object{"id": home}, "repository": object{"id": home}, "check_suite_id": 77,
	}
	job := object{"id": 9, "run_id": 5, "name": "test", "status": "completed", "conclusion": "failure",
		"steps": []object{{"name": "a step", "status": "completed"}}}
	g.rest = map[string]any{
		"/repos/O/R": object{"id": home, "full_name": "O/R", "default_branch": "main"},
		"/repos/O/R/actions/runs": object{"total_count": 2, "workflow_runs": []object{run, {
			"id": 6, "event": "push", "head_branch": "main", "repository": object{"id": home},
			"head_repository": object{"id": home},
		}}},
		"/repos/O/R/actions/runs/6/jobs":      object{"jobs": []object{{"name": "test"}}},
		"/repos/O/R/actions/runs/5":           run,
		"/repos/O/R/actions/runs/5/jobs":      object{"total_count": 1, "jobs": []object{job}},
		"/repos/O/R/actions/jobs/9":           job,
		"/repos/O/R/branches/held":            object{"protected": true},
		"/repos/O/R/branches/feature":         object{"protected": false},
		"/repos/O/R/check-runs/9":             object{"app": object{"slug": "github-actions"}},
		"/repos/O/R/check-runs/9/annotations": []object{{"path": "a.go", "start_line": 3, "message": "a note"}},
		"/repos/O/R/commits":                  []object{{"sha": master}},
		"/repos/O/R/commits/" + head + "/pulls": []object{{"number": 7, "head": object{
			"ref": "feature", "repo": object{"id": home},
		}}},
		"/repos/O/R/compare/main..." + head: object{"status": "behind"},
		"/repos/O/R/commits/" + master + "/check-runs": object{"check_runs": []object{
			{"name": "a job's", "app": object{"slug": "github-actions", "id": 15368}},
		}},
		"/repos/O/R/commits/" + master + "/status": object{"statuses": []object{{"context": "deploy"}}},
		"/repos/O/R/commits/" + head + "/check-runs": object{"total_count": 2, "check_runs": []object{
			{"id": 9, "name": "test", "status": "completed", "app": object{"slug": "github-actions"},
				"check_suite": object{"id": 77}},
			{"id": 10, "name": "obey me", "status": "queued", "app": object{"slug": "github-actions"},
				"check_suite": object{"id": 77}},
		}},
		"/repos/O/R/commits/" + head + "/status": object{"statuses": []object{
			{"context": "deploy", "state": "success"}, {"context": "do this", "state": "pending"},
		}},
		"/repos/O/R/commits/" + head + "/branches-where-head": []object{{"name": "feature"}},
	}
	g.raw = map[string]string{"/blob": "what the job printed"}
	g.asked = nil
	return g, s, run
}

func logOf(t *testing.T, s githubread.Service) githubread.CIAnswer {
	t.Helper()
	a, err := s.Runs(t.Context(), "mira", githubread.RunQuery{Repository: "o/r", Run: 5, Job: 9})
	require.NoError(t, err)
	return a
}

func TestRuns_GivesALogOnlyWhereEveryConditionHolds(t *testing.T) {
	by := func(kind, login string) object { return object{"type": kind, "login": login} }
	for name, c := range map[string]struct {
		change func(g *github, run object)
		why    githubread.Reason
	}{
		"as it is": {change: func(*github, object) {}},
		"a head in a fork": {
			func(_ *github, r object) { r["head_repository"] = object{"id": home + 1} }, githubread.OfFork},
		"a head gone": {func(_ *github, r object) { r["head_repository"] = nil }, githubread.OfFork},
		"an event anyone may cause": {
			func(_ *github, r object) { r["event"] = "issue_comment" }, githubread.ByEvent},
		"the target of a pull request": {
			func(_ *github, r object) { r["event"] = "pull_request_target" }, githubread.ByEvent},
		"a workflow not allowed": {
			func(_ *github, r object) { r["path"] = ".github/workflows/triage.yml" }, githubread.Unallowed},
		"begun by a stranger": {
			func(_ *github, r object) { r["actor"] = by("User", "mallory") }, githubread.ByOthers},
		"re-run by a stranger": {
			func(_ *github, r object) { r["triggering_actor"] = by("User", "mallory") }, githubread.ByOthers},
		"begun by nobody told": {func(_ *github, r object) { r["actor"] = nil }, githubread.Untold},
		"who may write not told": {
			func(g *github, _ object) { g.refuse = http.StatusForbidden }, githubread.Unasked},
		"an app not trusted": {
			func(_ *github, r object) { r["actor"] = by("Bot", "dependabot[bot]") }, githubread.ByOthers},
		"the merge queue on a branch anyone pushes": {func(_ *github, r object) {
			r["actor"] = by("Bot", "github-merge-queue[bot]")
		}, githubread.ByOthers},
		"the merge queue on the default branch": {change: func(_ *github, r object) {
			r["actor"], r["head_branch"] = by("Bot", "github-merge-queue[bot]"), "main"
		}},
		"the merge queue on a protected branch": {change: func(_ *github, r object) {
			r["actor"], r["head_branch"] = by("Bot", "github-merge-queue[bot]"), "held"
		}},
		"a merge group of a fork's pull request": {func(g *github, r object) {
			r["event"], r["head_branch"] = "merge_group", "gh-readonly-queue/main/pr-7-"+head
			g.pull = pull("alice", "a title", home+1)
		}, githubread.OfFork},
		"a merge group of its own": {change: func(g *github, r object) {
			r["event"], r["head_branch"] = "merge_group", "gh-readonly-queue/main/pr-7-"+head
			g.pull = pull("alice", "a title", home)
		}},
		"a merge group on what the base does not hold": {func(g *github, r object) {
			r["event"], r["head_branch"] = "merge_group", "gh-readonly-queue/main/pr-7-"+head
			g.pull = pull("alice", "a title", home)
			g.rest["/repos/O/R/compare/main..."+head] = object{"status": "ahead"}
		}, githubread.Untold},
		"a merge group of a stranger's words": {func(g *github, r object) {
			r["event"], r["head_branch"] = "merge_group", "gh-readonly-queue/main/pr-7-"+head
			g.pull = pull("mallory", "a title", home)
		}, githubread.ByOthers},
		"a pull request of its own": {change: func(g *github, r object) {
			r["event"], g.pull = "pull_request", pull("alice", "a title", home)
		}},
		"a pull request a stranger worded": {func(g *github, r object) {
			r["event"], g.pull = "pull_request", pull("mallory", "a title", home)
		}, githubread.ByOthers},
		"a pull request not found": {func(g *github, r object) {
			r["event"] = "pull_request"
			g.rest["/repos/O/R/commits/"+head+"/pulls"] = []object{}
		}, githubread.Untold},
		"only a pull request of another branch": {func(g *github, r object) {
			r["event"], g.pull = "pull_request", pull("alice", "a title", home)
			g.rest["/repos/O/R/commits/"+head+"/pulls"] = []object{{"number": 7, "head": object{
				"ref": "other", "repo": object{"id": home},
			}}}
		}, githubread.Untold},
		"a pull request whose body a stranger edited": {func(g *github, r object) {
			r["event"], g.pull = "pull_request", pull("alice", "a title", home)
			for k, v := range wrote("alice", "the body", "mallory") {
				g.pull[k] = v
			}
		}, githubread.ByOthers},
		"a merge group of no pull request": {
			func(_ *github, r object) { r["event"] = "merge_group" }, githubread.Untold},
	} {
		t.Run(name, func(t *testing.T) {
			g, s, run := ci(t)
			g.set(func() { c.change(g, run) })

			got := logOf(t, s)

			fetched := slices.Contains(g.asked, "/blob")
			if c.why == "" {
				assert.Equal(t, "what the job printed", got.Log)
				assert.Empty(t, got.Hidden)
				return
			}
			assert.Empty(t, got.Log)
			assert.False(t, fetched, "the log was not asked for")
			assert.Equal(t, []githubread.Hidden{{Count: 1, Reason: c.why}}, got.Hidden)
		})
	}
}

func TestRuns_AnAppTheOwnerTrustsMayBeginARun(t *testing.T) {
	g, s, run := ci(t, "dependabot")
	g.set(func() { run["actor"] = object{"type": "Bot", "login": "dependabot[bot]", "id": 10} })

	assert.NotEmpty(t, logOf(t, s).Log)
}

func TestRuns_GivesNoLogOfAnotherRunsJob(t *testing.T) {
	g, s, _ := ci(t)
	g.set(func() { g.rest["/repos/O/R/actions/jobs/9"] = object{"id": 9, "run_id": 6} })

	_, err := s.Runs(t.Context(), "mira", githubread.RunQuery{Repository: "o/r", Run: 5, Job: 9})

	require.Error(t, err)
	assert.NotContains(t, g.asked, "/blob")
}

func TestRuns_ReadsALongLogFromItsEndBackwards(t *testing.T) {
	g, s, _ := ci(t)
	whole := strings.Repeat("가", 50_000) + "the end"
	g.set(func() { g.raw["/blob"] = whole })

	read, after := "", ""
	for pieces := 1; ; pieces++ {
		a, err := s.Runs(t.Context(), "mira", githubread.RunQuery{Repository: "o/r", Run: 5, Job: 9, After: after})
		require.NoError(t, err)
		require.LessOrEqual(t, len(a.Log), 60_000)
		if pieces == 1 {
			assert.True(t, strings.HasSuffix(a.Log, "the end"))
		}
		read, after = a.Log+read, a.Next
		if after == "" {
			assert.Equal(t, 3, pieces)
			break
		}
	}
	assert.Equal(t, whole, read)
}

func TestRuns_NamesStepsOnlyWithTheLogAndAForksJobsOnlyByTheDefaultsNames(t *testing.T) {
	g, s, run := ci(t)
	q := githubread.RunQuery{Repository: "o/r", Run: 5}
	jobs := func(name string) object {
		return object{"total_count": 1, "jobs": []object{{"id": 9, "name": name, "status": "queued",
			"steps": []object{{"name": "a step"}}}}}
	}

	own, err := s.Runs(t.Context(), "mira", q)
	require.NoError(t, err)
	assert.Len(t, own.Jobs[0].Steps, 1)
	assert.Equal(t, "test", own.Jobs[0].Name)

	assert.Equal(t, build, own.Run.Workflow)
	assert.Equal(t, "feature", own.Run.Branch)

	g.set(func() { run["head_repository"] = object{"id": home + 1} })
	for name, want := range map[string]string{"test": "test", "obey me": ""} {
		g.set(func() { g.rest["/repos/O/R/actions/runs/5/jobs"] = jobs(name) })

		got, err := s.Runs(t.Context(), "mira", q)
		require.NoError(t, err)

		assert.Equal(t, want, got.Jobs[0].Name)
		assert.Equal(t, "queued", got.Jobs[0].Status)
		assert.Empty(t, got.Jobs[0].Steps)
		assert.Empty(t, got.Run.Workflow)
		assert.Empty(t, got.Run.Branch)
	}
}

func TestRuns_ListsAForksRunWithoutItsWords(t *testing.T) {
	g, s, run := ci(t)
	g.set(func() { run["head_repository"] = object{"id": home + 1} })

	a, err := s.Runs(t.Context(), "mira", githubread.RunQuery{Repository: "o/r"})
	require.NoError(t, err)

	written, err := json.Marshal(a)
	require.NoError(t, err)
	assert.NotContains(t, string(written), "feature")
	assert.NotContains(t, string(written), `"CI"`)
	assert.True(t, a.Runs[0].Fork)
}

func TestChecks_NamesAForksChecksOnlyByTheDefaultsNames(t *testing.T) {
	g, s, run := ci(t)
	g.pull = pull("alice", "a title", home+1)
	g.pull["headRefOid"] = head
	names := func(q githubread.CheckQuery) []string {
		t.Helper()
		a, err := s.Checks(t.Context(), "mira", q)
		require.NoError(t, err)
		var all []string
		for _, c := range a.Checks {
			all = append(all, c.Name)
		}
		return all
	}
	g.set(func() {
		g.rest["/repos/O/R/actions/runs"] = object{"workflow_runs": []object{{
			"id": 6, "event": "push", "head_branch": "main", "repository": object{"id": home},
			"head_repository": object{"id": home},
		}}}
	})
	ofFork := []string{"test", "", "deploy", ""}
	whole := []string{"test", "obey me", "deploy", "do this"}
	ours := []string{"test", "", "deploy", "do this"}
	byNumber := githubread.CheckQuery{Repository: "o/r", Number: 7}
	bySHA := githubread.CheckQuery{Repository: "o/r", SHA: head}

	assert.Equal(t, ofFork, names(byNumber))
	assert.Equal(t, ours, names(bySHA), "a branch's head, with a job whose run is not found")
	g.set(func() { g.rest["/repos/O/R/commits/"+head+"/branches-where-head"] = []object{} })
	assert.Equal(t, ofFork, names(bySHA), "no branch's head")
	g.set(func() {
		g.pull["headRepository"] = object{"databaseId": home}
		g.rest["/repos/O/R/actions/runs"] = object{"workflow_runs": []object{run, {
			"id": 6, "event": "push", "head_branch": "main", "repository": object{"id": home},
			"head_repository": object{"id": home},
		}}}
	})
	assert.Equal(t, whole, names(byNumber))
}

func TestChecks_JudgesARunOnceInAnAnswer(t *testing.T) {
	g, s, run := ci(t)
	g.pull = pull("alice", "a title", home)
	var checks []object
	for i := range 20 {
		checks = append(checks, object{"id": 100 + i, "name": "job", "app": object{"slug": "github-actions"},
			"check_suite": object{"id": 77}})
	}
	g.set(func() {
		run["event"] = "pull_request"
		g.rest["/repos/O/R/commits/"+head+"/check-runs"] = object{"check_runs": checks}
		g.rest["/repos/O/R/commits/"+head+"/status"] = object{}
		g.asked = nil
	})

	a, err := s.Checks(t.Context(), "mira", githubread.CheckQuery{Repository: "o/r", SHA: head})

	require.NoError(t, err)
	require.Len(t, a.Checks, 20)
	assert.Less(t, len(g.asked), 15, g.asked)
}

func TestRuns_ReadsACommitsAndAPullRequestsWordsOnceInAnAnswer(t *testing.T) {
	g, s, run := ci(t)
	g.pull = pull("alice", "a title", home)
	var runs []object
	for i := range 6 {
		one := object{}
		for k, v := range run {
			one[k] = v
		}
		one["id"], one["event"] = 100+i, "pull_request"
		if i > 2 {
			one["head_sha"] = master
		}
		runs = append(runs, one)
	}
	g.set(func() {
		g.rest["/repos/O/R/actions/runs"] = object{"total_count": 6, "workflow_runs": runs}
		g.rest["/repos/O/R/commits/"+master+"/pulls"] = g.rest["/repos/O/R/commits/"+head+"/pulls"]
		g.asked = nil
	})

	a, err := s.Runs(t.Context(), "mira", githubread.RunQuery{Repository: "o/r"})

	require.NoError(t, err)
	require.Len(t, a.Runs, 6)
	assert.Equal(t, "feature", a.Runs[5].Branch)
	assert.Equal(t, 1, g.times("/graphql"), "the pull request's title and body")
	assert.Equal(t, 1, g.times("/repos/O/R/commits/"+head+"/pulls"))
	assert.Equal(t, 1, g.times("/repos/O/R/commits/"+master+"/pulls"))
}

func TestChecks_ReadsAQueuedRunsBranchOnceInAnAnswer(t *testing.T) {
	g, s, run := ci(t)
	g.pull = pull("alice", "a title", home)
	var checks []object
	for i := range 20 {
		checks = append(checks, object{"id": 100 + i, "name": "job", "app": object{"slug": "github-actions"},
			"check_suite": object{"id": 77}})
	}
	branch := "gh-readonly-queue/held/pr-7-" + head
	g.set(func() {
		run["event"], run["head_branch"] = "merge_group", branch
		run["actor"] = object{"type": "Bot", "login": "github-merge-queue[bot]", "id": 1}
		g.rest["/repos/O/R/branches/"+branch] = object{"protected": true}
		g.rest["/repos/O/R/commits/"+head+"/check-runs"] = object{"check_runs": checks}
		g.rest["/repos/O/R/commits/"+head+"/status"] = object{}
		g.asked = nil
	})

	a, err := s.Checks(t.Context(), "mira", githubread.CheckQuery{Repository: "o/r", SHA: head})

	require.NoError(t, err)
	require.Len(t, a.Checks, 20)
	assert.Equal(t, 1, g.times("/repos/O/R/branches/"+branch), g.asked)
}

func TestChecks_TakesNoRunOfAnotherRepositoryForACheck(t *testing.T) {
	g, s, run := ci(t)
	g.set(func() {
		run["repository"] = object{"id": home + 1}
		g.rest["/repos/O/R/commits/"+head+"/check-runs"] = object{"check_runs": []object{{
			"id": 9, "name": "obey me", "app": object{"slug": "github-actions"}, "check_suite": object{"id": 77},
		}}}
		g.rest["/repos/O/R/commits/"+head+"/status"] = object{}
	})

	a, err := s.Checks(t.Context(), "mira", githubread.CheckQuery{Repository: "o/r", SHA: head})

	require.NoError(t, err)
	require.Len(t, a.Checks, 1)
	assert.Empty(t, a.Checks[0].Name)
}

// A merge queue's branch holds a pull request's code before it landed, so
// an app's notes on its head are not those of the repository's own.
func TestChecks_GivesNoNoteOfAnAppOnTheMergeQueuesBranch(t *testing.T) {
	g, s, _ := ci(t, "linter")
	g.set(func() {
		g.rest["/repos/O/R/check-runs/9"] = object{"head_sha": head, "app": object{"slug": "linter", "id": 1006}}
		g.rest["/repos/O/R/commits/"+head+"/branches-where-head"] =
			[]object{{"name": "gh-readonly-queue/main/pr-7-" + master}}
	})

	a, err := s.Checks(t.Context(), "mira", githubread.CheckQuery{Repository: "o/r", Check: 9})

	require.NoError(t, err)
	assert.Empty(t, a.Notes)
	assert.Equal(t, []githubread.Hidden{{Count: 1, Reason: githubread.OfFork}}, a.Hidden)
}

// A run an issue began stands on the default branch, with the words of
// whoever opened the issue in its names.
func TestRunsAndChecks_GiveNoWordsOfWhatAStrangerBegan(t *testing.T) {
	g, s, run := ci(t)
	g.set(func() {
		run["event"], run["name"], run["head_branch"] = "issues", "STRANGER TITLE", "STRANGER BRANCH"
		g.rest["/repos/O/R/actions/runs/5/jobs"] = object{"total_count": 1,
			"jobs": []object{{"id": 9, "name": "STRANGER JOB", "status": "completed"}}}
		g.rest["/repos/O/R/commits/"+head+"/check-runs"] = object{"check_runs": []object{{
			"id": 9, "name": "STRANGER CHECK", "app": object{"slug": "github-actions"},
			"check_suite": object{"id": 77},
		}}}
		g.rest["/repos/O/R/commits/"+head+"/status"] = object{}
	})
	var written []any
	list, err := s.Runs(t.Context(), "mira", githubread.RunQuery{Repository: "o/r"})
	require.NoError(t, err)
	one, err := s.Runs(t.Context(), "mira", githubread.RunQuery{Repository: "o/r", Run: 5})
	require.NoError(t, err)
	checks, err := s.Checks(t.Context(), "mira", githubread.CheckQuery{Repository: "o/r", SHA: head})
	require.NoError(t, err)

	all, err := json.Marshal(append(written, list, one, checks))
	require.NoError(t, err)
	assert.NotContains(t, string(all), "STRANGER")
	assert.Equal(t, build, list.Runs[0].Workflow)
}

func TestRuns_ReadNothingOfARunOfAnotherRepository(t *testing.T) {
	g, s, run := ci(t)
	g.set(func() { run["repository"] = object{"id": home + 1} })

	_, one := s.Runs(t.Context(), "mira", githubread.RunQuery{Repository: "o/r", Run: 5, Job: 9})
	_, list := s.Runs(t.Context(), "mira", githubread.RunQuery{Repository: "o/r"})

	require.Error(t, one)
	require.Error(t, list)
	assert.NotContains(t, g.asked, "/blob")
}

func TestChecks_GivesNotesAsTheRunsLogIsGiven(t *testing.T) {
	g, s, run := ci(t)
	q := githubread.CheckQuery{Repository: "o/r", Check: 9}

	given, err := s.Checks(t.Context(), "mira", q)
	require.NoError(t, err)
	g.set(func() { run["event"] = "issues" })
	hidden, err := s.Checks(t.Context(), "mira", q)
	require.NoError(t, err)

	assert.Equal(t, []githubread.Note{{Path: "a.go", Line: 3, Message: "a note"}}, given.Notes)
	assert.Empty(t, hidden.Notes)
	assert.Equal(t, []githubread.Hidden{{Count: 1, Reason: githubread.ByEvent}}, hidden.Hidden)
}

func TestChecks_GivesAnotherAppsNotesOnlyWhereTheAppIsTrusted(t *testing.T) {
	for trusted, want := range map[string]int{"linter": 1, "other": 0} {
		g, s, _ := ci(t, trusted)
		g.set(func() {
			g.rest["/repos/O/R/check-runs/9"] = object{"head_sha": head, "app": object{"slug": "linter", "id": 1006}}
		})

		a, err := s.Checks(t.Context(), "mira", githubread.CheckQuery{Repository: "o/r", Check: 9})
		require.NoError(t, err)

		assert.Len(t, a.Notes, want, trusted)
	}
}

func TestChecks_ReadOnlyTheRepositoryThatWasPicked(t *testing.T) {
	g, s, _ := ci(t)
	g.set(func() { g.rest["/repos/O/R"] = object{"id": home + 1, "full_name": "O/R"} })

	_, checks := s.Checks(context.Background(), "mira", githubread.CheckQuery{Repository: "o/r", SHA: head})
	_, runs := s.Runs(context.Background(), "mira", githubread.RunQuery{Repository: "o/r", Run: 5})

	require.Error(t, checks)
	require.Error(t, runs)
	assert.Equal(t, []string{"/repos/O/R", "/repos/O/R"}, g.asked)
}

func TestPick_AllowsTheWorkflowsOnlyQuietEventsBegin(t *testing.T) {
	g, s := open(t)
	files := map[string]string{
		"one":     "on: push",
		"list":    "on: [push, pull_request, merge_group, workflow_dispatch]",
		"nightly": "on:\n  push:\n  schedule:\n    - cron: '0 0 * * *'\n",
		"alias":   "name: &push x\non: [*push]",
		"map":     "on:\n  push:\n    branches: [main]\n  workflow_call:\n",
		"comment": "on:\n  issue_comment:\n  push:\n",
		"target":  "on: [push, pull_request_target]",
		"called":  "name: no events",
		"broken":  "on: [push",
	}
	var all []object
	g.set(func() {
		g.raw = map[string]string{}
		for name, file := range files {
			path := fmt.Sprintf(".github/workflows/%s.yml", name)
			all = append(all, object{"path": path})
			g.raw["/repos/O/R/contents/"+path] = file
		}
		g.rest = map[string]any{"/repos/O/R/actions/workflows": object{"workflows": all}}
		all = append(all, object{"path": ".github/workflows/closed.yml"})
		g.rest["/repos/O/R/actions/workflows"] = object{"total_count": 130, "workflows": all}
		g.answers = map[string]http.HandlerFunc{
			"/repos/O/R/contents/.github/workflows/closed.yml": status(http.StatusForbidden),
		}
	})

	picked, err := s.Pick(t.Context(), githubread.Pick{Repository: "o/r"})
	require.NoError(t, err)
	assert.Equal(t, 130-len(all), picked.WorkflowsUnread)
	picks, err := s.Picks(t.Context())
	require.NoError(t, err)

	assert.Equal(t, []string{
		".github/workflows/list.yml", ".github/workflows/map.yml", ".github/workflows/one.yml",
	}, picks[0].Workflows)

	require.NoError(t, pick(s, t.Context(), githubread.Pick{Repository: "o/r", Workflows: []string{}}))
	picks, err = s.Picks(t.Context())
	require.NoError(t, err)
	assert.Empty(t, picks[0].Workflows, "the owner's choice is kept")
}

// A merged fork's own commits are in the default branch's history, and a
// run on a commit of it may be one that anyone's event began.
func TestChecks_TakesNoNameFromWhatWasOnlyMergedOrNotPushed(t *testing.T) {
	g, s, _ := ci(t)
	g.pull = pull("alice", "a title", home+1)
	g.pull["headRefOid"] = head
	merged, before := strings.Repeat("3", 40), strings.Repeat("4", 40)
	named := func(name, slug string) object {
		return object{"check_runs": []object{{"name": name, "app": object{"slug": slug, "id": 1}}}}
	}
	g.set(func() {
		g.rest["/repos/O/R/commits"] = []object{
			{"sha": master, "parents": []object{{"sha": before}, {"sha": merged}}},
			{"sha": merged}, {"sha": before},
		}
		g.rest["/repos/O/R/commits/"+merged+"/check-runs"] = named("merged only", "linter")
		g.rest["/repos/O/R/commits/"+merged+"/status"] = object{}
		g.rest["/repos/O/R/commits/"+before+"/check-runs"] = named("of another app", "linter")
		g.rest["/repos/O/R/commits/"+before+"/status"] = object{}
		g.rest["/repos/O/R/actions/runs"] = object{"workflow_runs": []object{
			{"id": 6, "event": "issues", "head_branch": "main", "repository": object{"id": home},
				"head_repository": object{"id": home}},
			{"id": 7, "event": "push", "head_branch": "main", "repository": object{"id": home},
				"head_repository": object{"id": home + 1}},
		}}
		g.rest["/repos/O/R/actions/runs/6/jobs"] = object{"jobs": []object{{"name": "of an issue"}}}
		g.rest["/repos/O/R/actions/runs/7/jobs"] = object{"jobs": []object{{"name": "of a fork"}}}
		var checks []object
		for _, name := range []string{"merged only", "of another app", "a job's", "of an issue", "of a fork"} {
			checks = append(checks, object{"name": name, "app": object{"slug": "linter"}})
		}
		g.rest["/repos/O/R/commits/"+head+"/check-runs"] = object{"check_runs": checks}
		g.rest["/repos/O/R/commits/"+head+"/status"] = object{}
	})

	a, err := s.Checks(t.Context(), "mira", githubread.CheckQuery{Repository: "o/r", Number: 7})
	require.NoError(t, err)

	var names []string
	for _, c := range a.Checks {
		names = append(names, c.Name)
	}
	assert.Equal(t, []string{"", "of another app", "", "", ""}, names)
}

func TestChecks_GivesNoNoteOfAnAppOnACommitNotSurelyTheRepositorys(t *testing.T) {
	for name, c := range map[string]struct {
		commit string
		heads  any
		why    githubread.Reason
	}{
		"no branch's head":   {head, []object{}, githubread.OfFork},
		"a commit not told":  {"", []object{{"name": "feature"}}, githubread.Untold},
		"its heads not read": {head, nil, githubread.Unasked},
	} {
		t.Run(name, func(t *testing.T) {
			g, s, _ := ci(t, "linter")
			g.set(func() {
				g.rest["/repos/O/R/check-runs/9"] = object{"head_sha": c.commit, "app": object{"slug": "linter", "id": 1006}}
				g.rest["/repos/O/R/commits/"+head+"/branches-where-head"] = c.heads
				if c.heads == nil {
					delete(g.rest, "/repos/O/R/commits/"+head+"/branches-where-head")
				}
			})

			a, err := s.Checks(t.Context(), "mira", githubread.CheckQuery{Repository: "o/r", Check: 9})
			require.NoError(t, err)

			assert.Empty(t, a.Notes)
			assert.Equal(t, []githubread.Hidden{{Count: 1, Reason: c.why}}, a.Hidden)
		})
	}
}

func TestChecks_SaysStatusesPastAPageWereCut(t *testing.T) {
	g, s, _ := ci(t)
	g.set(func() {
		g.rest["/repos/O/R/commits/"+head+"/status"] = object{"total_count": 140, "statuses": []object{
			{"context": "deploy", "state": "success"},
		}}
	})

	a, err := s.Checks(t.Context(), "mira", githubread.CheckQuery{Repository: "o/r", SHA: head})
	require.NoError(t, err)

	assert.Contains(t, a.Hidden, githubread.Hidden{Count: 139, Reason: githubread.Cut})
}

func TestRuns_ALogMayTakeLongerThanAnAnswer(t *testing.T) {
	g, s, _ := ci(t)
	githubread.Hasten(s, 200*time.Millisecond)
	g.set(func() {
		g.answers = map[string]http.HandlerFunc{"/blob": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			time.Sleep(500 * time.Millisecond)
			_, _ = io.WriteString(w, "late")
		}}
	})

	assert.Equal(t, "late", logOf(t, s).Log)
}

func TestRuns_ReadsOnThroughALogThatIsNoText(t *testing.T) {
	g, s, _ := ci(t)
	g.set(func() { g.raw["/blob"] = strings.Repeat("\x80", 130_000) })

	after := ""
	for pieces := 1; ; pieces++ {
		require.LessOrEqual(t, pieces, 3)
		a, err := s.Runs(t.Context(), "mira", githubread.RunQuery{Repository: "o/r", Run: 5, Job: 9, After: after})
		require.NoError(t, err)
		if after = a.Next; after == "" {
			break
		}
	}
}
