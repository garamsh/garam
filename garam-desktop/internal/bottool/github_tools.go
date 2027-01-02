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
)

// GitHubReads reads the picked repositories for a bot.
type GitHubReads interface {
	PullRequest(ctx context.Context, bot string, q githubread.Query) (githubread.Answer, error)
	Issue(ctx context.Context, bot string, q githubread.Query) (githubread.Answer, error)
}

// readGitHub answers a read of a picked repository. What it gives was
// written outside, so the turn is marked before GitHub is asked.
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
	}
	if err := arguments(c, &a); err != nil {
		return failed(err.Error())
	}
	if err := s.took(ctx, c, true); err != nil {
		return failed(err.Error())
	}
	read := s.reads.PullRequest
	if c.Name == ReadIssue {
		read = s.reads.Issue
	}
	answer, err := read(ctx, c.Bot, githubread.Query{
		Repository: a.Repository, Number: a.Number, Part: a.Part, State: a.State, After: a.After,
	})
	if err != nil {
		return failed(err.Error())
	}
	// Carried once: a diff is long.
	return Answer{Text: answered(answer).Text}
}

// WithGitHubReads serves read_pull_request and read_issue, and lists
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
}
