package githubread

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/lib/errorx"
)

// Writes is what a bot writes of a picked repository (ADR-0506 decision
// 5). No answer holds a word of GitHub's: who may make a write, and what
// of a turn it takes, is the caller's to judge.
type Writes interface {
	// Connector answers the GitHub connector bot may call now.
	Connector(ctx context.Context, bot string) (string, error)
	// Identify answers GitHub's number of the repository the owner
	// picked by that name, for a bot given the connector.
	Identify(ctx context.Context, bot, repository string) (int64, error)
	// WritePull makes a pull request, or changes the one of w.Number.
	WritePull(ctx context.Context, bot string, w PullWrite) (Written, error)
	// WriteIssue makes an issue, or changes the one of w.Number.
	WriteIssue(ctx context.Context, bot string, w IssueWrite) (Written, error)
	// Comment adds to the conversation of an issue or a pull request.
	Comment(ctx context.Context, bot string, c Comment) (Written, error)
	// Review reviews a pull request at a commit, and never approves it.
	Review(ctx context.Context, bot string, r Review) (Written, error)
	// ControlRun runs a CI run again, or cancels it.
	ControlRun(ctx context.Context, bot string, c RunControl) (Written, error)
	// Fetch brings branches into a folder of the bot's home.
	Fetch(ctx context.Context, bot string, f Fetch) (Fetched, error)
	// Push sends a branch of a folder of the bot's home.
	Push(ctx context.Context, bot string, p Push) (Pushed, error)
}

type seenKey struct{}

// Of has what is asked with the context reach only the repository of
// GitHub's number id, the one Identify answered.
func Of(ctx context.Context, id int64) context.Context { return context.WithValue(ctx, seenKey{}, id) }

// Seen is the number Of held the context to, zero for none.
func Seen(ctx context.Context) int64 {
	id, _ := ctx.Value(seenKey{}).(int64)
	return id
}

// PullWrite is a pull request to make, or with a Number what of one to
// change. A nil member is left as it is.
type PullWrite struct {
	Repository  string
	Number      int
	Title, Body *string
	// Head is the branch a new one is from, of the repository itself.
	Head, Base string
	Draft      *bool
	// State is open or closed, of one that is there.
	State string
	// Labels takes the place of those it has.
	Labels *[]string
}

// IssueWrite is an issue to make, or with a Number what of one to change.
type IssueWrite struct {
	Repository  string
	Number      int
	Title, Body *string
	State       string
	Labels      *[]string
}

// Comment is a comment on an issue or a pull request.
type Comment struct {
	Repository string
	Number     int
	Body       string
}

// The verdicts of a review a bot gives. An approval is a heavy write.
const (
	Commented        = "comment"
	ChangesRequested = "request_changes"
)

// Review is a review of a pull request at the commit the bot read.
type Review struct {
	Repository string
	Number     int
	Verdict    string
	Commit     string
	Body       string
	Lines      []LineComment
}

// LineComment is what a review says of one line of the diff.
type LineComment struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Body string `json:"body"`
	// Side is LEFT for a line the change takes away, and else RIGHT.
	Side string `json:"side,omitempty"`
}

// The things done to a CI run.
const (
	RerunAll    = "rerun"
	RerunFailed = "rerun_failed"
	CancelRun   = "cancel"
)

// RunControl is one thing done to a CI run.
type RunControl struct {
	Repository string
	Run        int64
	Action     string
}

// Written is what a write made or changed.
type Written struct {
	Number int    `json:"number,omitempty"`
	URL    string `json:"url"`
}

// ErrUnsettled is what a write's error wraps where it may have been made,
// in whole or in part.
var ErrUnsettled = errorx.New(errorx.KindUnavailable, "GitHub did not say that the write was made")

var (
	errNotTaken = errorx.New(errorx.KindFailedPrecondition, "GitHub did not take that write")
	errWrite    = errorx.New(errorx.KindInvalidArgument, "the write does not say what to change")
	errMake     = errorx.New(errorx.KindInvalidArgument, "a new one needs a title, and a pull request its head and base")
	errRerun    = errorx.New(errorx.KindPermissionDenied, "this tool runs again only a run of a pull request, "+
		"or of a push to a branch that is not the default one: another may release or deploy")
	errVerdict = errorx.New(errorx.KindInvalidArgument,
		"a review comments or requests changes, and names the commit it read as 40 hexadecimal digits")
)

