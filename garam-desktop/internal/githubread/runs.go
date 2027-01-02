package githubread

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	// mergeQueue is GitHub's own app, which puts a merge queue's and a
	// merged branch's commits where only writers can send them.
	mergeQueue = "github-merge-queue[bot]"
	bot        = "Bot"
	// ofActions is the app whose checks are the jobs of runs.
	ofActions = "github-actions"
)

// ofQueue begins the branches a merge queue makes, each of which holds a
// pull request's code, a fork's among them, before it landed.
const ofQueue = "gh-readonly-queue/"

var (
	sha = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// queued names the branch a merge group is to land on, the last pull
	// request of it and the commit it is built on.
	queued = regexp.MustCompile(`^gh-readonly-queue/(.+)/pr-([0-9]+)-([0-9a-f]{40})$`)

	errBranch = errorx.New(errorx.KindPermissionDenied,
		"that branch is not read: it holds what someone who may not write to the repository wrote, or may")
	errSHA = errorx.New(errorx.KindInvalidArgument, "sha is a commit's 40 hex digits")
	errJob = errorx.New(errorx.KindInvalidArgument, "that job is not of that run")
)

// restActor is who GitHub's REST API says did something. It names an
// app with [bot] after its slug.
type restActor struct {
	Type  string `json:"type"`
	Login string `json:"login"`
	ID    int64  `json:"id"`
}

// actor is a as GraphQL names one, without the [bot] of an app.
func (a *restActor) actor() *actor {
	if a == nil {
		return nil
	}
	login := a.Login
	if a.Type == bot {
		login = strings.TrimSuffix(login, "[bot]")
	}
	return &actor{Type: a.Type, Login: login, ID: a.ID}
}

// ran is a run as GitHub answers it.
type ran struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Path            string     `json:"path"`
	Event           string     `json:"event"`
	Status          string     `json:"status"`
	Conclusion      string     `json:"conclusion"`
	HeadBranch      string     `json:"head_branch"`
	HeadSHA         string     `json:"head_sha"`
	Attempt         int        `json:"run_attempt"`
	CheckSuite      int64      `json:"check_suite_id"`
	Created         time.Time  `json:"created_at"`
	Actor           *restActor `json:"actor"`
	TriggeringActor *restActor `json:"triggering_actor"`
	Repository      struct {
		ID int64 `json:"id"`
	} `json:"repository"`
	HeadRepository *struct {
		ID int64 `json:"id"`
	} `json:"head_repository"`
}

// jobbed is a job of a run as GitHub answers it.
type jobbed struct {
	Job
	RunID int64 `json:"run_id"`
}

func (r ran) fork(id int64) bool { return r.HeadRepository == nil || r.HeadRepository.ID != id }

// file is where the run's workflow stands. GitHub answers a run's name
// as the workflow worded it from what began it, so a run is told by the
// file alone.
func (r ran) file() string {
	path, _, _ := strings.Cut(r.Path, "@")
	if !workflowPath.MatchString(path) {
		return ""
	}
	return path
}

// run is what of r every read of it gives, with its workflow and branch
// where who began it may word them.
func (j *judge) run(r ran, why Reason) Run {
	run := Run{
		ID: r.ID, Event: r.Event, Status: r.Status, Conclusion: r.Conclusion, SHA: r.HeadSHA,
		Attempt: r.Attempt, Created: r.Created, Fork: r.fork(j.pick.ID),
	}
	if !run.Fork {
		run.Workflow = r.file()
	}
	if why == "" {
		run.Branch = r.HeadBranch
	}
	return run
}

// confirm answers what the picked repository's name leads to now, and
// refuses one the owner did not pick.
func (j *judge) confirm(ctx context.Context) (repository, error) {
	found, err := j.find(ctx, j.pick.Repository)
	if err != nil {
		return repository{}, err
	}
	if found.ID != j.pick.ID {
		return repository{}, errMoved
	}
	return found, nil
}

// unread is why what could not be read hides what hangs on it.
func unread(err error) Reason {
	if errors.Is(err, errLimited) {
		return Limited
	}
	return Unasked
}

// printed answers why what the run r printed may not be given, or
// nothing where every condition of ADR-0506 decision 3 is read and holds.
func (j *judge) printed(ctx context.Context, home repository, r ran) Reason {
	switch {
	case r.fork(j.pick.ID):
		return OfFork
	case !slices.Contains(events, r.Event):
		return ByEvent
	case !slices.Contains(j.pick.Workflows, r.file()):
		return Unallowed
	}
	return j.began(ctx, home, r)
}

// began answers why the words of what began the run r may not be given:
// its branch's name and its jobs'. It asks all of decision 3 but whether
// the owner allowed the workflow.
func (j *judge) began(ctx context.Context, home repository, r ran) Reason {
	why, judged := j.ran[r.ID]
	if !judged {
		why = j.beganOnce(ctx, home, r)
		j.ran[r.ID] = why
	}
	return why
}

