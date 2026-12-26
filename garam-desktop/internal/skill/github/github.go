// Package github fetches one SKILL.md from a public GitHub repository,
// by the person's PC and with no sign-in of theirs (ADR-0431 decision
// 10). It asks two hosts of GitHub's, named here, at public addresses
// alone, follows no redirect and takes text alone: no archive, link or
// submodule, and no other file.
package github

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/publicaddr"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/skilltext"
)

// The hosts this package asks, and no other, on port 443.
const (
	apiHost = "api.github.com"
	rawHost = "raw.githubusercontent.com"
	port    = "443"
)

const (
	// fetchWait is how long one fetch takes at most, all its requests
	// together.
	fetchWait = 30 * time.Second
	// maxTree is the most bytes of an answer of the API.
	maxTree = 8 << 20
	// maxFile is the most bytes of a SKILL.md: its text and its head.
	maxFile = skilltext.MaxBodyBytes + skilltext.MaxHeadBytes
	// maxChoices is the most skills a repository's answer lists.
	maxChoices = 50
	// skillFile is the file a skill is.
	skillFile = "SKILL.md"
)

var (
	ownerForm  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	repoForm   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	commitForm = regexp.MustCompile(`^[0-9a-f]{40}$`)
	shortForm  = regexp.MustCompile(`^[0-9a-f]{7,39}$`)
)

func refusal(kind errorx.Kind, code, message string) errorx.Error {
	return errorx.NewWithCode(kind, code, message, nil)
}

var (
	// ErrAddress is an address this package does not read.
	ErrAddress = refusal(errorx.KindInvalidArgument, "skill.address",
		"the address is not that of a repository, a folder or a SKILL.md on github.com")
	// ErrNotFound is a repository, a branch or a path that is not there,
	// or is not public.
	ErrNotFound = refusal(errorx.KindNotFound, "skill.githubNotFound", "there is nothing public at that address")
	// ErrNoSkill is a place that holds no SKILL.md that is taken.
	ErrNoSkill = refusal(errorx.KindNotFound, "skill.githubNoSkill", "there is no SKILL.md at that address")
	// ErrWide is a repository too large to be listed whole.
	ErrWide = refusal(errorx.KindInvalidArgument, "skill.githubWide",
		"the repository is too large to list: give a folder of it")
	// ErrBig is a file past the bounds of a skill.
	ErrBig = refusal(errorx.KindInvalidArgument, "skill.tooBig", "the file is too large for a skill")
	// ErrLimited is GitHub taking no more requests from this PC for now.
	ErrLimited = refusal(errorx.KindResourceExhausted, "skill.githubLimited",
		"GitHub takes no more requests for now: try again in a few minutes")
	// ErrUnreached is an answer that was not had.
	ErrUnreached = refusal(errorx.KindUnavailable, "skill.githubUnreached", "GitHub was not reached")
)

// Address is what a github.com address names.
type Address struct {
	Owner, Repo string
	// form is "", "tree" or "blob", and rest what follows it: a
	// reference, which may hold slashes, and a path.
	form string
	rest []string
}

// Parse reads an address of a repository, of a folder of one
// (/tree/<reference>/<path>) or of a SKILL.md of one
// (/blob/<reference>/<path>/SKILL.md), and refuses every other.
func Parse(raw string) (Address, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.Opaque != "" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.HasSuffix(raw, "#") {
		return Address{}, ErrAddress
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/"), "/")
	for _, part := range parts {
		if !segment(part) {
			return Address{}, ErrAddress
		}
	}
	if len(parts) < 2 || !ownerForm.MatchString(parts[0]) || !repoForm.MatchString(parts[1]) {
		return Address{}, ErrAddress
	}
	a := Address{Owner: parts[0], Repo: parts[1]}
	switch {
	case len(parts) == 2:
	case len(parts) > 3 && parts[2] == "tree":
		a.form, a.rest = "tree", parts[3:]
	case len(parts) > 4 && parts[2] == "blob" && parts[len(parts)-1] == skillFile:
		a.form, a.rest = "blob", parts[3:]
	default:
		return Address{}, ErrAddress
	}
	return a, nil
}

// segment says whether s is one plain part of a path.
func segment(s string) bool {
	return s != "" && s != "." && s != ".." && skilltext.Plain(s) &&
		!strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f || r == '\\' })
}

