package bottool

import (
	"context"
	"encoding/json"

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
			"The diff and commit messages of a fork's pull request are not given. " + githubTexts,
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
