package githubread

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// What is read for the names the default branch knows: its last pushed
// runs, and its last commits for the checks and statuses that are no
// job's.
const (
	recentRuns    = 10
	recentCommits = 5
)

// known answers the names of the default branch's own checks and
// statuses. A fork may write its own workflow, so a check or a job of one
// is named only by a name found here. A merge brings the merged commits
// into the branch's history, so only the commits of the branch's first
// parents are read, and jobs' names only from runs pushed to it.
func (j *judge) known(ctx context.Context, home repository) (map[string]bool, error) {
	names := map[string]bool{}
	if err := j.pushed(ctx, home, names); err != nil {
		return nil, err
	}
	stood, err := j.stood(ctx, home)
	if err != nil {
		return nil, err
	}
	all := url.Values{"per_page": {"100"}}
	for _, commit := range stood {
		var runs struct {
			Runs []struct {
				Name string `json:"name"`
				App  struct {
					Slug string `json:"slug"`
				} `json:"app"`
			} `json:"check_runs"`
		}
		if err := j.read(ctx, &runs, of(j.pick.Repository, "commits", commit, "check-runs"), all); err != nil {
			return nil, err
		}
		var set struct {
			Statuses []struct {
				Context string `json:"context"`
			} `json:"statuses"`
		}
		if err := j.read(ctx, &set, of(j.pick.Repository, "commits", commit, "status"), all); err != nil {
			return nil, err
		}
		for _, r := range runs.Runs {
			// A job's check also stands on a commit that anyone's
			// event ran on.
			if r.App.Slug != ofActions {
				names[r.Name] = true
			}
		}
		for _, s := range set.Statuses {
			names[s.Context] = true
		}
	}
	return names, nil
}

// pushed adds to names the jobs of the runs pushed to the default branch.
func (j *judge) pushed(ctx context.Context, home repository, names map[string]bool) error {
	var all struct {
		Runs []ran `json:"workflow_runs"`
	}
	params := url.Values{"branch": {home.Default}, "event": {"push"}, "per_page": {strconv.Itoa(recentRuns)}}
	if err := j.read(ctx, &all, of(j.pick.Repository, "actions", "runs"), params); err != nil {
		return err
	}
	for _, r := range all.Runs {
		// A fork's branch may bear the default's name.
		if r.Event != "push" || r.HeadBranch != home.Default || r.Repository.ID != j.pick.ID || r.fork(j.pick.ID) {
			continue
		}
		var run struct {
			Jobs []Job `json:"jobs"`
		}
		path := of(j.pick.Repository, "actions", "runs", strconv.FormatInt(r.ID, 10), "jobs")
		if err := j.read(ctx, &run, path, url.Values{"per_page": {"100"}}); err != nil {
			return err
		}
		for _, job := range run.Jobs {
			names[job.Name] = true
		}
	}
	return nil
}

// stood answers the last commits of the default branch's line: from its
// head by first parents. A branch stood at each of them, but for a fork's
// that a writer moved it forward to all at once.
func (j *judge) stood(ctx context.Context, home repository) ([]string, error) {
	var commits []struct {
		SHA     string `json:"sha"`
		Parents []struct {
			SHA string `json:"sha"`
		} `json:"parents"`
	}
	params := url.Values{"sha": {home.Default}, "per_page": {"100"}}
	if err := j.read(ctx, &commits, of(j.pick.Repository, "commits"), params); err != nil {
		return nil, err
	}
	first := map[string]string{}
	for _, c := range commits {
		first[c.SHA] = ""
		if len(c.Parents) > 0 {
			first[c.SHA] = c.Parents[0].SHA
		}
	}
	var stood []string
	if len(commits) == 0 {
		return stood, nil
	}
	for at := commits[0].SHA; at != "" && len(stood) < recentCommits; {
		if !sha.MatchString(at) {
			return nil, errLater
		}
		stood = append(stood, at)
		next, listed := first[at]
		if !listed {
			break
		}
		at = next
	}
	return stood, nil
}

// judged is the name of a check or a job, and why it may not be given
// for its own sake, or nothing where it may.
type judged struct {
	name *string
	why  Reason
}

// unname takes away each name that may not be given for its own sake and
// that the default branch does not know, counted as hidden.
func (j *judge) unname(ctx context.Context, home repository, names []judged) error {
	var known map[string]bool
	for _, n := range names {
		if n.why == "" {
			continue
		}
		if known == nil {
			var err error
			if known, err = j.known(ctx, home); err != nil {
				return err
			}
		}
		if !known[*n.name] {
			*n.name = ""
			j.hide(n.why)
		}
	}
	return nil
}

// headOfOurs answers why what an app wrote of commit may not be given,
// or nothing where the commit is a branch's head. An app's notes repeat
// the paths and lines of the code it read.
func (j *judge) headOfOurs(ctx context.Context, commit string) Reason {
	if !sha.MatchString(commit) {
		return Untold
	}
	here, err := j.headHere(ctx, commit)
	switch {
	case err != nil:
		return unread(err)
	case !here:
		return OfFork
	}
	return ""
}

// headHere says whether commit is the head of a branch of the
// repository other than the merge queue's. A fork's commit is none.
func (j *judge) headHere(ctx context.Context, commit string) (bool, error) {
	var branches []struct {
		Name string `json:"name"`
	}
	err := j.read(ctx, &branches, of(j.pick.Repository, "commits", commit, "branches-where-head"), nil)
	for _, b := range branches {
		if !strings.HasPrefix(b.Name, ofQueue) {
			return true, err
		}
	}
	return false, err
}
