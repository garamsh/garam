package github

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	head = "1111111111111111111111111111111111111111"
	sub  = "2222222222222222222222222222222222222222"
)

// public is an address a public server may have.
var public = netip.MustParseAddr("93.184.216.34")

// server stands for both of GitHub's hosts. answers is keyed by the host
// and the request's path and query, and a request of no key is not found.
type server struct {
	mu      sync.Mutex
	answers map[string]http.HandlerFunc
	asked   []string
	headers []http.Header
	// dialed is each address connected to, as asked of the dialer.
	dialed []string
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Host + r.URL.RequestURI()
	s.mu.Lock()
	s.asked = append(s.asked, key)
	s.headers = append(s.headers, r.Header.Clone())
	answer := s.answers[key]
	s.mu.Unlock()
	if answer == nil {
		http.NotFound(w, r)
		return
	}
	answer(w, r)
}

// client returns a Client whose names resolve to addrs and whose
// connections reach s, whatever address they are made to.
func (s *server) client(t *testing.T, addrs ...netip.Addr) *Client {
	t.Helper()
	at := httptest.NewTLSServer(s)
	t.Cleanup(at.Close)
	if len(addrs) == 0 {
		addrs = []netip.Addr{public}
	}
	return newClient(dialer{
		lookup: func(context.Context, string, string) ([]netip.Addr, error) { return addrs, nil },
		dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			s.mu.Lock()
			s.dialed = append(s.dialed, address)
			s.mu.Unlock()
			var d net.Dialer
			return d.DialContext(ctx, network, at.Listener.Addr().String())
		},
	}, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // the test's own server
}

func says(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }
}

func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

func treeOf(truncated bool, entries ...entry) http.HandlerFunc {
	raw, err := json.Marshal(tree{Tree: entries, Truncated: truncated})
	if err != nil {
		panic(err)
	}
	return says(string(raw))
}

func file(at string) entry   { return entry{Path: at, Mode: "100644", Type: "blob"} }
func folder(at string) entry { return entry{Path: at, Mode: "040000", Type: "tree", SHA: sub} }

const api = "api.github.com/repos/a/b/"

// repository is a repository a/b of these entries, whose default branch
// is at head.
func repository(entries ...entry) *server {
	s := &server{answers: map[string]http.HandlerFunc{
		api + "commits/HEAD":                       says(head),
		api + "git/trees/" + head + "?recursive=1": treeOf(false, entries...),
	}}
	for _, e := range entries {
		s.answers["raw.githubusercontent.com/a/b/"+head+"/"+e.Path] = says("text of " + e.Path + "\n")
	}
	return s
}

func fetch(t *testing.T, c *Client, address, chosen string) (Found, error) {
	t.Helper()
	a, err := Parse(address)
	require.NoError(t, err, address)
	return c.Fetch(t.Context(), a, chosen)
}

func TestParse_RefusesWhatIsNotARepositoryFolderOrSkillFile(t *testing.T) {
	for _, taken := range []string{
		"https://github.com/a/b",
		"https://github.com/a/b/",
		" https://github.com/a-1/b.c_d ",
		"https://github.com/a/b/tree/main",
		"https://github.com/a/b/tree/feature/x/skills/y",
		"https://github.com/a/b/blob/main/SKILL.md",
		"https://github.com/a/b/blob/" + head + "/skills/y/SKILL.md",
	} {
		_, err := Parse(taken)
		assert.NoError(t, err, taken)
	}
	for _, refused := range []string{
		"",
		"github.com/a/b",
		"http://github.com/a/b",
		"ssh://github.com/a/b",
		"git@github.com:a/b",
		"https://user@github.com/a/b",
		"https://user:secret@github.com/a/b",
		"https://github.com@evil.example/a/b",
		"https://github.com:443/a/b",
		"https://github.com:8443/a/b",
		"https://github.com./a/b",
		"https://GitHub.com.evil.example/a/b",
		"https://gist.github.com/a/b",
		"https://raw.githubusercontent.com/a/b/main/SKILL.md",
		"https://127.0.0.1/a/b",
		"https://github.com/a",
		"https://github.com/a/b?tab=readme",
		"https://github.com/a/b?",
		"https://github.com/a/b#x",
		"https://github.com/a/b#",
		"https://github.com/a//b",
		"https://github.com/a/..",
		"https://github.com/../b",
		"https://github.com/a/b/tree/main/../x",
		"https://github.com/a/b/tree/main/%2e%2e/x",
		"https://github.com/a/b/tree/main/x%5cy",
		"https://github.com/a/b/tree/main/x%00",
		"https://github.com/a/b/tree/main/x%E2%80%AEy",
		"https://github.com/a%20b/c",
		"https://github.com/a/b/tree",
		"https://github.com/a/b/blob/main",
		"https://github.com/a/b/blob/main/README.md",
		"https://github.com/a/b/releases",
		"https://github.com/a/b/archive/refs/heads/main.zip",
	} {
		_, err := Parse(refused)
		assert.ErrorIs(t, err, ErrAddress, refused)
	}
}

