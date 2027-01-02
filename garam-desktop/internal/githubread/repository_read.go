package githubread

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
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

// folderLimit is the most entries of a folder one answer holds.
const folderLimit = 1000

// segments splits name at its slashes and escapes each for an address,
// and refuses a name that would lead elsewhere in one.
func segments(name string) ([]string, bool) {
	all := strings.Split(name, "/")
	bad := func(s string) bool {
		return s == "" || s == "." || s == ".." || strings.ContainsFunc(s, unicode.IsControl)
	}
	if len(name) > 1000 || slices.ContainsFunc(all, bad) {
		return nil, false
	}
	// An address is joined from escaped parts, and GitHub takes a name
	// that holds a percent sign.
	for i, s := range all {
		all[i] = url.PathEscape(s)
	}
	return all, true
}

// object is what a ref points to.
type object struct {
	Ref    string `json:"ref"`
	Object struct {
		Type string `json:"type"`
		SHA  string `json:"sha"`
	} `json:"object"`
}

// commitOf answers the commit of the branch, or else the tag, ref. Only
// such a name leads to one: GitHub serves a fork's commits by their own
// names, by a pull request's ref and by owner:branch.
func (j *judge) commitOf(ctx context.Context, ref string) (string, error) {
	parts, ok := segments(ref)
	if !ok || sha.MatchString(strings.ToLower(ref)) || strings.HasPrefix(ref, "refs/") ||
		strings.ContainsAny(ref, ":~^?*[\\ ") {
		return "", errRef
	}
	for _, kind := range []string{"heads", "tags"} {
		var found object
		err := j.read(ctx, &found, of(j.pick.Repository, append([]string{"git", "ref", kind}, parts...)...), nil)
		if errors.Is(err, errUnshown) {
			continue
		}
		if err != nil {
			return "", err
		}
		if found.Ref != "refs/"+kind+"/"+ref {
			continue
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
	return "", errNone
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
		a, err = j.refs(ctx, q, "branches")
	case PartTags:
		a, err = j.refs(ctx, q, "tags")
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
	if to < len(text) {
		to = runeStart(text, to, -1)
	}
	next := ""
	if to < len(text) {
		next = strconv.Itoa(to)
	}
	return strings.ToValidUTF8(string(text[from:to]), "�"), next, nil
}

// tree is the entries of a folder as its tree holds them.
type tree struct {
	Entries []struct {
		Name string `json:"name"`
		Mode int    `json:"mode"`
		Size int    `json:"size"`
	} `json:"entries"`
}

// typeOf is the kind of the git mode an entry has.
func typeOf(mode int) string {
	switch mode {
	case 0o040000:
		return TypeDir
	case 0o120000:
		return TypeSymlink
	case 0o160000:
		return TypeSubmodule
	}
	return TypeFile
}

// file answers a folder's entries or a file's content.
func (j *judge) file(ctx context.Context, q RepositoryQuery, ref string) (RepositoryAnswer, error) {
	at := strings.Trim(q.Path, "/")
	var parts []string
	if at != "" {
		var ok bool
		if parts, ok = segments(at); !ok {
			return RepositoryAnswer{}, errPath
		}
	}
	commit, err := j.commitOf(ctx, ref)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	query, variables := rootQuery, map[string]any{"oid": commit}
	if at != "" {
		query, variables["path"] = pathQuery, at
	}
	repo, err := j.ofRepository(ctx, query, variables)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	var found struct {
		Tree *tree `json:"tree"`
		File *struct {
			Mode   int   `json:"mode"`
			Size   int   `json:"size"`
			Object *tree `json:"object"`
		} `json:"file"`
	}
	if err := decode(repo.List, &found); err != nil {
		return RepositoryAnswer{}, err
	}
	folder := found.Tree
	if at != "" {
		if found.File == nil {
			return RepositoryAnswer{}, errUnshown
		}
		switch kind := typeOf(found.File.Mode); kind {
		case TypeDir:
			folder = found.File.Object
		case TypeFile:
			return j.content(ctx, q, commit, Entry{Path: at, Type: kind, Size: found.File.Size}, parts)
		default:
			return RepositoryAnswer{Entries: []Entry{{Path: at, Type: kind}}}, nil
		}
	}
	if folder == nil {
		return RepositoryAnswer{}, errUnshown
	}
	a := RepositoryAnswer{Truncated: len(folder.Entries) > folderLimit}
	for _, e := range folder.Entries[:min(len(folder.Entries), folderLimit)] {
		entry := Entry{Path: path.Join(at, e.Name), Type: typeOf(e.Mode)}
		if entry.Type == TypeFile {
			entry.Size = e.Size
		}
		a.Entries = append(a.Entries, entry)
	}
	return a, nil
}

// content answers the piece of the file entry at commit that q asks for,
// and of a binary one its kind alone.
func (j *judge) content(
	ctx context.Context, q RepositoryQuery, commit string, entry Entry, parts []string,
) (RepositoryAnswer, error) {
	if entry.Size > answerLimit {
		return RepositoryAnswer{}, errTooBig
	}
	content, _, cut, err := j.ask(ctx, http.MethodGet,
		of(j.pick.Repository, append([]string{"contents"}, parts...)...), rawAnswer, nil, url.Values{"ref": {commit}})
	if err != nil {
		return RepositoryAnswer{}, err
	}
	if cut {
		return RepositoryAnswer{}, errTooBig
	}
	if !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0 {
		entry.Type = TypeBinary
		return RepositoryAnswer{Entries: []Entry{entry}}, nil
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
	whole, _, cut, err := j.ask(ctx, http.MethodGet,
		of(j.pick.Repository, "compare", base+"..."+tip), diffAnswer, nil)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	if cut {
		whole = append(slices.Clip(whole), "\n[garam reads no more of this diff]\n"...)
	}
	a := RepositoryAnswer{Truncated: cut}
	a.Diff, a.Next, err = slice(whole, q.After)
	return a, err
}

// refs answers a page of the branches or tags.
func (j *judge) refs(ctx context.Context, q RepositoryQuery, kind string) (RepositoryAnswer, error) {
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
			by = &actor{Type: r.Author.Type, Login: r.Author.Login, ID: r.Author.ID}
			if by.Type == "Bot" {
				by.Login = strings.TrimSuffix(by.Login, "[bot]")
			}
		}
		if why := j.one(ctx, by); why != "" {
			j.hide(why)
		} else {
			release.Name, release.Assets = r.Name, r.Assets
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
