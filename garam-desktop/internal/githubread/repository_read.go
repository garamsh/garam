package githubread

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

var (
	errRef  = errorx.New(errorx.KindInvalidArgument, "ref is the name of a branch or a tag")
	errNone = errorx.New(errorx.KindNotFound, "there is no branch or tag of that name")
	errPath = errorx.New(errorx.KindInvalidArgument, "path is of a file or folder in the repository")
)

// segments splits name at its slashes, and refuses one that would lead
// elsewhere in an address or reach into a fork.
func segments(name string) ([]string, bool) {
	all := strings.Split(name, "/")
	bad := func(s string) bool {
		return s == "" || s == "." || s == ".." || strings.ContainsFunc(s, unicode.IsControl)
	}
	return all, len(name) <= 1000 && !slices.ContainsFunc(all, bad)
}

// object is what a ref points to.
type object struct {
	Object struct {
		Type string `json:"type"`
		SHA  string `json:"sha"`
	} `json:"object"`
}

// commitOf answers the commit of the branch, or else the tag, ref.
func (j *judge) commitOf(ctx context.Context, ref string) (string, error) {
	parts, ok := segments(ref)
	if !ok || strings.ContainsAny(ref, ":~^?*[\\ ") {
		return "", errRef
	}
	var (
		found object
		err   error
	)
	for _, kind := range []string{"heads", "tags"} {
		err = j.read(ctx, &found, of(j.pick.Repository, append([]string{"git", "ref", kind}, parts...)...), nil)
		if !errors.Is(err, errUnshown) {
			break
		}
	}
	if errors.Is(err, errUnshown) {
		return "", errNone
	}
	if err != nil {
		return "", err
	}
	// An annotated tag points to its own object first.
	if found.Object.Type == "tag" && sha.MatchString(found.Object.SHA) {
		err = j.read(ctx, &found, of(j.pick.Repository, "git", "tags", found.Object.SHA), nil)
		if err != nil {
			return "", err
		}
	}
	if found.Object.Type != "commit" || !sha.MatchString(found.Object.SHA) {
		return "", errNone
	}
	return found.Object.SHA, nil
}

// Read implements Repositories.
func (s *service) Read(ctx context.Context, asker string, q RepositoryQuery) (RepositoryAnswer, error) {
	j, err := s.open(ctx, asker, q.Repository)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	home, err := j.confirm(ctx)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	ref := q.Ref
	if ref == "" {
		ref = home.Default
	}
	var a RepositoryAnswer
	switch q.Part {
	case PartFile:
		a, err = j.file(ctx, q, ref)
	case PartHistory:
		a, err = j.history(ctx, q, ref)
	case PartCompare:
		a, err = j.compare(ctx, q, ref)
	case PartBranches:
		a, err = j.named(ctx, q, "branches")
	case PartTags:
		a, err = j.named(ctx, q, "tags")
	case PartReleases:
		a, err = j.releases(ctx, q)
	case PartLabels:
		a, err = j.labels(ctx, q)
	default:
		err = errPart
	}
	if err != nil {
		return RepositoryAnswer{}, err
	}
	a.Default, a.Hidden = home.Default, j.counted()
	return a, nil
}

// slice answers the piece of text that begins at the byte after names,
// and the after of the next.
func slice(text []byte, after string) (string, string, error) {
	from := 0
	if after != "" {
		var err error
		if from, err = strconv.Atoi(after); err != nil || from < 0 {
			return "", "", errorx.New(errorx.KindInvalidArgument, "after is not one an answer gave")
		}
	}
	from = min(from, len(text))
	to := min(from+diffPage, len(text))
	for to < len(text) && to > from && !utf8.RuneStart(text[to]) {
		to--
	}
	next := ""
	if to < len(text) {
		next = strconv.Itoa(to)
	}
	return strings.ToValidUTF8(string(text[from:to]), "�"), next, nil
}