func TestFetch_TakesTheFileAtOneCommitAndCountsTheRest(t *testing.T) {
	s := repository(
		folder("y"), file("y/SKILL.md"), file("y/run.sh"), folder("y/ref"), file("y/ref/a.md"),
		entry{Path: "y/link", Mode: "120000", Type: "blob"},
		entry{Path: "y/module", Mode: "160000", Type: "commit"},
		file("other.md"),
	)
	found, err := fetch(t, s.client(t), "https://github.com/a/b", "")
	require.NoError(t, err)
	assert.Equal(t, &File{
		Repository: "https://github.com/a/b", Owner: "a", Path: "y/SKILL.md", Commit: head,
		Content: []byte("text of y/SKILL.md\n"), Left: 4,
	}, found.File)
	assert.Equal(t, []string{
		api + "commits/HEAD", api + "git/trees/" + head + "?recursive=1",
		"raw.githubusercontent.com/a/b/" + head + "/y/SKILL.md",
	}, s.asked)
	for _, header := range s.headers {
		assert.Empty(t, header.Get("Authorization"))
		assert.Empty(t, header.Get("Cookie"))
	}
	assert.Equal(t, "93.184.216.34:443", s.dialed[0])
}

func TestFetch_AsksWhichOfSeveral(t *testing.T) {
	s := repository(file("x/SKILL.md"), file("y/SKILL.md"))
	c := s.client(t)
	found, err := fetch(t, c, "https://github.com/a/b", "")
	require.NoError(t, err)
	assert.Equal(t, Found{Choices: []string{"x/SKILL.md", "y/SKILL.md"}}, found)

	found, err = fetch(t, c, "https://github.com/a/b", "y/SKILL.md")
	require.NoError(t, err)
	assert.Equal(t, "y/SKILL.md", found.File.Path)

	_, err = fetch(t, c, "https://github.com/a/b", "z/SKILL.md")
	assert.ErrorIs(t, err, ErrNoSkill)

	var many []entry
	for i := range maxChoices + 5 {
		many = append(many, file(strings.Repeat("s", i+1)+"/SKILL.md"))
	}
	found, err = fetch(t, repository(many...).client(t), "https://github.com/a/b", "")
	require.NoError(t, err)
	assert.Len(t, found.Choices, maxChoices)
}

func TestFetch_TakesNoLinkOrSubmodule(t *testing.T) {
	for why, e := range map[string]entry{
		"a link":      {Path: "SKILL.md", Mode: "120000", Type: "blob"},
		"a submodule": {Path: "SKILL.md", Mode: "160000", Type: "commit"},
		"a folder":    folder("SKILL.md"),
	} {
		s := repository(e)
		_, err := fetch(t, s.client(t), "https://github.com/a/b", "")
		assert.ErrorIs(t, err, ErrNoSkill, why)
		assert.Len(t, s.asked, 2, "%s: nothing is downloaded", why)
	}
}