// Connector implements Writes.
func (s *service) Connector(ctx context.Context, bot string) (string, error) {
	return s.given(ctx, bot)
}

// writing answers what a write of bot's to the repository named name goes
// by. The name must still lead to the repository the owner picked.
func (s *service) writing(ctx context.Context, bot, name string) (*judge, repository, error) {
	j, err := s.open(ctx, bot, name)
	if err != nil {
		return nil, repository{}, err
	}
	found, err := j.find(ctx, j.pick.Repository)
	if err != nil {
		return nil, repository{}, err
	}
	if found.ID != j.pick.ID || !strings.EqualFold(found.Name, j.pick.Repository) {
		return nil, repository{}, errMoved
	}
	return j, found, nil
}

// send makes one write. An error that wraps ErrUnsettled may have been
// made, and any other was not.
func (s session) send(ctx context.Context, method string, path []string, body, into any) error {
	at, err := url.Parse(s.api)
	if err != nil {
		return errorx.Wrap(err, "read GitHub's address")
	}
	var sent []byte
	if body != nil {
		if sent, err = json.Marshal(body); err != nil {
			return errorx.Wrap(err, "write what GitHub is sent")
		}
	}
	return s.connectors.WithToken(ctx, s.connector, func(token connectors.Token) error {
		request, err := http.NewRequestWithContext(ctx, method, at.JoinPath(path...).String(), bytes.NewReader(sent))
		if err != nil {
			return errorx.Wrap(err, "ask GitHub")
		}
		request.Header.Set("Accept", jsonAnswer)
		request.Header.Set("Authorization", "Bearer "+string(token))
		answer, err := s.client.Do(request)
		if err != nil {
			return ErrUnsettled
		}
		defer func() { _ = answer.Body.Close() }()
		switch {
		case answer.StatusCode >= http.StatusInternalServerError:
			return ErrUnsettled
		case answer.StatusCode == http.StatusUnprocessableEntity ||
			answer.StatusCode == http.StatusMethodNotAllowed || answer.StatusCode == http.StatusConflict:
			return errNotTaken
		case answer.StatusCode >= http.StatusMultipleChoices:
			return s.refusal(answer)
		}
		if into == nil {
			return nil
		}
		got, err := io.ReadAll(io.LimitReader(answer.Body, answerLimit))
		if err != nil || json.Unmarshal(got, into) != nil {
			return ErrUnsettled
		}
		return nil
	})
}

// after is err of a step that follows one that was made.
func after(err error) error {
	if err == nil || errors.Is(err, ErrUnsettled) {
		return err
	}
	return errorx.Wrap(errors.Join(ErrUnsettled, err), "a part of the write was made")
}

// numbered is what GitHub answers of what has a number.
type numbered struct {
	Number int    `json:"number"`
	NodeID string `json:"node_id"`
}

// wrote answers what was made or changed, its address built here from
// what the owner picked.
func wrote(j *judge, kind string, number int) Written {
	return Written{Number: number, URL: "https://github.com/" + j.pick.Repository + "/" + kind + "/" + strconv.Itoa(number)}
}

func set[T any](body map[string]any, key string, value *T) {
	if value != nil {
		body[key] = *value
	}
}

func checkState(state string) bool { return state == "" || state == "open" || state == "closed" }

