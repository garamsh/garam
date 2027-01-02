package githubread

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// diffPage is the most bytes of a diff one answer holds.
const diffPage = 60_000

var (
	errMoved = errorx.New(errorx.KindFailedPrecondition,
		"that name leads to another repository now; your owner has to pick it again")
	errChanged = errorx.New(errorx.KindFailedPrecondition,
		"what that piece was of changed since; read it again from its start")
	errPart = errorx.New(errorx.KindInvalidArgument, "there is no such part to read")
)

type page struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

func (p page) next() string {
	if p.HasNextPage {
		return p.EndCursor
	}
	return ""
}

// list is one page of a connection of GitHub's.
type list[T any] struct {
	PageInfo   page `json:"pageInfo"`
	TotalCount int  `json:"totalCount"`
	Nodes      []T  `json:"nodes"`
}

// node is a pull request or an issue. Its text's author is its title's
// first writer too.
type node struct {
	text
	Number    int       `json:"number"`
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updatedAt"`
	Title     string    `json:"title"`
	Labels    list[struct {
		Name string `json:"name"`
	}] `json:"labels"`
	Renames renames `json:"timelineItems"`
	// Moved holds the events that moved an issue here.
	Moved list[struct{}] `json:"moved"`

	IsDraft           bool   `json:"isDraft"`
	BaseRefName       string `json:"baseRefName"`
	HeadRefName       string `json:"headRefName"`
	HeadRefOid        string `json:"headRefOid"`
	IsCrossRepository bool   `json:"isCrossRepository"`
	HeadRepository    *struct {
		DatabaseID int64 `json:"databaseId"`
	} `json:"headRepository"`
	ChangedFiles int `json:"changedFiles"`
	Additions    int `json:"additions"`
	Deletions    int `json:"deletions"`
}

// fork says whether the head is not surely in the repository id.
func (n node) fork(id int64) bool {
	return n.IsCrossRepository || n.HeadRepository == nil || n.HeadRepository.DatabaseID != id
}

type said struct {
	text
	CreatedAt time.Time `json:"createdAt"`
	State     string    `json:"state"`
}

type thread struct {
	IsResolved bool       `json:"isResolved"`
	Path       string     `json:"path"`
	Line       int        `json:"line"`
	Comments   list[said] `json:"comments"`
}

type commit struct {
	Commit struct {
		Oid           string    `json:"oid"`
		Message       string    `json:"message"`
		CommittedDate time.Time `json:"committedDate"`
		Parents       struct {
			TotalCount int `json:"totalCount"`
		} `json:"parents"`
		Authors list[struct {
			User *actor `json:"user"`
		}] `json:"authors"`
		Committer *struct {
			User *actor `json:"user"`
		} `json:"committer"`
		Signature *struct {
			IsValid           bool `json:"isValid"`
			WasSignedByGitHub bool `json:"wasSignedByGitHub"`
		} `json:"signature"`
	} `json:"commit"`
}

type file struct {
	Path       string `json:"path"`
	ChangeType string `json:"changeType"`
	Additions  int    `json:"additions"`
	Deletions  int    `json:"deletions"`
}

// held is what a query answers of the repository.
type held struct {
	DatabaseID  int64           `json:"databaseId"`
	Name        string          `json:"nameWithOwner"`
	PullRequest json.RawMessage `json:"pullRequest"`
	Issue       json.RawMessage `json:"issue"`
	List        json.RawMessage `json:"list"`
}

// open answers what one answer to bot about repository is judged and
// asked by.
func (s *service) open(ctx context.Context, bot, repository string) (*judge, error) {
	pick, err := s.picked(ctx, repository)
	// The name may have been picked again for another repository since the
	// caller judged it.
	if seen := Seen(ctx); err == nil && seen != 0 && pick.ID != seen {
		return nil, errMoved
	}
	if err != nil {
		return nil, err
	}
	connector, err := s.given(ctx, bot)
	if err != nil {
		return nil, err
	}
	return newJudge(session{s, connector}, pick), nil
}

