package tokenbroker_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

const accessToken = "ya29.short-lived-access-token"

var now = time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)

// workspaces holds ann's workspace, registration REG1 with acme as ann,
// and the personal bot pat's, uid grn:root/iam/bot/p1.
type workspaces struct{ err error }

const (
	annGRN = "grn:acme/iam/bot/ann"
	patGRN = "grn:root/iam/bot/p1"
)

func (w workspaces) PrincipalFor(_ context.Context, name, uid string) (tokenbroker.Principal, bool, error) {
	if w.err != nil {
		return tokenbroker.Principal{}, false, w.err
	}
	switch {
	case name == egresssocket.ID("ann") && uid == "REG1":
		return tokenbroker.Principal{Bot: annGRN, Acting: func(context.Context) (registeredbot.Acting, bool, error) {
			return registeredbot.Acting{Organization: "acme", Slug: "ann"}, true, nil
		}}, true, nil
	case name == egresssocket.ID("pat") && uid == patGRN:
		return tokenbroker.Principal{Bot: patGRN}, true, nil
	}
	return tokenbroker.Principal{}, false, nil
}

// garam issues the mail connection to acme's ann, refuses any other
// with refuse, and counts what it is asked.
type garam struct {
	mu     sync.Mutex
	asked  []string
	refuse int
	token  tokenbroker.Token
}

func (g *garam) ConnectionToken(_ context.Context, a registeredbot.Acting, connection string) (tokenbroker.Token, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asked = append(g.asked, a.Organization+"/"+a.Slug+"/"+connection)
	if connection != "mail" {
		return tokenbroker.Token{}, &tokenbroker.Refusal{Status: g.refuse}
	}
	return g.token, nil
}

func newGaram() *garam {
	return &garam{refuse: 403, token: tokenbroker.Token{AccessToken: accessToken, ExpiresAt: now.Add(time.Hour),
		Hosts: []string{"gmail.googleapis.com"}, Header: tokenbroker.Header{Name: "Authorization", Scheme: "Bearer"},
		UserAgentComment: "garam-bot=grn:acme/iam/bot/ann; owner=grn:user/ada", TokenType: "Bearer"}}
}

// serving serves a broker over w and g on its socket in a gateway's
// folder, logging to the buffer it answers, and answers a client the
// gateway would be.
func serving(t *testing.T, w tokenbroker.Workspaces, g tokenbroker.Garam, with ...func(*tokenbroker.Config)) (tokenv1.TokenBrokerClient, string, *bytes.Buffer) {
	t.Helper()
	dir, err := os.MkdirTemp("", "tb")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	logs := &bytes.Buffer{}
	cfg := tokenbroker.Config{Workspaces: w, Garam: g, Log: slog.New(slog.NewTextHandler(logs, nil)),
		Now: func() time.Time { return now }}
	for _, f := range with {
		f(&cfg)
	}
	b := tokenbroker.New(cfg)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- b.Serve(ctx, egresssocket.TokenBroker(dir)) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})
	// The socket's file appears when it is bound, before it listens, and a
	// call made in between is refused: what is waited on is a connection.
	require.Eventually(t, func() bool {
		c, err := net.Dial("unix", egresssocket.TokenBroker(dir))
		return err == nil && c.Close() == nil
	}, 5*time.Second, 10*time.Millisecond)
	// The socket is dialed by its path: gRPC's unix:// target takes no
	// path with a drive letter.
	conn, err := grpc.NewClient("passthrough:///token-broker", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", egresssocket.TokenBroker(dir))
		}))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return tokenv1.NewTokenBrokerClient(conn), dir, logs
}

func ask(connection, namespace, name, uid string) *tokenv1.IssueTokenRequest {
	return &tokenv1.IssueTokenRequest{Connection: connection, Workspace: &tokenv1.Workspace{
		Sandbox: &tokenv1.Sandbox{Namespace: namespace, Name: name, Uid: uid}}}
}