// URL is the address of the repository.
func (a Address) URL() string { return "https://github.com/" + a.Owner + "/" + a.Repo }

// File is one SKILL.md as it was at one commit.
type File struct {
	// Repository is the repository's address.
	Repository string
	Owner      string
	// Path is that of the file in the repository.
	Path   string
	Commit string
	// Content is the file's bytes.
	Content []byte
	// Left counts the other files, links and submodules of its folder.
	Left int
	// CommitNamed is an address that named the commit itself, which may
	// be on no branch of the repository: a fork's commit is read so too.
	CommitNamed bool
}

// Found is what a fetch answers: the file, or the paths of the SKILL.md
// files to choose one of.
type Found struct {
	File    *File
	Choices []string
}

// Client fetches from GitHub.
type Client struct {
	http *http.Client
}

// dialer is how a connection is made: the address a name has, and the
// connection to one address.
type dialer struct {
	lookup func(ctx context.Context, network, host string) ([]netip.Addr, error)
	dial   func(ctx context.Context, network, address string) (net.Conn, error)
}

// New returns the client over this PC's network.
func New() *Client {
	d := net.Dialer{}
	return newClient(dialer{lookup: net.DefaultResolver.LookupNetIP, dial: d.DialContext}, nil)
}

// newClient returns the client that connects by d. tlsConfig is nil
// outside tests.
func newClient(d dialer, tlsConfig *tls.Config) *Client {
	return &Client{http: &http.Client{
		// No proxy: one would choose the address in this package's place.
		Transport: &http.Transport{
			DialContext: d.public, TLSClientConfig: tlsConfig, ForceAttemptHTTP2: true,
			TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: time.Minute,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// public connects to one of the two hosts at an address that is public,
// which it looks up here so that the address checked is the address
// connected to.
func (d dialer) public(ctx context.Context, network, address string) (net.Conn, error) {
	host, at, err := net.SplitHostPort(address)
	if err != nil || at != port || host != apiHost && host != rawHost {
		return nil, errorx.New(errorx.KindPermissionDenied, address+" is no address this app asks")
	}
	found, err := d.lookup(ctx, "ip", host)
	if err != nil {
		return nil, errorx.Wrap(err, "look up "+host)
	}
	err = errorx.New(errorx.KindUnavailable, host+" has no public address")
	for _, addr := range found {
		if !publicaddr.Is(addr) {
			continue
		}
		var conn net.Conn
		if conn, err = d.dial(ctx, network, net.JoinHostPort(addr.Unmap().String(), port)); err == nil {
			return conn, nil
		}
	}
	return nil, err
}

// Fetch answers the SKILL.md at a, or the files to choose from where
// there is more than one. chosen is the path of one of those, and empty
// at the first fetch.
func (c *Client) Fetch(ctx context.Context, a Address, chosen string) (Found, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchWait)
	defer cancel()
	commit, folder, named, err := c.resolve(ctx, a)
	if err != nil {
		return Found{}, err
	}
	// A blob address names its file.
	if a.form == "blob" {
		chosen, folder = folder, path.Dir(folder)
		if folder == "." {
			folder = ""
		}
	}
	entries, err := c.entries(ctx, a, commit, folder)
	if err != nil {
		return Found{}, err
	}
	var skills []string
	for _, e := range entries {
		// A link's mode is 120000 and a submodule's type is commit.
		if e.Type == "blob" && (e.Mode == "100644" || e.Mode == "100755") && path.Base(e.Path) == skillFile && plainPath(e.Path) {
			skills = append(skills, e.Path)
		}
	}
	slices.Sort(skills)
	switch {
	case chosen != "" && !slices.Contains(skills, chosen), len(skills) == 0:
		return Found{}, ErrNoSkill
	case chosen == "" && len(skills) > 1:
		return Found{Choices: skills[:min(len(skills), maxChoices)]}, nil
	case chosen == "":
		chosen = skills[0]
	}
	content, err := c.get(ctx, rawHost, maxFile, ErrBig,
		append([]string{a.Owner, a.Repo, commit}, strings.Split(chosen, "/")...), "", "")
	if err != nil {
		return Found{}, err
	}
	return Found{File: &File{
		Repository: a.URL(), Owner: a.Owner, Path: chosen, Commit: commit, Content: content,
		Left: beside(entries, chosen), CommitNamed: named,
	}}, nil
}

// plainPath says whether every part of the path p is a plain one.
func plainPath(p string) bool {
	return !slices.ContainsFunc(strings.Split(p, "/"), func(part string) bool { return !segment(part) })
}

// beside counts what else the folder of the file holds.
func beside(entries []entry, file string) int {
	folder := strings.TrimSuffix(file, skillFile)
	left := 0
	for _, e := range entries {
		if e.Type != "tree" && e.Path != file && strings.HasPrefix(e.Path, folder) {
			left++
		}
	}
	return left
}

// resolve answers the commit a names and the path of it in the
// repository. A reference may hold slashes, so the longest branch or tag
// that begins what follows is taken. named is a commit that the address
// gave, rather than a branch or a tag.
func (c *Client) resolve(ctx context.Context, a Address) (commit, under string, named bool, err error) {
	reference, rest := "HEAD", []string(nil)
	if a.form != "" {
		if reference, rest, err = c.reference(ctx, a); err != nil {
			return "", "", false, err
		}
	}
	under = strings.Join(rest, "/")
	// A branch or a tag is answered with its kind before a slash.
	named = a.form != "" && !strings.Contains(reference, "/")
	if commitForm.MatchString(reference) {
		return reference, under, named, nil
	}
	raw, err := c.api(ctx, a, "application/vnd.github.sha", "", append([]string{"commits"}, strings.Split(reference, "/")...)...)
	if err != nil {
		return "", "", false, err
	}
	if commit = strings.TrimSpace(string(raw)); !commitForm.MatchString(commit) {
		return "", "", false, ErrUnreached
	}
	return commit, under, named, nil
}

// reference answers the branch, tag or commit that begins a.rest, and
// what follows it.
func (c *Client) reference(ctx context.Context, a Address) (string, []string, error) {
	first := a.rest[0]
	if commitForm.MatchString(first) {
		return first, a.rest[1:], nil
	}
	// A branch before a tag of the same length.
	best, length := "", 0
	for _, kind := range []string{"heads", "tags"} {
		var refs []struct {
			Ref string `json:"ref"`
		}
		if err := c.decode(ctx, a, &refs, "", "git", "matching-refs", kind, first); err != nil {
			return "", nil, err
		}
		for _, r := range refs {
			name, found := strings.CutPrefix(r.Ref, "refs/"+kind+"/")
			if !found {
				continue
			}
			parts := strings.Split(name, "/")
			if len(parts) > length && len(parts) <= len(a.rest) && slices.Equal(parts, a.rest[:len(parts)]) &&
				!slices.ContainsFunc(parts, func(p string) bool { return !segment(p) }) {
				best, length = kind+"/"+name, len(parts)
			}
		}
	}
	switch {
	case length > 0:
		return best, a.rest[length:], nil
	case shortForm.MatchString(first):
		return first, a.rest[1:], nil
	}
	return "", nil, ErrNotFound
}

// entry is one entry of a tree. Its path is from the root of the
// repository.
type entry struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
}

type tree struct {
	Tree      []entry `json:"tree"`
	Truncated bool    `json:"truncated"`
}

// entries answers everything under folder at commit. A repository too
// large to list whole is walked down to folder.
func (c *Client) entries(ctx context.Context, a Address, commit, folder string) ([]entry, error) {
	var whole tree
	if err := c.decode(ctx, a, &whole, "recursive=1", "git", "trees", commit); err != nil {
		return nil, err
	}
	if whole.Truncated {
		if folder == "" {
			return nil, ErrWide
		}
		return c.walk(ctx, a, commit, folder)
	}
	if folder == "" {
		return whole.Tree, nil
	}
	return slices.DeleteFunc(whole.Tree, func(e entry) bool { return !strings.HasPrefix(e.Path, folder+"/") }), nil
}

func (c *Client) walk(ctx context.Context, a Address, commit, folder string) ([]entry, error) {
	at := commit
	for _, name := range strings.Split(folder, "/") {
		var level tree
		if err := c.decode(ctx, a, &level, "", "git", "trees", at); err != nil {
			return nil, err
		}
		i := slices.IndexFunc(level.Tree, func(e entry) bool { return e.Type == "tree" && e.Path == name })
		switch {
		case i < 0 && level.Truncated:
			return nil, ErrWide
		case i < 0:
			return nil, ErrNoSkill
		}
		if at = level.Tree[i].SHA; !commitForm.MatchString(at) {
			return nil, ErrUnreached
		}
	}
	var under tree
	if err := c.decode(ctx, a, &under, "recursive=1", "git", "trees", at); err != nil {
		return nil, err
	}
	if under.Truncated {
		return nil, ErrWide
	}
	for i := range under.Tree {
		under.Tree[i].Path = folder + "/" + under.Tree[i].Path
	}
	return under.Tree, nil
}

// api asks the API of the repository a names.
func (c *Client) api(ctx context.Context, a Address, accept, query string, parts ...string) ([]byte, error) {
	return c.get(ctx, apiHost, maxTree, ErrWide, append([]string{"repos", a.Owner, a.Repo}, parts...), query, accept)
}

func (c *Client) decode(ctx context.Context, a Address, into any, query string, parts ...string) error {
	raw, err := c.api(ctx, a, "application/vnd.github+json", query, parts...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return ErrUnreached
	}
	return nil
}

// get asks host for the path of parts, each escaped as one segment, with
// no cookie and no credential. long is the error of an answer past most
// bytes.
func (c *Client) get(
	ctx context.Context, host string, most int, long error, parts []string, query, accept string,
) ([]byte, error) {
	escaped := make([]string, len(parts))
	for i, p := range parts {
		if !segment(p) {
			return nil, ErrAddress
		}
		escaped[i] = url.PathEscape(p)
	}
	address := "https://" + host + "/" + strings.Join(escaped, "/")
	if query != "" {
		address += "?" + query
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errorx.Wrap(ErrUnreached, err.Error())
	}
	req.Header.Set("User-Agent", "garam-desktop")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, errorx.Wrap(ErrUnreached, err.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	// The API answers 409 for a repository with no commit and 422 for a
	// reference that names none.
	case http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity:
		return nil, ErrNotFound
	case http.StatusForbidden, http.StatusTooManyRequests:
		return nil, ErrLimited
	default:
		// A redirect is one of these: it is not followed.
		return nil, errorx.Wrap(ErrUnreached, "it answered "+resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, int64(most)+1))
	// An answer the deadline cut can still read as one that ended: closing
	// the connection tells the server, which may finish the body first.
	switch over := ctx.Err(); {
	case errors.Is(over, context.Canceled):
		return nil, over
	case over != nil:
		return nil, errorx.Wrap(ErrUnreached, over.Error())
	case err != nil:
		return nil, errorx.Wrap(ErrUnreached, err.Error())
	case len(raw) > most:
		return nil, long
	}
	return raw, nil
}
