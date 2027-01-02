package bottool

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/githubread"
)

// The GitHub tools of garam's own (ADR-0506).
const (
	ReadPullRequest = "read_pull_request"
	ReadIssue       = "read_issue"
	ReadChecks      = "read_checks"
	ReadCIRun       = "read_ci_run"
	ReadRepository  = "read_repository"
)

// GitHubReads reads the picked repositories for a bot.
type GitHubReads interface {
	Identify(ctx context.Context, bot, repository string) (int64, error)
	PullRequest(ctx context.Context, bot string, q githubread.Query) (githubread.Answer, error)
	Issue(ctx context.Context, bot string, q githubread.Query) (githubread.Answer, error)
	githubread.CI
	githubread.Repositories
}

// readGitHub answers a read of a picked repository. What it gives was
// written by that repository's writers, so the turn is marked narrowly
// before GitHub is asked.
func (s *service) readGitHub(ctx context.Context, c Call) Answer {
	if s.reads == nil {
		return failed(fmt.Sprintf("the hub does not serve %q", c.Name))
	}
	var a struct {
		Repository string           `json:"repository"`
		Number     int              `json:"number"`
		Part       githubread.Part  `json:"part"`
		State      githubread.State `json:"state"`
		After      string           `json:"after"`
		SHA        string           `json:"sha"`
		Branch     string           `json:"branch"`
		Check      int64            `json:"check"`
		Run        int64            `json:"run"`
		Job        int64            `json:"job"`
		Ref        string           `json:"ref"`
		Base       string           `json:"base"`
		Path       string           `json:"path"`
	}
	if err := arguments(c, &a); err != nil {
		return failed(err.Error())
	}
	repository, err := s.reads.Identify(ctx, c.Bot, a.Repository)
	if err != nil {
		return failed(err.Error())
	}
	if err := s.tookWriters(ctx, c, repository); err != nil {
		return failed(err.Error())
	}
	ctx = githubread.Of(ctx, repository)
	var answer any
	q := githubread.Query{Repository: a.Repository, Number: a.Number, Part: a.Part, State: a.State, After: a.After}
	switch c.Name {
	case ReadPullRequest:
		answer, err = s.reads.PullRequest(ctx, c.Bot, q)
	case ReadIssue:
		answer, err = s.reads.Issue(ctx, c.Bot, q)
	case ReadChecks:
		answer, err = s.reads.Checks(ctx, c.Bot, githubread.CheckQuery{
			Repository: a.Repository, Number: a.Number, SHA: a.SHA, Check: a.Check, After: a.After,
		})
	case ReadCIRun:
		answer, err = s.reads.Runs(ctx, c.Bot, githubread.RunQuery{
			Repository: a.Repository, Run: a.Run, Job: a.Job, Branch: a.Branch, SHA: a.SHA, After: a.After,
		})
	case ReadRepository:
		answer, err = s.reads.Read(ctx, c.Bot, githubread.RepositoryQuery{
			Repository: a.Repository, Part: githubread.RepositoryPart(a.Part),
			Ref: a.Ref, Base: a.Base, Path: a.Path, After: a.After,
		})
	}
	if err != nil {
		return failed(err.Error())
	}
	// Carried once: a diff or a log is long.
	return Answer{Text: answered(answer).Text}
}

// WithGitHubReads serves the tools that read GitHub, and lists
// them to the bots given the GitHub connector.
func WithGitHubReads(r GitHubReads) Option {
	return func(s *service) { s.reads = r }
}

const githubTexts = "A text is given only where everyone who wrote or edited it may write to the repository: " +
	"hidden says how much was left out and why. Where next is set, give it as after to read on."

