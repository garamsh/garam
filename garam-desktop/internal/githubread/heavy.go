package githubread

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
)

// Heavy is the writes that are hard to take back or leave the repository
// (ADR-0506 decisions 5 and 6). Who may make one, and whether the owner
// is asked first, is the caller's to judge.
type Heavy interface {
	// Switches answers what the owner turned on for the repository.
	Switches(ctx context.Context, bot, repository string) (Switches, error)
	// Unseen says why merging the pull request is the owner's to allow
	// though the switch is on, empty where nothing keeps it from the bot.
	Unseen(ctx context.Context, bot, repository string, number int) (string, error)
	// Merge merges a pull request, or puts it in or takes it out of the
	// merge queue.
	Merge(ctx context.Context, bot string, m Merge) (Written, error)
	// Approve approves a pull request at the commit the bot read.
	Approve(ctx context.Context, bot string, a Approval) (Written, error)
	// StartWorkflow starts a workflow on the default branch.
	StartWorkflow(ctx context.Context, bot string, s Start) (Written, error)
	// Release makes a release, or changes the one of the tag.
	Release(ctx context.Context, bot string, r ReleaseWrite) (Written, error)
}

// The ways a pull request is merged, and into or out of the merge queue.
const (
	MergeCommit = "merge"
	SquashMerge = "squash"
	RebaseMerge = "rebase"
	Enqueue     = "enqueue"
	Dequeue     = "dequeue"
)

// Merge is one merge of the pull request Number, whose head the bot
// reviewed.
type Merge struct {
	Repository string
	Number     int
	Head       string
	How        string
}

// Approval approves the pull request Number at Commit.
type Approval struct {
	Repository string
	Number     int
	Commit     string
	Body       string
}

// Start starts the workflow of the file Workflow.
type Start struct {
	Repository string
	Workflow   string
	Inputs     map[string]string
}

// ReleaseWrite is the release of the tag Tag. A nil member is left as it
// is, or as GitHub has it where the release is new.
type ReleaseWrite struct {
	Repository        string
	Tag               string
	Name, Body        *string
	Draft, Prerelease *bool
}

var (
	errMergeHow = errorx.New(errorx.KindInvalidArgument,
		"a merge names the pull request, the head you reviewed as 40 hexadecimal digits, and one of "+
			"merge, squash, rebase, enqueue and dequeue")
	errHeadMoved = errorx.New(errorx.KindFailedPrecondition,
		"the pull request's head moved since you reviewed it: review it again")
	errBlocked = errorx.New(errorx.KindPermissionDenied,
		"the branch's protection does not let this pull request be merged now, and no tool passes it")
	errNotAllowed = errorx.New(errorx.KindPermissionDenied, "your owner did not allow that workflow")
	errStart      = errorx.New(errorx.KindInvalidArgument, "name one workflow by its file")
)

const workflowDir = ".github/workflows/"

// mergeable are GitHub's states of a pull request that its branch's
// protection lets be merged. One of another state is blocked, behind,
// conflicting or not yet worked out.
var mergeable = []string{"clean", "unstable", "has_hooks"}

const (
	enqueue = `mutation($id:ID!,$head:GitObjectID!){enqueuePullRequest(input:{pullRequestId:$id,expectedHeadOid:$head})` +
		`{clientMutationId}}`
	dequeue = `mutation($id:ID!){dequeuePullRequest(input:{id:$id}){clientMutationId}}`
)

// Switches implements Heavy.
func (s *service) Switches(ctx context.Context, bot, repository string) (Switches, error) {
	j, err := s.open(ctx, bot, repository)
	if err != nil {
		return Switches{}, err
	}
	return j.pick.Switches, nil
}

// asPull is what of a pull request a merge is judged by.
type asPull struct {
	NodeID string `json:"node_id"`
	State  string `json:"state"`
	Draft  bool   `json:"draft"`
	// Mergeable is GitHub's word of its state.
	Mergeable string `json:"mergeable_state"`
	Head      struct {
		SHA  string `json:"sha"`
		Repo *struct {
			ID int64 `json:"id"`
		} `json:"repo"`
	} `json:"head"`
}

func (j *judge) pull(ctx context.Context, number int) (asPull, error) {
	var pull asPull
	err := j.read(ctx, &pull, of(j.pick.Repository, "pulls", strconv.Itoa(number)), nil)
	return pull, err
}

// seenPages bounds what of a pull request is looked through for hidden
// words. One longer is not known to hide none.
const seenPages = 20

// Unseen implements Heavy.
func (s *service) Unseen(ctx context.Context, bot, repository string, number int) (string, error) {
	j, _, err := s.writing(ctx, bot, repository)
	if err != nil {
		return "", err
	}
	pull, err := j.pull(ctx, number)
	if err != nil {
		return "", err
	}
	if pull.Head.Repo == nil || pull.Head.Repo.ID != j.pick.ID {
		return "It comes from a fork.", nil
	}
	ctx = Of(ctx, j.pick.ID)
	for _, part := range []Part{Overview, Comments, Reviews, Threads} {
		q := Query{Repository: repository, Number: number, Part: part}
		for page := 0; ; page++ {
			if page == seenPages {
				return "It is too long to be looked through for words you were not shown.", nil
			}
			answer, err := s.PullRequest(ctx, bot, q)
			if err != nil {
				return "", err
			}
			if slices.ContainsFunc(answer.Hidden, func(h Hidden) bool { return h.Count > 0 }) {
				return "Words in it were hidden from you, which may object to it.", nil
			}
			if q.After = answer.Next; q.After == "" {
				break
			}
		}
	}
	return "", nil
}