// file answers a folder's entries or a file's content.
func (j *judge) file(ctx context.Context, q RepositoryQuery, ref string) (RepositoryAnswer, error) {
	path := []string{"contents"}
	if trimmed := strings.Trim(q.Path, "/"); trimmed != "" {
		parts, ok := segments(trimmed)
		if !ok {
			return RepositoryAnswer{}, errPath
		}
		path = append(path, parts...)
	}
	commit, err := j.commitOf(ctx, ref)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	at := url.Values{"ref": {commit}}
	got, cut, err := j.ask(ctx, http.MethodGet, of(j.pick.Repository, path...), jsonAnswer, nil, at)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	if cut {
		return RepositoryAnswer{}, errTooBig
	}
	var folder []Entry
	if len(got) > 0 && got[0] == '[' {
		if err := decode(got, &folder); err != nil {
			return RepositoryAnswer{}, err
		}
		return RepositoryAnswer{Entries: folder}, nil
	}
	var file struct {
		Entry
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	if err := decode(got, &file); err != nil {
		return RepositoryAnswer{}, err
	}
	// A link or a submodule has no content of its own here.
	if file.Type != "file" {
		return RepositoryAnswer{Entries: []Entry{file.Entry}}, nil
	}
	content, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
	if err != nil {
		return RepositoryAnswer{}, errLater
	}
	// GitHub puts no content in the answer for a large file.
	if file.Encoding != "base64" {
		if content, cut, err = j.ask(ctx, http.MethodGet, of(j.pick.Repository, path...), rawAnswer, nil, at); err != nil {
			return RepositoryAnswer{}, err
		}
		if cut {
			return RepositoryAnswer{}, errTooBig
		}
	}
	if !utf8.Valid(content) {
		return RepositoryAnswer{Entries: []Entry{file.Entry}}, nil
	}
	a := RepositoryAnswer{}
	a.Content, a.Next, err = slice(content, q.After)
	return a, err
}

// history answers ref's commits, newest first, each message where its
// author and committer may write.
func (j *judge) history(ctx context.Context, q RepositoryQuery, ref string) (RepositoryAnswer, error) {
	tip, err := j.commitOf(ctx, ref)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	var target struct {
		History list[json.RawMessage] `json:"history"`
	}
	repo, err := j.ofRepository(ctx, historyQuery, map[string]any{"oid": tip, "after": cursor(q.After)})
	if err != nil {
		return RepositoryAnswer{}, err
	}
	if err := decode(repo.List, &target); err != nil {
		return RepositoryAnswer{}, err
	}
	a := RepositoryAnswer{Next: target.History.PageInfo.next()}
	for _, raw := range target.History.Nodes {
		var c commit
		if err := decode(raw, &c.Commit); err != nil {
			return RepositoryAnswer{}, err
		}
		if post, ok := j.commit(ctx, c); ok {
			a.Commits = append(a.Commits, post)
		}
	}
	return a, nil
}

// compare answers the diff from base to ref.
func (j *judge) compare(ctx context.Context, q RepositoryQuery, ref string) (RepositoryAnswer, error) {
	base, err := j.commitOf(ctx, q.Base)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	tip, err := j.commitOf(ctx, ref)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	whole, cut, err := j.ask(ctx, http.MethodGet,
		of(j.pick.Repository, "compare", base+"..."+tip), diffAnswer, nil)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	if cut {
		whole = append(slices.Clip(whole), "\n[garam reads no more of this diff]\n"...)
	}
	a := RepositoryAnswer{}
	a.Diff, a.Next, err = slice(whole, q.After)
	return a, err
}

// named answers a page of the branches or tags.
func (j *judge) named(ctx context.Context, q RepositoryQuery, kind string) (RepositoryAnswer, error) {
	params, next, err := paged(q.After, 100)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	var all []struct {
		Name   string `json:"name"`
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err := j.read(ctx, &all, of(j.pick.Repository, kind), params); err != nil {
		return RepositoryAnswer{}, err
	}
	a := RepositoryAnswer{}
	for _, n := range all {
		a.Names = append(a.Names, Named{Name: n.Name, SHA: n.Commit.SHA})
	}
	if len(all) == 100 {
		a.Next = strconv.Itoa(next)
	}
	return a, nil
}

func (j *judge) releases(ctx context.Context, q RepositoryQuery) (RepositoryAnswer, error) {
	params, next, err := paged(q.After, 10)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	var all []struct {
		Tag        string     `json:"tag_name"`
		Name       string     `json:"name"`
		Body       string     `json:"body"`
		Draft      bool       `json:"draft"`
		Prerelease bool       `json:"prerelease"`
		Published  time.Time  `json:"published_at"`
		Author     *restActor `json:"author"`
		Assets     []Asset    `json:"assets"`
	}
	if err := j.read(ctx, &all, of(j.pick.Repository, "releases"), params); err != nil {
		return RepositoryAnswer{}, err
	}
	a := RepositoryAnswer{}
	for _, r := range all {
		release := Release{Tag: r.Tag, Draft: r.Draft, Prerelease: r.Prerelease, Published: r.Published}
		// Only those who may write can edit a release, so its author is
		// the one GitHub may tell a stranger by.
		var by *actor
		if r.Author != nil {
			by = &actor{Type: r.Author.Type, Login: r.Author.Login}
			if by.Type == bot {
				by.Login = strings.TrimSuffix(by.Login, "[bot]")
			}
		}
		if why := j.one(ctx, by); why != "" {
			j.hide(why)
		} else {
			release.Author, release.Name, release.Body, release.Assets = by.Login, r.Name, r.Body, r.Assets
		}
		a.Releases = append(a.Releases, release)
	}
	if len(all) == 10 {
		a.Next = strconv.Itoa(next)
	}
	return a, nil
}

func (j *judge) labels(ctx context.Context, q RepositoryQuery) (RepositoryAnswer, error) {
	params, next, err := paged(q.After, 100)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	var all []struct {
		Name string `json:"name"`
	}
	if err := j.read(ctx, &all, of(j.pick.Repository, "labels"), params); err != nil {
		return RepositoryAnswer{}, err
	}
	a := RepositoryAnswer{}
	for _, l := range all {
		a.Labels = append(a.Labels, l.Name)
	}
	if len(all) == 100 {
		a.Next = strconv.Itoa(next)
	}
	return a, nil
}