// ofRepository asks query of the picked repository, and reads nothing of
// one its name leads to now and the owner did not pick.
func (j *judge) ofRepository(ctx context.Context, query string, variables map[string]any) (held, error) {
	owner, name, _ := strings.Cut(j.pick.Repository, "/")
	variables["owner"], variables["name"] = owner, name
	var data struct {
		Repository *held `json:"repository"`
	}
	if err := j.query(ctx, query, variables, &data); err != nil {
		return held{}, err
	}
	if data.Repository == nil {
		return held{}, errUnshown
	}
	// The query follows a new name, and what asks who may write does not.
	if data.Repository.DatabaseID != j.pick.ID || !strings.EqualFold(data.Repository.Name, j.pick.Repository) {
		return held{}, errMoved
	}
	return *data.Repository, nil
}

func decode(raw json.RawMessage, into any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return errUnshown
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return errLater
	}
	return nil
}

func cursor(after string) any {
	if after == "" {
		return nil
	}
	return after
}

// item is what of n every read of it gives.
func (j *judge) item(ctx context.Context, n node, pull bool) Item {
	item := Item{Number: n.Number, State: strings.ToLower(n.State), Updated: n.UpdatedAt}
	if len(n.Moved.Nodes) > 0 {
		j.hide(Untold)
	} else {
		item.Title = j.title(ctx, n.Title, n.Author, n.Renames)
	}
	if j.one(ctx, n.Author) == "" {
		item.Author = n.Author.Login
	}
	for _, label := range n.Labels.Nodes {
		item.Labels = append(item.Labels, label.Name)
	}
	j.hideMany(Cut, n.Labels.TotalCount-len(n.Labels.Nodes))
	if pull {
		item.Draft, item.Base, item.HeadSHA = n.IsDraft, n.BaseRefName, n.HeadRefOid
		item.Fork = n.fork(j.pick.ID)
		if j.withheld(ctx, n) == "" {
			item.Head = n.HeadRefName
		}
	}
	return item
}

func (j *judge) posts(ctx context.Context, all []said) []Post {
	var posts []Post
	for _, c := range all {
		// A review not yet submitted is its writer's alone.
		if c.State == "PENDING" {
			continue
		}
		words, author, ok := j.body(ctx, c.text)
		if ok {
			posts = append(posts, Post{Author: author, At: c.CreatedAt, Body: words, State: strings.ToLower(c.State)})
		}
	}
	return posts
}

// listed answers a page of the pull requests or issues of q's state.
func (j *judge) listed(ctx context.Context, q Query, query string, pull bool) (Answer, error) {
	state := q.State
	if state == "" {
		state = Open
	}
	if state != Open && state != Closed && (state != Merged || !pull) {
		return Answer{}, errorx.New(errorx.KindInvalidArgument, "there is no such state to list")
	}
	repo, err := j.ofRepository(ctx, query, map[string]any{
		"after": cursor(q.After), "states": []string{strings.ToUpper(string(state))},
	})
	if err != nil {
		return Answer{}, err
	}
	var nodes list[node]
	if err := decode(repo.List, &nodes); err != nil {
		return Answer{}, err
	}
	a := Answer{Next: nodes.PageInfo.next()}
	for _, n := range nodes.Nodes {
		a.Items = append(a.Items, j.item(ctx, n, pull))
	}
	a.Hidden = j.counted()
	return a, nil
}

// single asks query of the pull request or issue q names and answers it,
// with its list where the query has one.
func (j *judge) single(ctx context.Context, q Query, query string, pull bool, part any) (node, error) {
	variables := map[string]any{"number": q.Number}
	if query != pullBranches {
		variables["after"] = cursor(q.After)
	}
	repo, err := j.ofRepository(ctx, query, variables)
	if err != nil {
		return node{}, err
	}
	raw := repo.Issue
	if pull {
		raw = repo.PullRequest
	}
	var n node
	if err := decode(raw, &n); err != nil {
		return node{}, err
	}
	if part != nil {
		var with struct {
			List json.RawMessage `json:"list"`
		}
		if err := decode(raw, &with); err != nil {
			return node{}, err
		}
		err = decode(with.List, part)
	}
	return n, err
}

func (j *judge) overview(ctx context.Context, q Query, query string, pull bool) (Answer, error) {
	n, err := j.single(ctx, q, query, pull, nil)
	if err != nil {
		return Answer{}, err
	}
	item := j.item(ctx, n, pull)
	if len(n.Moved.Nodes) > 0 {
		j.hide(Untold)
	} else {
		item.Body, _, _ = j.body(ctx, n.text)
	}
	a := Answer{Item: &item}
	if pull && j.withheld(ctx, n) != "" {
		a.Totals = &Totals{Files: n.ChangedFiles, Additions: n.Additions, Deletions: n.Deletions}
	}
	a.Hidden = j.counted()
	return a, nil
}