func TestIssueToken_AsksGaramAsTheBotEachTimeAndKeepsNothing(t *testing.T) {
	g := newGaram()
	client, dir, logs := serving(t, workspaces{}, g)

	for range 2 {
		resp, err := client.IssueToken(t.Context(), ask("mail", tokenbroker.Namespace, egresssocket.ID("ann"), "REG1"))
		require.NoError(t, err)
		assert.Equal(t, accessToken, resp.GetAccessToken())
		assert.Equal(t, now.Add(time.Hour), resp.GetExpiresAt().AsTime())
		assert.Equal(t, []string{"gmail.googleapis.com"}, resp.GetHosts())
		assert.Equal(t, "Authorization", resp.GetHeader().GetName())
		assert.Equal(t, "Bearer", resp.GetHeader().GetScheme())
		assert.Equal(t, "garam-bot=grn:acme/iam/bot/ann; owner=grn:user/ada", resp.GetUserAgentComment(),
			"the comment garam named goes to the gateway as it is")
		assert.Equal(t, "Bearer", resp.GetTokenType(), "and so does the kind of token")
	}

	assert.Equal(t, []string{"acme/ann/mail", "acme/ann/mail"}, g.asked,
		"each request the gateway makes is asked of garam: the broker keeps no token")
	info, err := os.Stat(egresssocket.TokenBroker(dir))
	require.NoError(t, err)
	// Windows keeps no mode that says who may open a socket: the folder's
	// owner is what Serve reads there.
	if runtime.GOOS != "windows" {
		assert.Equal(t, fs.FileMode(0o600), info.Mode().Perm(), "the socket is the owner's alone")
	}
	assert.NotContains(t, logs.String(), accessToken)
	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&fs.ModeSocket != 0 {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		assert.NotContains(t, string(raw), accessToken, "no file of the PC holds the token: %s", path)
		return nil
	}))
}

func TestIssueToken_RefusesAWorkspaceTheDesktopDidNotNameWithoutAskingGaram(t *testing.T) {
	g := newGaram()
	client, _, _ := serving(t, workspaces{}, g)

	for name, tc := range map[string]struct {
		req  *tokenv1.IssueTokenRequest
		code codes.Code
	}{
		"no Sandbox":                 {&tokenv1.IssueTokenRequest{Connection: "mail", Workspace: &tokenv1.Workspace{}}, codes.InvalidArgument},
		"no connection":              {ask("", tokenbroker.Namespace, egresssocket.ID("ann"), "REG1"), codes.InvalidArgument},
		"a cluster's namespace":      {ask("mail", "agents", egresssocket.ID("ann"), "REG1"), codes.PermissionDenied},
		"another bot's workspace":    {ask("mail", tokenbroker.Namespace, egresssocket.ID("bea"), "REG1"), codes.PermissionDenied},
		"an ended registration's id": {ask("mail", tokenbroker.Namespace, egresssocket.ID("ann"), "REG0"), codes.PermissionDenied},
	} {
		_, err := client.IssueToken(t.Context(), tc.req)
		assert.Equal(t, tc.code, status.Code(err), name)
	}
	assert.Empty(t, g.asked)
}

func TestIssueToken_AnswersGaramsRefusalByItsCode(t *testing.T) {
	for answered, want := range map[int]codes.Code{
		403: codes.PermissionDenied, 404: codes.NotFound, 409: codes.FailedPrecondition, 429: codes.Unavailable, 503: codes.Unavailable,
	} {
		g := newGaram()
		g.refuse = answered
		client, _, _ := serving(t, workspaces{}, g)

		_, err := client.IssueToken(t.Context(), ask("drive", tokenbroker.Namespace, egresssocket.ID("ann"), "REG1"))

		assert.Equal(t, want, status.Code(err), "garam's %d", answered)
	}
}

func TestIssueToken_TakesAnAnswerThatDoesNotCheckAsNone(t *testing.T) {
	for name, token := range map[string]tokenbroker.Token{
		"expired":      {AccessToken: accessToken, ExpiresAt: now, Hosts: []string{"a.example.com"}, Header: tokenbroker.Header{Name: "Authorization"}},
		"no host":      {AccessToken: accessToken, ExpiresAt: now.Add(time.Hour), Header: tokenbroker.Header{Name: "Authorization"}},
		"a line break": {AccessToken: "a\nb", ExpiresAt: now.Add(time.Hour), Hosts: []string{"a.example.com"}, Header: tokenbroker.Header{Name: "Authorization"}},
		"no header":    {AccessToken: accessToken, ExpiresAt: now.Add(time.Hour), Hosts: []string{"a.example.com"}},
	} {
		g := newGaram()
		g.token = token
		client, _, _ := serving(t, workspaces{}, g)

		_, err := client.IssueToken(t.Context(), ask("mail", tokenbroker.Namespace, egresssocket.ID("ann"), "REG1"))

		assert.Equal(t, codes.Unavailable, status.Code(err), name)
	}
}

func TestIssueToken_AnswersUnavailableWhereTheRegistrationsCannotBeRead(t *testing.T) {
	client, _, _ := serving(t, workspaces{err: errors.New("database is locked")}, newGaram())

	_, err := client.IssueToken(t.Context(), ask("mail", tokenbroker.Namespace, egresssocket.ID("ann"), "REG1"))

	assert.Equal(t, codes.Unavailable, status.Code(err))
}
