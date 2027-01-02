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

// tagDepth is the most tags that point to one another garam follows.
const tagDepth = 5

var (
	errTags      = errorx.New(errorx.KindFailedPrecondition, "that tag points through more tags than garam follows")
	errNotCommit = errorx.New(errorx.KindFailedPrecondition, "that name points to no commit")
	errEmpty     = errorx.New(errorx.KindFailedPrecondition, "the repository has no commit yet")
)

// mayRead refuses the branch ref where a pull request from it is by
// someone who may not write, or where that cannot be told.
func (j *judge) mayRead(ctx context.Context, ref string) error {
	repo, err := j.ofRepository(ctx, branchQuery, map[string]any{"ref": "refs/heads/" + ref})
	if err != nil {
		return err
	}
	var branch struct {
		Pulls list[node] `json:"associatedPullRequests"`
	}
	if err := decode(repo.List, &branch); err != nil {
		return err
	}
	switch why := j.holds(ctx, branch.Pulls); why {
	case "":
		return nil
	case Limited:
		return errLimited
	case Unasked, TooMany:
		return errLater
	default:
		return errBranch
	}
}

// holds answers why a branch the pull requests are from may not be given.
func (j *judge) holds(ctx context.Context, pulls list[node]) Reason {
	if pulls.PageInfo.HasNextPage {
		return Untold
	}
	for _, p := range pulls.Nodes {
		if why := j.withheld(ctx, p); why != "" {
			return why
		}
	}
	return ""
}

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
// names, by a pull request's ref and by owner:branch. A branch of the
// merge queue is not read, nor one other than def that a pull request
// is from whose changes may not be given.
func (j *judge) commitOf(ctx context.Context, def, ref string) (string, error) {
	if strings.HasPrefix(ref, ofQueue) {
		return "", errBranch
	}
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
		if kind == "heads" && ref != def {
			if err := j.mayRead(ctx, ref); err != nil {
				return "", err
			}
		}
		// An annotated tag points to its own object first.
		for follow := 0; follow < tagDepth && found.Object.Type == "tag" && sha.MatchString(found.Object.SHA); follow++ {
			err = j.read(ctx, &found, of(j.pick.Repository, "git", "tags", found.Object.SHA), nil)
			if err != nil {
				return "", err
			}
		}
		if found.Object.Type == "tag" {
			return "", errTags
		}
		if found.Object.Type != "commit" || !sha.MatchString(found.Object.SHA) {
			return "", errNotCommit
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
	// The lists are read by the name alone, which this found to lead to
	// the picked repository a moment before.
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
		a, err = j.file(ctx, q, home.Default, ref)
	case PartHistory:
		a, err = j.history(ctx, q, home.Default, ref)
	case PartCompare:
		a, err = j.compare(ctx, q, home.Default, ref)
	case PartBranches:
		a, err = j.branches(ctx, q, home.Default)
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

// slice answers the piece of text, read at the commits at, that begins
// where after says, and the after of the next. It refuses an after of
// other commits.
func slice(text []byte, at, after string) (string, string, error) {
	from := 0
	if after != "" {
		read, where, ok := strings.Cut(after, ":")
		var err error
		if from, err = strconv.Atoi(where); !ok || err != nil || from < 0 {
			return "", "", errorx.New(errorx.KindInvalidArgument, "after is not one an answer gave")
		}
		if read != at {
			return "", "", errChanged
		}
	}
	from = min(from, len(text))
	to := min(from+diffPage, len(text))
	if to < len(text) {
		to = runeStart(text, to, -1)
	}
	next := ""
	if to < len(text) {
		next = at + ":" + strconv.Itoa(to)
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
	case 0o100644, 0o100755, 0o100664:
		return TypeFile
	}
	return TypeOther
}

// file answers a folder's entries or a file's content.
func (j *judge) file(ctx context.Context, q RepositoryQuery, def, ref string) (RepositoryAnswer, error) {
	at := strings.Trim(q.Path, "/")
	var parts []string
	if at != "" {
		var ok bool
		if parts, ok = segments(at); !ok {
			return RepositoryAnswer{}, errPath
		}
	}
	commit, err := j.commitOf(ctx, def, ref)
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
	a.Content, a.Next, err = slice(content, commit, q.After)
	return a, err
}

// history answers ref's commits, newest first, each message where its
// author and committer may write.
func (j *judge) history(ctx context.Context, q RepositoryQuery, def, ref string) (RepositoryAnswer, error) {
	tip, err := j.commitOf(ctx, def, ref)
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
func (j *judge) compare(ctx context.Context, q RepositoryQuery, def, ref string) (RepositoryAnswer, error) {
	base, err := j.commitOf(ctx, def, q.Base)
	if err != nil {
		return RepositoryAnswer{}, err
	}
	tip, err := j.commitOf(ctx, def, ref)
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
	a.Diff, a.Next, err = slice(whole, base+"..."+tip, q.After)
	return a, err
}

// branches answers a page of the branches, each by name where commitOf
// would read it, and counts the others.
func (j *judge) branches(ctx context.Context, q RepositoryQuery, def string) (RepositoryAnswer, error) {
	repo, err := j.ofRepository(ctx, branchesQuery, map[string]any{"after": cursor(q.After)})
	if err != nil {
		return RepositoryAnswer{}, err
	}
	var found list[struct {
		Name   string `json:"name"`
		Target struct {
			Oid string `json:"oid"`
		} `json:"target"`
		Pulls list[node] `json:"associatedPullRequests"`
	}]
	if err := decode(repo.List, &found); err != nil {
		return RepositoryAnswer{}, err
	}
	a := RepositoryAnswer{Next: found.PageInfo.next()}
	for _, b := range found.Nodes {
		why := Reason("")
		switch {
		case strings.HasPrefix(b.Name, ofQueue):
			why = OfQueue
		case b.Name != def:
			why = j.holds(ctx, b.Pulls)
		}
		if why != "" {
			j.hide(why)
			continue
		}
		a.Names = append(a.Names, Named{Name: b.Name, SHA: b.Target.Oid})
	}
	return a, nil
}

// refs answers a page of the tags.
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
		Published  *time.Time `json:"published_at"`
		Author     *restActor `json:"author"`
		Assets     []struct {
			Asset
			Uploader *restActor `json:"uploader"`
		} `json:"assets"`
	}
	if err := j.read(ctx, &all, of(j.pick.Repository, "releases"), params); err != nil {
		return RepositoryAnswer{}, err
	}
	a := RepositoryAnswer{}
	for _, r := range all {
		release := Release{Tag: r.Tag, Draft: r.Draft, Prerelease: r.Prerelease, Published: r.Published}
		// Only those who may write can edit a release, so its author is
		// the one GitHub may tell a stranger by. A file is named by its
		// uploader too.
		if why := j.one(ctx, r.Author.actor()); why != "" {
			j.hide(why)
		} else {
			release.Name = r.Name
			for _, asset := range r.Assets {
				if why := j.one(ctx, asset.Uploader.actor()); why != "" {
					j.hide(why)
					continue
				}
				release.Assets = append(release.Assets, asset.Asset)
			}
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