func (j *judge) comments(ctx context.Context, q Query, query string, pull bool) (Answer, error) {
	var comments list[said]
	n, err := j.single(ctx, q, query, pull, &comments)
	if err != nil {
		return Answer{}, err
	}
	a := Answer{Next: comments.PageInfo.next()}
	// A moved issue's comments came with it, and who edited them in the
	// repository it left is not told.
	if len(n.Moved.Nodes) > 0 {
		j.hideMany(Untold, len(comments.Nodes))
	} else {
		a.Posts = j.posts(ctx, comments.Nodes)
	}
	a.Hidden = j.counted()
	return a, nil
}

// PullRequest implements Service.
func (s *service) PullRequest(ctx context.Context, bot string, q Query) (Answer, error) {
	j, err := s.open(ctx, bot, q.Repository)
	if err != nil {
		return Answer{}, err
	}
	if q.Number == 0 {
		return j.listed(ctx, q, listPulls, true)
	}
	switch q.Part {
	case "", Overview:
		return j.overview(ctx, q, pullOverview, true)
	case Comments:
		return j.comments(ctx, q, pullComments, true)
	case Reviews:
		return j.comments(ctx, q, pullReviews, true)
	case Threads:
		return j.threads(ctx, q)
	case Commits:
		return j.commits(ctx, q)
	case Files:
		return j.files(ctx, q)
	case Diff:
		return j.diff(ctx, q)
	}
	return Answer{}, errPart
}

// Issue implements Service.
func (s *service) Issue(ctx context.Context, bot string, q Query) (Answer, error) {
	j, err := s.open(ctx, bot, q.Repository)
	if err != nil {
		return Answer{}, err
	}
	if q.Number == 0 {
		return j.listed(ctx, q, listIssues, false)
	}
	switch q.Part {
	case "", Overview:
		return j.overview(ctx, q, issueOverview, false)
	case Comments:
		return j.comments(ctx, q, issueComments, false)
	}
	return Answer{}, errPart
}

func (j *judge) threads(ctx context.Context, q Query) (Answer, error) {
	var threads list[thread]
	n, err := j.single(ctx, q, pullThreads, true, &threads)
	if err != nil {
		return Answer{}, err
	}
	withheld := j.withheld(ctx, n) != ""
	a := Answer{Next: threads.PageInfo.next()}
	for _, t := range threads.Nodes {
		posts := j.posts(ctx, t.Comments.Nodes)
		if t.Comments.PageInfo.HasNextPage {
			j.hideMany(Cut, max(t.Comments.TotalCount-len(t.Comments.Nodes), 1))
		}
		for i := range posts {
			// A thread's comment has no verdict, only whether it was sent.
			posts[i].State = ""
			posts[i].Resolved = t.IsResolved
			// A path is words the writer of the branch chose.
			if !withheld {
				posts[i].Path, posts[i].Line = t.Path, t.Line
			}
		}
		a.Posts = append(a.Posts, posts...)
	}
	a.Hidden = j.counted()
	return a, nil
}

// commits gives the messages of commits whose authors and committer may
// all write. A merge's message is not given: GitHub puts into it the
// names and titles of what was merged, whoever wrote them.
func (j *judge) commits(ctx context.Context, q Query) (Answer, error) {
	var commits list[commit]
	n, err := j.single(ctx, q, pullCommits, true, &commits)
	if err != nil {
		return Answer{}, err
	}
	if n.fork(j.pick.ID) {
		return Answer{Hidden: []Hidden{{Count: commits.TotalCount, Reason: OfFork}}}, nil
	}
	a := Answer{Next: commits.PageInfo.next()}
	for _, c := range commits.Nodes {
		if post, ok := j.commit(ctx, c); ok {
			a.Posts = append(a.Posts, post)
		}
	}
	a.Hidden = j.counted()
	return a, nil
}

