package githubread

import (
	"context"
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
	if err != nil || ours {
		return a, err
	}
	var names []*string
	for i := range a.Checks {
		names = append(names, &a.Checks[i].Name)
	}
	a.Hidden, err = j.unname(ctx, home, names)
	if err != nil {
		return CIAnswer{}, err
	}
	return a, nil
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
		} `json:"check_runs"`
	}
	if err := j.read(ctx, &runs, of(j.pick.Repository, "commits", commit, "check-runs"), params); err != nil {
		return CIAnswer{}, err
	}
	a := CIAnswer{}
	for _, r := range runs.Runs {
		check := r.Check
		check.App = r.App.Slug
		a.Checks = append(a.Checks, check)
	}
	if (next-1)*100 < runs.Total {
		a.Next = strconv.Itoa(next)
	}
	if q.After != "" {
		return a, nil
	}
	var set struct {
		Statuses []struct {
			Context string `json:"context"`
			State   string `json:"state"`
		} `json:"statuses"`
	}
	params.Del("page")
	if err := j.read(ctx, &set, of(j.pick.Repository, "commits", commit, "status"), params); err != nil {
		return CIAnswer{}, err
	}
	for _, s := range set.Statuses {
		a.Checks = append(a.Checks, Check{Name: s.Context, Status: "completed", Conclusion: s.State})
		if s.State == "pending" {
			a.Checks[len(a.Checks)-1] = Check{Name: s.Context, Status: s.State}
		}
	}
	return a, nil
}

// notes answers the annotations of a check: of a job's where its run's
// log may be read, and of another app's where the owner trusts the app.
func (j *judge) notes(ctx context.Context, q CheckQuery, home repository) (CIAnswer, error) {
	params, next, err := paged(q.After, 50)
	if err != nil {
		return CIAnswer{}, err
	}
	id := strconv.FormatInt(q.Check, 10)
	var check struct {
		App struct {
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