// Merge implements Heavy.
func (s *service) Merge(ctx context.Context, bot string, m Merge) (Written, error) {
	how := []string{MergeCommit, SquashMerge, RebaseMerge, Enqueue, Dequeue}
	if m.Number <= 0 || !sha.MatchString(m.Head) || !slices.Contains(how, m.How) {
		return Written{}, errMergeHow
	}
	j, _, err := s.writing(ctx, bot, m.Repository)
	if err != nil {
		return Written{}, err
	}
	pull, err := j.pull(ctx, m.Number)
	if err != nil {
		return Written{}, err
	}
	switch {
	case pull.Head.SHA != m.Head:
		return Written{}, errHeadMoved
	case pull.State != "open" || pull.Draft:
		return Written{}, errNotTaken
	}
	switch m.How {
	case Enqueue:
		// The queue holds the pull request to the branch's rules.
		err = j.mutate(ctx, enqueue, map[string]any{"id": pull.NodeID, "head": m.Head})
	case Dequeue:
		err = j.mutate(ctx, dequeue, map[string]any{"id": pull.NodeID})
	default:
		// The sign-in may pass a protection, so its word is taken first.
		if !slices.Contains(mergeable, pull.Mergeable) {
			return Written{}, errBlocked
		}
		at := of(j.pick.Repository, "pulls", strconv.Itoa(m.Number), "merge")
		err = j.send(ctx, http.MethodPut, at, map[string]any{"sha": m.Head, "merge_method": m.How}, nil)
	}
	if err != nil {
		return Written{}, err
	}
	return wrote(j, "pull", m.Number), nil
}

// mutate makes one write that GitHub offers over GraphQL alone.
func (j *judge) mutate(ctx context.Context, mutation string, variables map[string]any) error {
	var answer struct {
		Errors []struct{} `json:"errors"`
	}
	err := j.send(ctx, http.MethodPost, []string{"graphql"},
		map[string]any{"query": mutation, "variables": variables}, &answer)
	if err == nil && len(answer.Errors) > 0 {
		return errNotTaken
	}
	return err
}

// Approve implements Heavy.
func (s *service) Approve(ctx context.Context, bot string, a Approval) (Written, error) {
	if a.Number <= 0 || !sha.MatchString(a.Commit) {
		return Written{}, errVerdict
	}
	j, _, err := s.writing(ctx, bot, a.Repository)
	if err != nil {
		return Written{}, err
	}
	pull, err := j.pull(ctx, a.Number)
	if err != nil {
		return Written{}, err
	}
	if pull.Head.SHA != a.Commit {
		return Written{}, errHeadMoved
	}
	fields := map[string]any{"event": "APPROVE", "commit_id": a.Commit}
	if a.Body != "" {
		fields["body"] = a.Body
	}
	at := of(j.pick.Repository, "pulls", strconv.Itoa(a.Number), "reviews")
	if err := j.send(ctx, http.MethodPost, at, fields, nil); err != nil {
		return Written{}, err
	}
	return wrote(j, "pull", a.Number), nil
}

// StartWorkflow implements Heavy.
func (s *service) StartWorkflow(ctx context.Context, bot string, st Start) (Written, error) {
	// It is named by its file, with or without the directory.
	file := strings.TrimPrefix(st.Workflow, workflowDir)
	if !workflowPath.MatchString(workflowDir + file) {
		return Written{}, errStart
	}
	j, home, err := s.writing(ctx, bot, st.Repository)
	if err != nil {
		return Written{}, err
	}
	if !slices.Contains(j.pick.Workflows, workflowDir+file) {
		return Written{}, errNotAllowed
	}
	fields := map[string]any{"ref": home.Default}
	if len(st.Inputs) > 0 {
		fields["inputs"] = st.Inputs
	}
	at := of(j.pick.Repository, "actions", "workflows", file, "dispatches")
	if err := j.send(ctx, http.MethodPost, at, fields, nil); err != nil {
		return Written{}, err
	}
	return Written{URL: "https://github.com/" + j.pick.Repository + "/actions/workflows/" + file}, nil
}

// Release implements Heavy.
func (s *service) Release(ctx context.Context, bot string, r ReleaseWrite) (Written, error) {
	parts, err := checkBranch(r.Tag)
	if err != nil {
		return Written{}, errWrite
	}
	j, home, err := s.writing(ctx, bot, r.Repository)
	if err != nil {
		return Written{}, err
	}
	fields := map[string]any{}
	set(fields, "name", r.Name)
	set(fields, "body", r.Body)
	set(fields, "draft", r.Draft)
	set(fields, "prerelease", r.Prerelease)
	var there struct {
		ID int64 `json:"id"`
	}
	err = j.read(ctx, &there, of(j.pick.Repository, append([]string{"releases", "tags"}, parts...)...), nil)
	switch {
	case errors.Is(err, errUnshown):
		// A tag that is not there yet is made on the default branch.
		fields["tag_name"], fields["target_commitish"] = r.Tag, home.Default
		err = j.send(ctx, http.MethodPost, of(j.pick.Repository, "releases"), fields, nil)
	case err == nil && len(fields) == 0:
		return Written{}, errWrite
	case err == nil:
		at := of(j.pick.Repository, "releases", strconv.FormatInt(there.ID, 10))
		err = j.send(ctx, http.MethodPatch, at, fields, nil)
	}
	if err != nil {
		return Written{}, err
	}
	return Written{URL: "https://github.com/" + j.pick.Repository + "/releases/tag/" + r.Tag}, nil
}