// commit answers c's message where every author it names and its
// committer may write, and else counts it as hidden. A merge's is never
// given.
func (j *judge) commit(ctx context.Context, c commit) (Post, bool) {
	authors := c.Commit.Authors
	if c.Commit.Parents.TotalCount > 1 || authors.PageInfo.HasNextPage || len(authors.Nodes) == 0 {
		j.hide(Untold)
		return Post{}, false
	}
	var committer *actor
	if c.Commit.Committer != nil {
		committer = c.Commit.Committer.User
	}
	var actors []*actor
	for _, author := range authors.Nodes {
		actors = append(actors, author.User)
	}
	// GitHub commits for a person in its own name, and signs what it
	// commits so.
	sig := c.Commit.Signature
	ofGitHub := sig != nil && sig.IsValid && sig.WasSignedByGitHub &&
		(committer == nil || committer.Login == "web-flow")
	if !ofGitHub {
		actors = append(actors, committer)
	}
	if why := j.every(ctx, actors...); why != "" {
		j.hide(why)
		return Post{}, false
	}
	return Post{
		Author: authors.Nodes[0].User.Login, At: c.Commit.CommittedDate, Body: c.Commit.Message, Commit: c.Commit.Oid,
	}, true
}

func (j *judge) files(ctx context.Context, q Query) (Answer, error) {
	var files list[file]
	n, err := j.single(ctx, q, pullFiles, true, &files)
	if err != nil {
		return Answer{}, err
	}
	if why := j.withheld(ctx, n); why != "" {
		return countedOnly(n, why), nil
	}
	a := Answer{Next: files.PageInfo.next()}
	for _, f := range files.Nodes {
		a.Files = append(a.Files, File{
			Path: f.Path, Change: strings.ToLower(f.ChangeType), Additions: f.Additions, Deletions: f.Deletions,
		})
	}
	return a, nil
}

// withheld answers why the branch's name, its paths and its diff are not
// given, or nothing where they may be.
func (j *judge) withheld(ctx context.Context, n node) Reason {
	if n.fork(j.pick.ID) {
		return OfFork
	}
	return j.one(ctx, n.Author)
}

// runeStart answers the start of the rune at, looked for step by step,
// and at itself where the bytes there are no text.
func runeStart(b []byte, at, step int) int {
	for i := at; i >= 0 && i < len(b) && i > at-utf8.UTFMax && i < at+utf8.UTFMax; i += step {
		if utf8.RuneStart(b[i]) {
			return i
		}
	}
	return at
}

// countedOnly is all that is given of the changes of a pull request
// whose branch is withheld.
func countedOnly(n node, why Reason) Answer {
	return Answer{
		Totals: &Totals{Files: n.ChangedFiles, Additions: n.Additions, Deletions: n.Deletions},
		Hidden: []Hidden{{Count: n.ChangedFiles, Reason: why}},
	}
}

func (j *judge) diff(ctx context.Context, q Query) (Answer, error) {
	// After names the head the piece before was read at, and where in the
	// diff it ended.
	head, from := "", 0
	if q.After != "" {
		var at string
		var err error
		var ok bool
		head, at, ok = strings.Cut(q.After, ":")
		if from, err = strconv.Atoi(at); !ok || err != nil || from < 0 {
			return Answer{}, errorx.New(errorx.KindInvalidArgument, "after is not one a diff gave")
		}
	}
	n, err := j.single(ctx, q, pullBranches, true, nil)
	if err != nil {
		return Answer{}, err
	}
	if why := j.withheld(ctx, n); why != "" {
		return countedOnly(n, why), nil
	}
	if q.After != "" && head != n.HeadRefOid {
		return Answer{}, errChanged
	}
	owner, name, _ := strings.Cut(j.pick.Repository, "/")
	whole, _, cut, err := j.ask(ctx, http.MethodGet,
		[]string{"repos", owner, name, "pulls", strconv.Itoa(q.Number)}, diffAnswer, nil)
	if err != nil {
		return Answer{}, err
	}
	if cut {
		whole = append(slices.Clip(whole), "\n[garam reads no more of this diff]\n"...)
	}
	from = min(from, len(whole))
	to := min(from+diffPage, len(whole))
	if to < len(whole) {
		to = runeStart(whole, to, -1)
	}
	a := Answer{Diff: strings.ToValidUTF8(string(whole[from:to]), "�")}
	if to < len(whole) {
		a.Next = n.HeadRefOid + ":" + strconv.Itoa(to)
	}
	return a, nil
}
