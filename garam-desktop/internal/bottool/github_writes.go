package bottool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/githubread"
)

// The tools that write GitHub, and the fetch and push (ADR-0506).
const (
	WritePullRequest  = "write_pull_request"
	WriteIssue        = "write_issue"
	CommentOnGitHub   = "comment_on_github"
	ReviewPullRequest = "review_pull_request"
	ControlCIRun      = "control_ci_run"
	FetchBranches     = "fetch_branches"
	PushBranch        = "push_branch"
)

// GitHubWrites writes the picked repositories for a bot.
type GitHubWrites = githubread.Writes

// WithGitHubWrites serves the tools that write GitHub, and fetch and
// push, and lists them to the bots given the GitHub connector.
func WithGitHubWrites(w GitHubWrites) Option {
	return func(s *service) { s.writes = w }
}

type githubArguments struct {
	Repository string                   `json:"repository"`
	Number     int                      `json:"number"`
	Title      *string                  `json:"title"`
	Body       *string                  `json:"body"`
	Head       string                   `json:"head"`
	Base       string                   `json:"base"`
	Draft      *bool                    `json:"draft"`
	State      string                   `json:"state"`
	Labels     *[]string                `json:"labels"`
	Verdict    string                   `json:"verdict"`
	Commit     string                   `json:"commit"`
	Lines      []githubread.LineComment `json:"lines"`
	Run        int64                    `json:"run"`
	Action     string                   `json:"action"`
	Folder     string                   `json:"folder"`
	Branch     string                   `json:"branch"`
	Branches   []string                 `json:"branches"`
	Replaces   string                   `json:"replaces"`
}

func (a githubArguments) body() string {
	if a.Body == nil {
		return ""
	}
	return *a.Body
}

// writeGitHub makes a write of a picked repository, where the turn may.
func (s *service) writeGitHub(ctx context.Context, c Call) Answer {
	if s.writes == nil {
		return failed(fmt.Sprintf("the hub does not serve %q", c.Name))
	}
	var a githubArguments
	if err := arguments(c, &a); err != nil {
		return failed(err.Error())
	}
	narrow, err := s.mayWriteGitHub(ctx, c, a.Repository, a.Replaces != "")
	if err != nil {
		return failed(err.Error())
	}
	if narrow != 0 {
		ctx = githubread.Of(ctx, narrow)
	}
	if c.Name == PushBranch {
		push := githubread.Push{
			Repository: a.Repository, Folder: a.Folder, Branch: a.Branch,
			Commit: a.Commit, Replaces: a.Replaces, OwnOnly: narrow != 0,
		}
		return s.carried(ctx, c, func(ctx context.Context) Answer {
			return githubAnswer(s.writes.Push(ctx, c.Bot, push))
		})
	}
	var made any
	switch c.Name {
	case WritePullRequest:
		made, err = s.writes.WritePull(ctx, c.Bot, githubread.PullWrite{
			Repository: a.Repository, Number: a.Number, Title: a.Title, Body: a.Body,
			Head: a.Head, Base: a.Base, Draft: a.Draft, State: a.State, Labels: a.Labels,
		})
	case WriteIssue:
		made, err = s.writes.WriteIssue(ctx, c.Bot, githubread.IssueWrite{
			Repository: a.Repository, Number: a.Number, Title: a.Title, Body: a.Body,
			State: a.State, Labels: a.Labels,
		})
	case CommentOnGitHub:
		made, err = s.writes.Comment(ctx, c.Bot, githubread.Comment{
			Repository: a.Repository, Number: a.Number, Body: a.body(),
		})
	case ReviewPullRequest:
		made, err = s.writes.Review(ctx, c.Bot, githubread.Review{
			Repository: a.Repository, Number: a.Number, Verdict: a.Verdict,
			Commit: a.Commit, Body: a.body(), Lines: a.Lines,
		})
	case ControlCIRun:
		made, err = s.writes.ControlRun(ctx, c.Bot, githubread.RunControl{
			Repository: a.Repository, Run: a.Run, Action: a.Action,
		})
	}
	return githubAnswer(made, err)
}

// fetchBranches is a read of the repository's writers, so the turn is
// marked narrowly before the fetch.
func (s *service) fetchBranches(ctx context.Context, c Call) Answer {
	if s.writes == nil {
		return failed(fmt.Sprintf("the hub does not serve %q", c.Name))
	}
	var a githubArguments
	if err := arguments(c, &a); err != nil {
		return failed(err.Error())
	}
	repository, err := s.writes.Identify(ctx, c.Bot, a.Repository)
	if err != nil {
		return failed(err.Error())
	}
	if err := s.tookWriters(ctx, c, repository); err != nil {
		return failed(err.Error())
	}
	ctx = githubread.Of(ctx, repository)
	fetch := githubread.Fetch{Repository: a.Repository, Folder: a.Folder, Branches: a.Branches}
	return s.carried(ctx, c, func(ctx context.Context) Answer {
		return githubAnswer(s.writes.Fetch(ctx, c.Bot, fetch))
	})
}