var githubTools = []Tool{
	{
		Name: ReadPullRequest,
		Description: "Read a pull request of a repository your owner picked, or with no number list them. " +
			"part chooses what of one: overview, comments, reviews, threads, commits, files or diff. " +
			"Of a fork's pull request the changes are only counted: no diff, file names, branch name or commit messages. " +
			"A commit's message is given where the authors it names and its committer may write, and never for a merge. " +
			"Of a pull request whose author may not write, the changes are only counted too. " + githubTexts,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"repository":{"type":"string","description":"A GitHub repository as owner/name"},` +
			`"number":{"type":"integer","minimum":1,"description":"The pull request; leave out to list"},` +
			`"part":{"type":"string","enum":["overview","comments","reviews","threads","commits","files","diff"]},` +
			`"state":{"type":"string","enum":["open","closed","merged"],"description":"Of a list; open if left out"},` +
			`"after":{"type":"string","description":"next of the answer before"}},` +
			`"required":["repository"],"additionalProperties":false}`),
	},
	{
		Name: ReadIssue,
		Description: "Read an issue of a repository your owner picked, or with no number list them. " +
			"part chooses what of one: overview or comments. " + githubTexts,
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"repository":{"type":"string","description":"A GitHub repository as owner/name"},` +
			`"number":{"type":"integer","minimum":1,"description":"The issue; leave out to list"},` +
			`"part":{"type":"string","enum":["overview","comments"]},` +
			`"state":{"type":"string","enum":["open","closed"],"description":"Of a list; open if left out"},` +
			`"after":{"type":"string","description":"next of the answer before"}},` +
			`"required":["repository"],"additionalProperties":false}`),
	},
	{
		Name: ReadChecks,
		Description: "Read the checks of a pull request's head or of a commit of a repository your owner picked. " +
			"With check, a check's id, read its annotations, which are given only as its run's log is. " +
			"Where a fork or someone who may not write had a part in what a check ran from, it is named only " +
			"where the default branch has a check of that name.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"repository":{"type":"string","description":"A GitHub repository as owner/name"},` +
			`"number":{"type":"integer","minimum":1,"description":"The pull request"},` +
			`"sha":{"type":"string","description":"The commit, in place of number"},` +
			`"check":{"type":"integer","minimum":1,"description":"A check whose annotations to read"},` +
			`"after":{"type":"string","description":"next of the answer before"}},` +
			`"required":["repository"],"additionalProperties":false}`),
	},
	{
		Name: ReadCIRun,
		Description: "Read GitHub Actions runs of a repository your owner picked. With no run list them, " +
			"with run its jobs, and with job too the end of that job's log; next reads further back. " +
			"A run is told by its workflow's file. A log and step names are given only for a run of the repository's own branch, begun by push, " +
			"pull_request, merge_group, schedule or workflow_dispatch, started and re-run by people who may write, " +
			"of a workflow your owner allowed.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"repository":{"type":"string","description":"A GitHub repository as owner/name"},` +
			`"run":{"type":"integer","minimum":1},` +
			`"job":{"type":"integer","minimum":1,"description":"With run: the job whose log to read"},` +
			`"branch":{"type":"string","description":"Of a list of runs"},` +
			`"sha":{"type":"string","description":"Of a list of runs: the head commit"},` +
			`"after":{"type":"string","description":"next of the answer before"}},` +
			`"required":["repository"],"additionalProperties":false}`),
	},
	{
		Name: ReadRepository,
		Description: "Read a repository your owner picked. part is file (a file's content or a folder's entries, at path), " +
			"history (commits, newest first), compare (the diff from base to ref), branches, tags, releases or labels. " +
			"ref and base are names of branches or tags, not commits; ref left out is the default branch. " +
			"A branch of a merge queue is not read, nor one with a pull request by someone who may not write. " +
			"Of a binary file, a link, a submodule or anything else that is no file only the kind is given. truncated says there is more than garam reads. " +
			"A commit's message is given where the authors it names and its committer may write, and never for a merge. " +
			"A release's name and files' names are given where its author may write; its text is not given.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"repository":{"type":"string","description":"A GitHub repository as owner/name"},` +
			`"part":{"type":"string","enum":["file","history","compare","branches","tags","releases","labels"]},` +
			`"ref":{"type":"string","description":"A branch or tag"},` +
			`"base":{"type":"string","description":"Of compare: the branch or tag to compare from"},` +
			`"path":{"type":"string","description":"Of file: the file or folder, the root if left out"},` +
			`"after":{"type":"string","description":"next of the answer before"}},` +
			`"required":["repository","part"],"additionalProperties":false}`),
	},
}