func TestFetch_TakesTheLongestBranchThatBeginsTheAddress(t *testing.T) {
	s := repository(file("skills/y/SKILL.md"), file("x/skills/y/SKILL.md"))
	s.answers[api+"git/matching-refs/heads/feature"] = says(
		`[{"ref":"refs/heads/feature"},{"ref":"refs/heads/feature/x"},{"ref":"refs/heads/feature/other"}]`)
	s.answers[api+"git/matching-refs/tags/feature"] = says(`[{"ref":"refs/tags/feature"}]`)
	s.answers[api+"commits/heads/feature/x"] = says(head)

	for _, address := range []string{
		"https://github.com/a/b/tree/feature/x/skills/y",
		"https://github.com/a/b/blob/feature/x/skills/y/SKILL.md",
	} {
		found, err := fetch(t, s.client(t), address, "")
		require.NoError(t, err, address)
		assert.Equal(t, "skills/y/SKILL.md", found.File.Path, address)
	}

	s.answers[api+"git/matching-refs/heads/nothing"] = says(`[]`)
	s.answers[api+"git/matching-refs/tags/nothing"] = says(`[]`)
	_, err := fetch(t, s.client(t), "https://github.com/a/b/tree/nothing/x", "")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestFetch_WalksDownARepositoryTooLargeToListWhole(t *testing.T) {
	s := repository(file("y/SKILL.md"))
	s.answers[api+"git/trees/"+head+"?recursive=1"] = treeOf(true)
	_, err := fetch(t, s.client(t), "https://github.com/a/b", "")
	assert.ErrorIs(t, err, ErrWide)

	s.answers[api+"git/trees/"+head] = treeOf(false, folder("y"))
	s.answers[api+"git/trees/"+sub+"?recursive=1"] = treeOf(false, file("SKILL.md"), file("a.md"))
	found, err := fetch(t, s.client(t), "https://github.com/a/b/tree/"+head+"/y", "")
	require.NoError(t, err)
	assert.Equal(t, "y/SKILL.md", found.File.Path)
	assert.Equal(t, 1, found.File.Left)

	s.answers[api+"git/trees/"+sub+"?recursive=1"] = treeOf(true)
	_, err = fetch(t, s.client(t), "https://github.com/a/b/tree/"+head+"/y", "")
	assert.ErrorIs(t, err, ErrWide)
}

func TestFetch_ListsNoPathWithACharacterNobodySees(t *testing.T) {
	s := repository(file("a\u202eb/SKILL.md"), file("x\u200b/SKILL.md"), file("y/SKILL.md"))
	found, err := fetch(t, s.client(t), "https://github.com/a/b", "")
	require.NoError(t, err)
	require.NotNil(t, found.File, "one path is left to take")
	assert.Equal(t, "y/SKILL.md", found.File.Path)

	s = repository(file("a\u202eb/SKILL.md"))
	_, err = fetch(t, s.client(t), "https://github.com/a/b", "")
	assert.ErrorIs(t, err, ErrNoSkill)
}

func TestFetch_SaysWhereTheAddressNamedTheCommit(t *testing.T) {
	s := repository(file("y/SKILL.md"))
	for _, kind := range []string{"heads", "tags"} {
		s.answers[api+"git/matching-refs/"+kind+"/main"] = says(`[]`)
		s.answers[api+"git/matching-refs/"+kind+"/abcdef1"] = says(`[]`)
	}
	s.answers[api+"git/matching-refs/heads/main"] = says(`[{"ref":"refs/heads/main"}]`)
	s.answers[api+"commits/heads/main"] = says(head)
	s.answers[api+"commits/abcdef1"] = says(head)
	c := s.client(t)
	for address, named := range map[string]bool{
		"https://github.com/a/b":                              false,
		"https://github.com/a/b/tree/main/y":                  false,
		"https://github.com/a/b/tree/" + head + "/y":          true,
		"https://github.com/a/b/blob/" + head + "/y/SKILL.md": true,
		"https://github.com/a/b/tree/abcdef1/y":               true,
	} {
		found, err := fetch(t, c, address, "")
		require.NoError(t, err, address)
		assert.Equal(t, named, found.File.CommitNamed, address)
	}
}

func TestFetch_FollowsNoRedirect(t *testing.T) {
	for why, to := range map[string]string{
		"another host":       "https://evil.example/x",
		"a private address":  "https://10.0.0.1/x",
		"the other own host": "https://raw.githubusercontent.com/x",
	} {
		s := repository(file("SKILL.md"))
		s.answers["raw.githubusercontent.com/a/b/"+head+"/SKILL.md"] = func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, to, http.StatusFound)
		}
		s.answers["raw.githubusercontent.com/x"] = says("followed")
		_, err := fetch(t, s.client(t), "https://github.com/a/b", "")
		assert.ErrorIs(t, err, ErrUnreached, why)
		assert.Len(t, s.asked, 3, why)
	}
}

