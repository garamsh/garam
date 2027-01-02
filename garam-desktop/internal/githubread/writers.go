package githubread

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// login is a GitHub user's name, which an enterprise's managed users end
// with an underscore and a code. A name of another shape is neither asked
// about nor given.
var login = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

// What one answer spends on asking who may write.
const (
	askedPeople = 50
	askingTime  = 20 * time.Second
)

// actor is who GitHub says did something.
type actor struct {
	Type  string `json:"__typename"`
	Login string `json:"login"`
	// ID is a Bot's number alone.
	ID int64 `json:"databaseId"`
}

// text is something written, with everyone who edited it.
type text struct {
	Author       *actor     `json:"author"`
	Body         string     `json:"body"`
	LastEditedAt *time.Time `json:"lastEditedAt"`
	Editor       *actor     `json:"editor"`
	Edits        *struct {
		PageInfo page `json:"pageInfo"`
		Nodes    []struct {
			Editor *actor `json:"editor"`
		} `json:"nodes"`
	} `json:"userContentEdits"`
}

// renames is the events that renamed a title.
type renames struct {
	PageInfo page `json:"pageInfo"`
	Nodes    []struct {
		Actor *actor `json:"actor"`
	} `json:"nodes"`
}

// judge judges the texts of one answer in one repository, and counts
// what it hid. It asks GitHub who may write for each answer anew.
type judge struct {
	session
	pick   Pick
	asked  map[string]Reason
	hidden map[Reason]int
	until  time.Time
	// limited is set by the first refusal for the rate limit, after
	// which nobody else is asked about.
	limited bool
	// What was judged of a run and of a pull request, and the pull
	// requests of a commit, each read once in an answer.
	ran    map[int64]Reason
	pulled map[int]Reason
	of     map[string][]headed
}

func newJudge(s session, p Pick) *judge {
	return &judge{
		session: s, pick: p, asked: map[string]Reason{}, hidden: map[Reason]int{}, until: s.now().Add(askingTime),
		ran: map[int64]Reason{}, pulled: map[int]Reason{}, of: map[string][]headed{},
	}
}

func (j *judge) hide(why Reason) { j.hidden[why]++ }

func (j *judge) hideMany(why Reason, n int) {
	if n > 0 {
		j.hidden[why] += n
	}
}

// counted answers what was hidden, in the order of the reasons' words.
func (j *judge) counted() []Hidden {
	var all []Hidden
	for why, n := range j.hidden {
		all = append(all, Hidden{Count: n, Reason: why})
	}
	slices.SortFunc(all, func(a, b Hidden) int { return strings.Compare(string(a.Reason), string(b.Reason)) })
	return all
}

// one answers why what a did may not be given, or nothing where it may.
// What cannot be read does not let it be given.
func (j *judge) one(ctx context.Context, a *actor) Reason {
	switch {
	case a == nil:
		return Untold
	case !login.MatchString(a.Login):
		return ByOthers
	case a.Type == "Bot":
		if slices.ContainsFunc(j.pick.Apps, func(app App) bool { return app.Bot == a.ID }) {
			return ""
		}
		return ByOthers
	case a.Type != "User":
		return ByOthers
	}
	key := strings.ToLower(a.Login)
	why, asked := j.asked[key]
	if !asked {
		switch {
		case j.limited:
			return Limited
		case len(j.asked) >= askedPeople || j.now().After(j.until):
			return TooMany
		}
		may, err := j.mayWrite(ctx, a.Login)
		switch {
		case errors.Is(err, errLimited):
			why, j.limited = Limited, true
		case err != nil:
			why = Unasked
		case !may:
			why = ByOthers
		}
		j.asked[key] = why
	}
	return why
}

// mayWrite asks GitHub whether the person may write to the repository.
// It answers maintain as write.
func (j *judge) mayWrite(ctx context.Context, person string) (bool, error) {
	owner, name, _ := strings.Cut(j.pick.Repository, "/")
	got, _, _, err := j.ask(ctx, http.MethodGet,
		[]string{"repos", owner, name, "collaborators", person, "permission"}, jsonAnswer, nil)
	if errors.Is(err, errUnshown) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var answer struct {
		Permission string `json:"permission"`
	}
	if err := json.Unmarshal(got, &answer); err != nil {
		return false, errLater
	}
	return answer.Permission == "admin" || answer.Permission == "write", nil
}

// every answers the first reason any of actors gives.
func (j *judge) every(ctx context.Context, actors ...*actor) Reason {
	for _, a := range actors {
		if why := j.one(ctx, a); why != "" {
			return why
		}
	}
	return ""
}

// writers answers everyone who wrote t, and false where GitHub does not
// tell them all.
func (t text) writers() ([]*actor, bool) {
	actors := []*actor{t.Author}
	if t.LastEditedAt == nil && t.Editor == nil && (t.Edits == nil || len(t.Edits.Nodes) == 0) {
		return actors, true
	}
	if t.Edits == nil || t.Edits.PageInfo.HasNextPage || len(t.Edits.Nodes) == 0 {
		return nil, false
	}
	actors = append(actors, t.Editor)
	for _, e := range t.Edits.Nodes {
		actors = append(actors, e.Editor)
	}
	return actors, true
}

// renamers answers everyone who renamed a title, and false where GitHub
// does not tell them all.
func (r renames) renamers() ([]*actor, bool) {
	var actors []*actor
	for _, e := range r.Nodes {
		actors = append(actors, e.Actor)
	}
	return actors, !r.PageInfo.HasNextPage
}

// body answers t's words where its author and every editor may write,
// and with them the author's name. Where they may not it counts t as
// hidden and answers neither.
func (j *judge) body(ctx context.Context, t text) (words, author string, ok bool) {
	actors, told := t.writers()
	if !told {
		j.hide(Untold)
		return "", "", false
	}
	if why := j.every(ctx, actors...); why != "" {
		j.hide(why)
		return "", "", false
	}
	return t.Body, t.Author.Login, true
}

// title answers words where author and everyone who renamed it may
// write, and else nothing, counted as hidden.
func (j *judge) title(ctx context.Context, words string, author *actor, renamed renames) string {
	actors, told := renamed.renamers()
	if !told {
		j.hide(Untold)
		return ""
	}
	if why := j.every(ctx, append(actors, author)...); why != "" {
		j.hide(why)
		return ""
	}
	return words
}
