package githubread

import (
	"context"
	"net/url"
	"slices"
	"strconv"
)

// Checks implements CI.
func (s *service) Checks(ctx context.Context, asker string, q CheckQuery) (CIAnswer, error) {
	j, err := s.open(ctx, asker, q.Repository)
	if err != nil {
		return CIAnswer{}, err
	}
	home, err := j.confirm(ctx)
	if err != nil {
		return CIAnswer{}, err
	}
	if q.Check != 0 {
		return j.notes(ctx, q, home)
	}
	commit, ours := q.SHA, false
	if commit == "" && q.Number != 0 {
		n, err := j.single(ctx, Query{Number: q.Number}, pullBranches, true, nil)
		if err != nil {
			return CIAnswer{}, err
		}
		commit, ours = n.HeadRefOid, !n.fork(j.pick.ID)
	}
	if !sha.MatchString(commit) {
		return CIAnswer{}, errSHA
	}
	if q.SHA != "" {
		if ours, err = j.headHere(ctx, commit); err != nil {
			return CIAnswer{}, err
		}
	}
	a, err := j.checks(ctx, q, commit)
	if err != nil {
		return CIAnswer{}, err
	}
	if err := j.named(ctx, home, commit, ours, a.Checks); err != nil {
		return CIAnswer{}, err
	}
	a.Hidden = j.counted()
	return a, nil
}

// named leaves each check of commit the name it may be given by. A job's
// is judged as its run's are: a commit of the repository's own carries
// the checks of runs that anyone began, and of a fork's with the same
// commit. Any other is the commit's, which ours says is the
// repository's.
func (j *judge) named(ctx context.Context, home repository, commit string, ours bool, checks []Check) error {
	var runs map[int64]ran
	var names []judged
	for i := range checks {
		c := &checks[i]
		why := Reason("")
		if !ours {
			why = OfFork
		}
		if c.App == ofActions {
			if runs == nil {
				var all struct {
					Runs []ran `json:"workflow_runs"`
				}
				params := url.Values{"head_sha": {commit}, "per_page": {"100"}}
				if err := j.read(ctx, &all, of(j.pick.Repository, "actions", "runs"), params); err != nil {
					return err
				}
				runs = map[int64]ran{}
				for _, r := range all.Runs {
					if r.Repository.ID == j.pick.ID {
						runs[r.CheckSuite] = r
					}
				}
			}
			if r, ok := runs[c.suite]; ok {
				why = j.began(ctx, home, r)
			} else {
				why = Untold
			}
		}
		names = append(names, judged{&c.Name, why})
	}
	return j.unname(ctx, home, names)
}

func (j *judge) checks(ctx context.Context, q CheckQuery, commit string) (CIAnswer, error) {
	params, next, err := paged(q.After, 100)
	if err != nil {
		return CIAnswer{}, err
	}
	var runs struct {
		Total int `json:"total_count"`
		Runs  []struct {
			Check
			App struct {
				Slug string `json:"slug"`
			} `json:"app"`
			Suite struct {
				ID int64 `json:"id"`
			} `json:"check_suite"`
		} `json:"check_runs"`
	}
	if err := j.read(ctx, &runs, of(j.pick.Repository, "commits", commit, "check-runs"), params); err != nil {
		return CIAnswer{}, err
	}
	a := CIAnswer{}
	for _, r := range runs.Runs {
		check := r.Check
		check.App, check.suite = r.App.Slug, r.Suite.ID
		a.Checks = append(a.Checks, check)
	}
	if (next-1)*100 < runs.Total {
		a.Next = strconv.Itoa(next)
	}
	if q.After != "" {
		return a, nil
	}
	var set struct {
		Total    int `json:"total_count"`
		Statuses []struct {
			Context string `json:"context"`
			State   string `json:"state"`
		} `json:"statuses"`
	}
	params.Del("page")
	if err := j.read(ctx, &set, of(j.pick.Repository, "commits", commit, "status"), params); err != nil {
		return CIAnswer{}, err
	}
	j.hideMany(Cut, set.Total-len(set.Statuses))
	for _, s := range set.Statuses {
		a.Checks = append(a.Checks, Check{Name: s.Context, Status: "completed", Conclusion: s.State})
		if s.State == "pending" {
			a.Checks[len(a.Checks)-1] = Check{Name: s.Context, Status: s.State}
		}
	}
	return a, nil
}

// notes answers the annotations of a check: of a job's where its run's
// log may be read, and of another app's where the owner trusts the app. A
// private app the owner does not own has no number to be known by, and is
// answered as one not trusted.
func (j *judge) notes(ctx context.Context, q CheckQuery, home repository) (CIAnswer, error) {
	params, next, err := paged(q.After, 50)
	if err != nil {
		return CIAnswer{}, err
	}
	id := strconv.FormatInt(q.Check, 10)
	var check struct {
		HeadSHA string `json:"head_sha"`
		App     struct {
			Slug string `json:"slug"`
			ID   int64  `json:"id"`
		} `json:"app"`
	}
	if err := j.read(ctx, &check, of(j.pick.Repository, "check-runs", id), nil); err != nil {
		return CIAnswer{}, err
	}
	var why Reason
	switch {
	case check.App.Slug == ofActions:
		var job jobbed
		if err := j.read(ctx, &job, of(j.pick.Repository, "actions", "jobs", id), nil); err != nil {
			return CIAnswer{}, err
		}
		var r ran
		path := of(j.pick.Repository, "actions", "runs", strconv.FormatInt(job.RunID, 10))
		if err := j.read(ctx, &r, path, nil); err != nil {
			return CIAnswer{}, err
		}
		why = j.printed(ctx, home, r)
	case !slices.ContainsFunc(j.pick.Apps, func(app App) bool { return app.ID != 0 && app.ID == check.App.ID }):
		why = ByApp
	default:
		why = j.headOfOurs(ctx, check.HeadSHA)
	}
	if why != "" {
		return CIAnswer{Hidden: []Hidden{{Count: 1, Reason: why}}}, nil
	}
	var all []struct {
		Path    string `json:"path"`
		Line    int    `json:"start_line"`
		Level   string `json:"annotation_level"`
		Message string `json:"message"`
	}
	if err := j.read(ctx, &all, of(j.pick.Repository, "check-runs", id, "annotations"), params); err != nil {
		return CIAnswer{}, err
	}
	a := CIAnswer{}
	for _, n := range all {
		a.Notes = append(a.Notes, Note{Path: n.Path, Line: n.Line, Level: n.Level, Message: n.Message})
	}
	if len(all) == 50 {
		a.Next = strconv.Itoa(next)
	}
	return a, nil
}