// WritePull implements Writes.
func (s *service) WritePull(ctx context.Context, bot string, w PullWrite) (Written, error) {
	if w.Number == 0 {
		return s.makePull(ctx, bot, w)
	}
	fields := map[string]any{}
	set(fields, "title", w.Title)
	set(fields, "body", w.Body)
	if w.Base != "" {
		fields["base"] = w.Base
	}
	if w.State != "" {
		fields["state"] = w.State
	}
	switch {
	case w.Number < 0 || w.Head != "" || !checkState(w.State):
		return Written{}, errWrite
	case len(fields) == 0 && w.Draft == nil && w.Labels == nil:
		return Written{}, errWrite
	}
	j, _, err := s.writing(ctx, bot, w.Repository)
	if err != nil {
		return Written{}, err
	}
	at := of(j.pick.Repository, "pulls", strconv.Itoa(w.Number))
	var pull numbered
	if err := j.read(ctx, &pull, at, nil); err != nil {
		return Written{}, err
	}
	made := false
	step := func(err error) error {
		if err != nil && made {
			return after(err)
		}
		made = made || err == nil
		return err
	}
	if len(fields) > 0 {
		if err := step(j.send(ctx, http.MethodPatch, at, fields, nil)); err != nil {
			return Written{}, err
		}
	}
	if w.Labels != nil {
		labels := of(j.pick.Repository, "issues", strconv.Itoa(w.Number), "labels")
		if err := step(j.send(ctx, http.MethodPut, labels, map[string]any{"labels": *w.Labels}, nil)); err != nil {
			return Written{}, err
		}
	}
	if w.Draft != nil {
		if err := step(j.draft(ctx, pull.NodeID, *w.Draft)); err != nil {
			return Written{}, err
		}
	}
	return wrote(j, "pull", w.Number), nil
}

const (
	toDraft = `mutation($id:ID!){convertPullRequestToDraft(input:{pullRequestId:$id}){clientMutationId}}`
	toReady = `mutation($id:ID!){markPullRequestReadyForReview(input:{pullRequestId:$id}){clientMutationId}}`
)

// draft turns the pull request of the node id to a draft or out of one,
// which GitHub offers over GraphQL alone.
func (j *judge) draft(ctx context.Context, id string, draft bool) error {
	mutation := toReady
	if draft {
		mutation = toDraft
	}
	var answer struct {
		Errors []struct{} `json:"errors"`
	}
	err := j.send(ctx, http.MethodPost, []string{"graphql"},
		map[string]any{"query": mutation, "variables": map[string]any{"id": id}}, &answer)
	if err == nil && len(answer.Errors) > 0 {
		return errNotTaken
	}
	return err
}

func (s *service) makePull(ctx context.Context, bot string, w PullWrite) (Written, error) {
	switch {
	case w.Title == nil || *w.Title == "" || w.Head == "" || w.Base == "":
		return Written{}, errMake
	case strings.Contains(w.Head, ":") || w.State != "" || w.Labels != nil:
		// A head of another owner's repository is named with a colon.
		return Written{}, errWrite
	}
	j, _, err := s.writing(ctx, bot, w.Repository)
	if err != nil {
		return Written{}, err
	}
	fields := map[string]any{"title": *w.Title, "head": w.Head, "base": w.Base}
	set(fields, "body", w.Body)
	set(fields, "draft", w.Draft)
	var made numbered
	if err := j.send(ctx, http.MethodPost, of(j.pick.Repository, "pulls"), fields, &made); err != nil {
		return Written{}, err
	}
	return wrote(j, "pull", made.Number), nil
}

// WriteIssue implements Writes.
func (s *service) WriteIssue(ctx context.Context, bot string, w IssueWrite) (Written, error) {
	fields := map[string]any{}
	set(fields, "title", w.Title)
	set(fields, "body", w.Body)
	set(fields, "labels", w.Labels)
	if w.State != "" {
		fields["state"] = w.State
	}
	switch {
	case w.Number < 0 || !checkState(w.State) || w.Number == 0 && w.State != "":
		return Written{}, errWrite
	case w.Number == 0 && (w.Title == nil || *w.Title == ""):
		return Written{}, errMake
	case len(fields) == 0:
		return Written{}, errWrite
	}
	j, _, err := s.writing(ctx, bot, w.Repository)
	if err != nil {
		return Written{}, err
	}
	method, at := http.MethodPost, of(j.pick.Repository, "issues")
	if w.Number != 0 {
		method, at = http.MethodPatch, of(j.pick.Repository, "issues", strconv.Itoa(w.Number))
	}
	var made numbered
	if err := j.send(ctx, method, at, fields, &made); err != nil {
		return Written{}, err
	}
	return wrote(j, "issues", made.Number), nil
}