func githubAnswer(made any, err error) Answer {
	switch {
	// What may have been made is not to be made again unlooked.
	case errors.Is(err, githubread.ErrUnsettled):
		return unsettled(failed(githubread.ErrUnsettled.Error() + "."))
	case err != nil:
		return failed(err.Error())
	}
	return Answer{Text: answered(made).Text}
}

const (
	repositoryArgument = `"repository":{"type":"string","description":"A GitHub repository as owner/name"},`
	folderArgument     = `"folder":{"type":"string","description":"The folder of the git repository, below your home"},`
)

var githubWriteTools = []Tool{
	{
		Name: WritePullRequest,
		Description: "Make a pull request of a repository your owner picked, or with number change one. " +
			"A new one takes title, head and base; its head is a branch of that repository, which push_branch sends. " +
			"Of one that is there give only what to change. labels takes the place of those it has.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + repositoryArgument +
			`"number":{"type":"integer","minimum":1,"description":"The pull request to change; leave out to make one"},` +
			`"title":{"type":"string"},"body":{"type":"string"},` +
			`"head":{"type":"string","description":"Of a new one: the branch it is from"},` +
			`"base":{"type":"string","description":"The branch it goes into"},` +
			`"draft":{"type":"boolean"},"state":{"type":"string","enum":["open","closed"]},` +
			`"labels":{"type":"array","items":{"type":"string"}}},` +
			`"required":["repository"],"additionalProperties":false}`),
	},
	{
		Name: WriteIssue,
		Description: "Make an issue in a repository your owner picked, or with number change one. " +
			"labels takes the place of those it has.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + repositoryArgument +
			`"number":{"type":"integer","minimum":1,"description":"The issue to change; leave out to make one"},` +
			`"title":{"type":"string"},"body":{"type":"string"},` +
			`"state":{"type":"string","enum":["open","closed"]},` +
			`"labels":{"type":"array","items":{"type":"string"}}},` +
			`"required":["repository"],"additionalProperties":false}`),
	},
	{
		Name: CommentOnGitHub,
		Description: "Comment on an issue or a pull request of a repository your owner picked. " +
			"The comment is posted under your owner's name.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + repositoryArgument +
			`"number":{"type":"integer","minimum":1,"description":"The issue or pull request"},` +
			`"body":{"type":"string"}},` +
			`"required":["repository","number","body"],"additionalProperties":false}`),
	},
	{
		Name: ReviewPullRequest,
		Description: "Review a pull request of a repository your owner picked, at the head commit you read. " +
			"verdict is comment or request_changes; you cannot approve. A pull request opened under your " +
			"owner's name, as yours are, takes comment alone. lines says something of lines of the diff.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + repositoryArgument +
			`"number":{"type":"integer","minimum":1,"description":"The pull request"},` +
			`"verdict":{"type":"string","enum":["comment","request_changes"]},` +
			`"commit":{"type":"string","description":"The head commit you reviewed, 40 hexadecimal digits"},` +
			`"body":{"type":"string"},` +
			`"lines":{"type":"array","items":{"type":"object","properties":{` +
			`"path":{"type":"string"},"line":{"type":"integer","minimum":1},"body":{"type":"string"},` +
			`"side":{"type":"string","enum":["LEFT","RIGHT"]}},` +
			`"required":["path","line","body"],"additionalProperties":false}}},` +
			`"required":["repository","number","verdict","commit","body"],"additionalProperties":false}`),
	},
	{
		Name:        ControlCIRun,
		Description: "Run a GitHub Actions run again, all of it or its failed jobs, or cancel it.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + repositoryArgument +
			`"run":{"type":"integer","minimum":1},` +
			`"action":{"type":"string","enum":["rerun","rerun_failed","cancel"]}},` +
			`"required":["repository","run","action"],"additionalProperties":false}`),
	},
	{
		Name: FetchBranches,
		Description: "Fetch branches of a repository your owner picked into a folder below your home, " +
			"which is cloned there first where it is empty. The default branch comes too. " +
			"They are written as origin's branches; your own branches and files are not changed.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + repositoryArgument + folderArgument +
			`"branches":{"type":"array","items":{"type":"string"},"minItems":1,"maxItems":20}},` +
			`"required":["repository","folder","branches"],"additionalProperties":false}`),
	},
	{
		Name: PushBranch,
		Description: "Push a local branch of a folder below your home to the branch of that name " +
			"of a repository your owner picked. The default branch is never pushed to. " +
			"replaces forces the push, and only over a branch you made by push_branch that nobody else moved. " +
			"Where an answer does not say whether the push was made, look at the branch before you push again.",
		Schema: json.RawMessage(`{"type":"object","properties":{` + repositoryArgument + folderArgument +
			`"branch":{"type":"string"},` +
			`"commit":{"type":"string","description":"The commit the branch is at, 40 hexadecimal digits"},` +
			`"replaces":{"type":"string","description":"Of a forced push: the commit of GitHub's branch it replaces"}},` +
			`"required":["repository","folder","branch","commit"],"additionalProperties":false}`),
	},
}