func TestFetch_ConnectsToNoAddressThatIsNotPublic(t *testing.T) {
	for _, private := range []string{
		"127.0.0.1", "10.0.0.1", "169.254.169.254", "::1", "fd00::1", "::ffff:192.168.0.1",
	} {
		s := repository(file("SKILL.md"))
		_, err := fetch(t, s.client(t, netip.MustParseAddr(private)), "https://github.com/a/b", "")
		assert.ErrorIs(t, err, ErrUnreached, private)
		assert.Empty(t, s.dialed, private)
	}
	s := repository(file("SKILL.md"))
	_, err := fetch(t, s.client(t, netip.MustParseAddr("127.0.0.1"), public), "https://github.com/a/b", "")
	require.NoError(t, err)
	for _, address := range s.dialed {
		assert.Equal(t, "93.184.216.34:443", address, "only the public address is connected to")
	}
}

func TestDialer_ConnectsToGitHubsTwoHostsAlone(t *testing.T) {
	d := dialer{
		lookup: func(context.Context, string, string) ([]netip.Addr, error) { return []netip.Addr{public}, nil },
		dial: func(context.Context, string, string) (net.Conn, error) {
			t.Error("connected")
			return nil, net.ErrClosed
		},
	}
	for _, address := range []string{"evil.example:443", "api.github.com:80", "github.com:443", "api.github.com:8443"} {
		_, err := d.public(t.Context(), "tcp", address)
		assert.Error(t, err, address)
	}
}

func TestFetch_HoldsAnswersToTheirBounds(t *testing.T) {
	s := repository(file("SKILL.md"))
	s.answers["raw.githubusercontent.com/a/b/"+head+"/SKILL.md"] = says(strings.Repeat("a", maxFile+1))
	_, err := fetch(t, s.client(t), "https://github.com/a/b", "")
	assert.ErrorIs(t, err, ErrBig)

	s = repository(file("SKILL.md"))
	s.answers[api+"git/trees/"+head+"?recursive=1"] = says(strings.Repeat(" ", maxTree+1))
	_, err = fetch(t, s.client(t), "https://github.com/a/b", "")
	assert.ErrorIs(t, err, ErrWide)
}

func TestFetch_EndsAnAnswerThatDoesNotEnd(t *testing.T) {
	s := repository(file("SKILL.md"))
	s.answers["raw.githubusercontent.com/a/b/"+head+"/SKILL.md"] = func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
	a, err := Parse("https://github.com/a/b")
	require.NoError(t, err)
	// The caller's deadline, which is nearer than the fetch's own.
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	_, err = s.client(t).Fetch(ctx, a, "")
	assert.ErrorIs(t, err, ErrUnreached)
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type reader func([]byte) (int, error)

func (f reader) Read(p []byte) (int, error) { return f(p) }

func TestGet_TakesNoAnswerThatEndsAsTheDeadlinePasses(t *testing.T) {
	c := &Client{http: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		// The body ends as a whole one does, once the deadline has passed.
		body := reader(func([]byte) (int, error) {
			<-r.Context().Done()
			return 0, io.EOF
		})
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
	})}}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()

	_, err := c.get(ctx, rawHost, maxFile, ErrBig, []string{"a", "b"}, "", "")

	assert.ErrorIs(t, err, ErrUnreached)
}

func TestFetch_SaysWhatGitHubRefused(t *testing.T) {
	for code, want := range map[int]errorx.Error{
		http.StatusForbidden:           ErrLimited,
		http.StatusTooManyRequests:     ErrLimited,
		http.StatusNotFound:            ErrNotFound,
		http.StatusUnprocessableEntity: ErrNotFound,
		http.StatusInternalServerError: ErrUnreached,
	} {
		s := repository()
		s.answers[api+"commits/HEAD"] = status(code)
		_, err := fetch(t, s.client(t), "https://github.com/a/b", "")
		assert.ErrorIs(t, err, want, "%d", code)
		assert.Equal(t, want.Kind(), errorx.KindOf(err), "%d: the page's status is read from the kind", code)
	}
}

func TestNew_UsesNoProxyAndNoCookies(t *testing.T) {
	c := New()
	transport, ok := c.http.Transport.(*http.Transport)
	require.True(t, ok)
	assert.Nil(t, transport.Proxy, "a proxy would choose the address")
	assert.Nil(t, c.http.Jar)
}