// Comment implements Writes.
func (s *service) Comment(ctx context.Context, bot string, c Comment) (Written, error) {
	if c.Number <= 0 || c.Body == "" {
		return Written{}, errWrite
	}
	j, _, err := s.writing(ctx, bot, c.Repository)
	if err != nil {
		return Written{}, err
	}
	at := of(j.pick.Repository, "issues", strconv.Itoa(c.Number), "comments")
	if err := j.send(ctx, http.MethodPost, at, map[string]any{"body": c.Body}, nil); err != nil {
		return Written{}, err
	}
	return wrote(j, "issues", c.Number), nil
}

// reviewEvents is the event GitHub takes of each verdict a bot gives.
var reviewEvents = map[string]string{Commented: "COMMENT", ChangesRequested: "REQUEST_CHANGES"}

// Review implements Writes.
func (s *service) Review(ctx context.Context, bot string, r Review) (Written, error) {
	event, ok := reviewEvents[r.Verdict]
	if !ok || !sha.MatchString(r.Commit) {
		return Written{}, errVerdict
	}
	if r.Number <= 0 || r.Body == "" {
		return Written{}, errWrite
	}
	lines := slices.Clone(r.Lines)
	for i, l := range lines {
		if l.Path == "" || l.Line <= 0 || l.Body == "" || l.Side != "" && l.Side != "LEFT" && l.Side != "RIGHT" {
			return Written{}, errWrite
		}
		if l.Side == "" {
			lines[i].Side = "RIGHT"
		}
	}
	j, _, err := s.writing(ctx, bot, r.Repository)
	if err != nil {
		return Written{}, err
	}
	fields := map[string]any{"event": event, "body": r.Body, "commit_id": r.Commit}
	if len(lines) > 0 {
		fields["comments"] = lines
	}
	at := of(j.pick.Repository, "pulls", strconv.Itoa(r.Number), "reviews")
	if err := j.send(ctx, http.MethodPost, at, fields, nil); err != nil {
		return Written{}, err
	}
	return wrote(j, "pull", r.Number), nil
}

// runPaths is the path of each thing done to a run.
var runPaths = map[string]string{RerunAll: "rerun", RerunFailed: "rerun-failed-jobs", CancelRun: "cancel"}

// again answers nil where the run may be run again: one of a pull
// request, or of a push to a branch that is not the default one. Any
// other may release or deploy, which is a heavy write.
func (j *judge) again(ctx context.Context, id string) error {
	var run struct {
		Event  string `json:"event"`
		Branch string `json:"head_branch"`
	}
	if err := j.read(ctx, &run, of(j.pick.Repository, "actions", "runs", id), nil); err != nil {
		return err
	}
	if run.Event == "pull_request" {
		return nil
	}
	found, err := j.find(ctx, j.pick.Repository)
	if err != nil {
		return err
	}
	parts, err := checkBranch(run.Branch)
	if run.Event != "push" || run.Branch == found.Default || err != nil {
		return errRerun
	}
	head, err := j.head(ctx, run.Branch, parts)
	if err != nil {
		return err
	}
	if head == "" {
		return errRerun
	}
	// A push of a tag names the tag where a branch's names the branch.
	err = j.read(ctx, &object{}, of(j.pick.Repository, append([]string{"git", "ref", "tags"}, parts...)...), nil)
	switch {
	case errors.Is(err, errUnshown):
		return nil
	case err != nil:
		return err
	}
	return errRerun
}

// ControlRun implements Writes.
func (s *service) ControlRun(ctx context.Context, bot string, c RunControl) (Written, error) {
	path, ok := runPaths[c.Action]
	if !ok || c.Run <= 0 {
		return Written{}, errWrite
	}
	j, _, err := s.writing(ctx, bot, c.Repository)
	if err != nil {
		return Written{}, err
	}
	run := strconv.FormatInt(c.Run, 10)
	if c.Action != CancelRun {
		if err := j.again(ctx, run); err != nil {
			return Written{}, err
		}
	}
	if err := j.send(ctx, http.MethodPost, of(j.pick.Repository, "actions", "runs", run, path), nil, nil); err != nil {
		return Written{}, err
	}
	return Written{URL: "https://github.com/" + j.pick.Repository + "/actions/runs/" + run}, nil
}

// Identify implements Writes.
func (s *service) Identify(ctx context.Context, bot, repository string) (int64, error) {
	j, err := s.open(ctx, bot, repository)
	if err != nil {
		return 0, err
	}
	return j.pick.ID, nil
}
