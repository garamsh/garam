package githubread

import (
	"context"
	"net/url"
	"strconv"
)

// recent is how many of the default branch's last commits are read for
// the names of its checks.
const recent = 5

// known answers the names of the checks and statuses of the default
// branch's last commits. A fork may write its own workflow, so a check
// or a job of one is named only by a name found here.
func (j *judge) known(ctx context.Context, home repository) (map[string]bool, error) {
	var commits []struct {
		SHA string `json:"sha"`
	}
	params := url.Values{"sha": {home.Default}, "per_page": {strconv.Itoa(recent)}}
	if err := j.read(ctx, &commits, of(j.pick.Repository, "commits"), params); err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, c := range commits[:min(len(commits), recent)] {
		if !sha.MatchString(c.SHA) {
			return nil, errLater
		}
		all := url.Values{"per_page": {"100"}}
		var runs struct {
			Runs []Check `json:"check_runs"`
		}
		if err := j.read(ctx, &runs, of(j.pick.Repository, "commits", c.SHA, "check-runs"), all); err != nil {
			return nil, err
		}
		var set struct {
			Statuses []struct {
				Context string `json:"context"`
			} `json:"statuses"`
		}
		if err := j.read(ctx, &set, of(j.pick.Repository, "commits", c.SHA, "status"), all); err != nil {
			return nil, err
		}
		for _, r := range runs.Runs {
			names[r.Name] = true
		}
		for _, s := range set.Statuses {
			names[s.Context] = true
		}
	}
	return names, nil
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

// headHere says whether commit is the head of a branch of the
// repository. A fork's commit is none.
func (j *judge) headHere(ctx context.Context, commit string) (bool, error) {
	var branches []struct {
		Name string `json:"name"`
	}
	err := j.read(ctx, &branches, of(j.pick.Repository, "commits", commit, "branches-where-head"), nil)
	return len(branches) > 0, err
}