func (j *judge) beganOnce(ctx context.Context, home repository, r ran) Reason {
	switch {
	case r.fork(j.pick.ID):
		return OfFork
	case !slices.Contains(events, r.Event):
		return ByEvent
	}
	for _, a := range []*restActor{r.Actor, r.TriggeringActor} {
		if why := j.starter(ctx, home, r.HeadBranch, a); why != "" {
			return why
		}
	}
	switch r.Event {
	case "merge_group":
		return j.queuedHere(ctx, r.HeadBranch)
	case "pull_request":
		return j.pullsHere(ctx, r)
	}
	return ""
}

// headed is a pull request of a commit as GitHub lists one.
type headed struct {
	Number int `json:"number"`
	Head   struct {
		Ref  string `json:"ref"`
		Repo *struct {
			ID int64 `json:"id"`
		} `json:"repo"`
	} `json:"head"`
}

// pullsOf answers the pull requests GitHub lists for commit.
func (j *judge) pullsOf(ctx context.Context, commit string) ([]headed, error) {
	all, read := j.of[commit]
	if read {
		return all, nil
	}
	if err := j.read(ctx, &all, of(j.pick.Repository, "commits", commit, "pulls"), nil); err != nil {
		return nil, err
	}
	j.of[commit] = all
	return all, nil
}

// pullsHere judges the title and body of the pull requests a run of a
// pull request event is of, which a workflow may print.
func (j *judge) pullsHere(ctx context.Context, r ran) Reason {
	if !sha.MatchString(r.HeadSHA) {
		return Untold
	}
	all, err := j.pullsOf(ctx, r.HeadSHA)
	if err != nil {
		return unread(err)
	}
	found := false
	for _, p := range all {
		if p.Head.Ref != r.HeadBranch || p.Head.Repo == nil || p.Head.Repo.ID != j.pick.ID {
			continue
		}
		found = true
		if why := j.wrote(ctx, p.Number); why != "" {
			return why
		}
	}
	if !found {
		return Untold
	}
	return ""
}

// wrote answers why a pull request's title or body was written by
// someone it may not be.
func (j *judge) wrote(ctx context.Context, number int) Reason {
	why, judged := j.pulled[number]
	if !judged {
		why = j.wroteOnce(ctx, number)
		j.pulled[number] = why
	}
	return why
}

func (j *judge) wroteOnce(ctx context.Context, number int) Reason {
	n, err := j.single(ctx, Query{Number: number}, pullOverview, true, nil)
	if err != nil {
		return unread(err)
	}
	body, bodyTold := n.writers()
	title, titleTold := n.Renames.renamers()
	if !bodyTold || !titleTold {
		return Untold
	}
	return j.every(ctx, append(body, title...)...)
}

// starter judges who began or re-ran a run of branch.
func (j *judge) starter(ctx context.Context, home repository, branch string, a *restActor) Reason {
	if a == nil {
		return Untold
	}
	if a.Type != bot || a.Login != mergeQueue {
		return j.one(ctx, a.actor())
	}
	if branch == home.Default {
		return ""
	}
	var held struct {
		Protected bool `json:"protected"`
	}
	path := of(j.pick.Repository, append([]string{"branches"}, strings.Split(branch, "/")...)...)
	if err := j.read(ctx, &held, path, nil); err != nil {
		return unread(err)
	}
	if !held.Protected {
		return ByOthers
	}
	return ""
}

// queuedHere judges the pull request a merge group's branch is of.
func (j *judge) queuedHere(ctx context.Context, branch string) Reason {
	m := queued.FindStringSubmatch(branch)
	if m == nil {
		return Untold
	}
	number, err := strconv.Atoi(m[2])
	if err != nil {
		return Untold
	}
	n, err := j.single(ctx, Query{Number: number}, pullBranches, true, nil)
	if err != nil {
		return unread(err)
	}
	if n.fork(j.pick.ID) {
		return OfFork
	}
	if why := j.wrote(ctx, number); why != "" {
		return why
	}
	// The group holds what was queued before it too, which the branch
	// does not name: it is given only once the base has it.
	var compared struct {
		Status string `json:"status"`
	}
	between := strings.Split(m[1]+"..."+m[3], "/")
	if err := j.read(ctx, &compared, of(j.pick.Repository, append([]string{"compare"}, between...)...), nil); err != nil {
		return unread(err)
	}
	if compared.Status != "behind" && compared.Status != "identical" {
		return Untold
	}
	return ""
}

// Runs implements CI.
func (s *service) Runs(ctx context.Context, asker string, q RunQuery) (CIAnswer, error) {
	j, err := s.open(ctx, asker, q.Repository)
	if err != nil {
		return CIAnswer{}, err
	}
	if q.SHA != "" && !sha.MatchString(q.SHA) {
		return CIAnswer{}, errSHA
	}
	home, err := j.confirm(ctx)
	if err != nil {
		return CIAnswer{}, err
	}
	if q.Run == 0 {
		return j.runs(ctx, q, home)
	}
	var r ran
	id := strconv.FormatInt(q.Run, 10)
	if err := j.read(ctx, &r, of(j.pick.Repository, "actions", "runs", id), nil); err != nil {
		return CIAnswer{}, err
	}
	if r.Repository.ID != j.pick.ID {
		return CIAnswer{}, errMoved
	}
	why := j.printed(ctx, home, r)
	if q.Job != 0 {
		return j.log(ctx, q, r, why)
	}
	return j.jobs(ctx, q, home, r, why)
}

func (j *judge) runs(ctx context.Context, q RunQuery, home repository) (CIAnswer, error) {
	params, next, err := paged(q.After, 30)
	if err != nil {
		return CIAnswer{}, err
	}
	if q.Branch != "" {
		params.Set("branch", q.Branch)
	}
	if q.SHA != "" {
		params.Set("head_sha", q.SHA)
	}
	var all struct {
		Total int   `json:"total_count"`
		Runs  []ran `json:"workflow_runs"`
	}
	if err := j.read(ctx, &all, of(j.pick.Repository, "actions", "runs"), params); err != nil {
		return CIAnswer{}, err
	}
	a := CIAnswer{}
	for _, r := range all.Runs {
		if r.Repository.ID != j.pick.ID {
			return CIAnswer{}, errMoved
		}
		why := j.began(ctx, home, r)
		if why != "" {
			j.hide(why)
		}
		a.Runs = append(a.Runs, j.run(r, why))
	}
	a.Hidden = j.counted()
	if (next-1)*30 < all.Total {
		a.Next = strconv.Itoa(next)
	}
	return a, nil
}

// jobs answers a run with its jobs, and names their steps where why is
// nothing.
func (j *judge) jobs(ctx context.Context, q RunQuery, home repository, r ran, why Reason) (CIAnswer, error) {
	params, next, err := paged(q.After, 100)
	if err != nil {
		return CIAnswer{}, err
	}
	params.Set("filter", "latest")
	var all struct {
		Total int   `json:"total_count"`
		Jobs  []Job `json:"jobs"`
	}
	path := of(j.pick.Repository, "actions", "runs", strconv.FormatInt(r.ID, 10), "jobs")
	if err := j.read(ctx, &all, path, params); err != nil {
		return CIAnswer{}, err
	}
	began := j.began(ctx, home, r)
	run := j.run(r, began)
	a := CIAnswer{Run: &run, Jobs: all.Jobs}
	if why != "" {
		for i := range a.Jobs {
			a.Jobs[i].Steps = nil
		}
		j.hidden[why] += len(a.Jobs)
	}
	if began != "" {
		var names []judged
		for i := range a.Jobs {
			names = append(names, judged{&a.Jobs[i].Name, began})
		}
		if err := j.unname(ctx, home, names); err != nil {
			return CIAnswer{}, err
		}
	}
	a.Hidden = j.counted()
	if (next-1)*100 < all.Total {
		a.Next = strconv.Itoa(next)
	}
	return a, nil
}

// log answers the end of a job's log, and from After what stands
// before what was given.
func (j *judge) log(ctx context.Context, q RunQuery, r ran, why Reason) (CIAnswer, error) {
	given := 0
	if q.After != "" {
		var err error
		if given, err = strconv.Atoi(q.After); err != nil || given < 0 {
			return CIAnswer{}, errorx.New(errorx.KindInvalidArgument, "after is not one a log gave")
		}
	}
	id := strconv.FormatInt(q.Job, 10)
	var job jobbed
	if err := j.read(ctx, &job, of(j.pick.Repository, "actions", "jobs", id), url.Values{}); err != nil {
		return CIAnswer{}, err
	}
	if job.RunID != r.ID {
		return CIAnswer{}, errJob
	}
	if why != "" {
		return CIAnswer{Hidden: []Hidden{{Count: 1, Reason: why}}}, nil
	}
	whole, cut, err := j.logEnd(ctx, of(j.pick.Repository, "actions", "jobs", id, "logs"))
	if err != nil {
		return CIAnswer{}, err
	}
	to := max(len(whole)-given, 0)
	from := max(to-diffPage, 0)
	if from > 0 {
		from = runeStart(whole, from, 1)
	}
	a := CIAnswer{Log: strings.ToValidUTF8(string(whole[from:to]), "�")}
	switch {
	case from > 0:
		a.Next = strconv.Itoa(len(whole) - from)
	case cut:
		a.Log = "[garam reads no further back in this log]\n" + a.Log
	}
	return a, nil
}
