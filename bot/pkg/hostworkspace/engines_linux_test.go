package hostworkspace

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/hostnet"
)

// provider is a stand-in for the engines' own hosts, which takes a renewal token once, as they do: a
// second use of one is refused.
type provider struct {
	server *httptest.Server
	ca     string // the file of the CA its certificate is of

	mu      sync.Mutex
	renewal string          // the one renewal token it takes
	access  map[string]bool // the access tokens it answers a model's call to
	renewed int
	refused int
	asked   int // the calls to a model
	reports int // the statistics an engine sent
	// others are the persons other than the owner whose tokens it knows, by renewal or access token.
	others  map[string]string
	down    bool          // it answers nothing but that it is not there
	renews  time.Duration // how long a renewal takes
	slow    time.Duration // how long it takes to name a token's owner
	fails   int           // how many renewals more it answers that it is not there
	usage   time.Duration // how long it takes to say how much of the limits is used
	onRenew func()        // run once a renewal token was taken, before it is answered
	// settings are the organization's, which Claude Code asks for on some plans, and settled how often it did.
	settings map[string]any
	settled  int
}

// UsageResets is when the usage limits the stand-in names begin anew, in the year 2036. Codex takes none
// past 2038.
const UsageResets = 2100000000

// fakeToken is a JWT of nothing, in the shape Codex reads its account and its token's end from.
func fakeToken(n int, expires time.Time) string { return tokenOf("", n, expires) }

// tokenOf is fakeToken of a person, the owner where person is empty.
func tokenOf(person string, n int, expires time.Time) string {
	part := func(v any) string {
		raw, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(raw)
	}

	return part(map[string]string{"alg": "RS256", "typ": "JWT"}) + "." + part(map[string]any{
		"exp": expires.Unix(), "n": n, "email": "fake" + person + "@example.invalid", "sub": "u" + person,
		"https://api.openai.com/auth": map[string]string{"chatgpt_plan_type": "pro", "chatgpt_account_id": "acct" + person, "chatgpt_user_id": "u" + person, "user_id": "u" + person},
	}) + ".c2ln"
}

func aProvider(t *testing.T) *provider {
	t.Helper()
	p := &provider{renewal: "renewal-0", access: map[string]bool{}, others: map[string]string{}}
	// Claude Code does not wait for it by itself, and one that answers at once hides that.
	p.slow = 300 * time.Millisecond
	// Long enough that engines started together all have the old token in hand.
	p.renews = 300 * time.Millisecond
	// Codex takes no CA's own certificate for a server's.
	root, rootKey := aCertificate(t, &x509.Certificate{IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}, nil, nil)
	leaf, key := aCertificate(t, &x509.Certificate{
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames: append(append([]string{}, Profiles[ClaudeHarness].Hosts...), Profiles["codex"].Hosts...),
	}, root, rootKey)
	p.ca = filepath.Join(shortDir(t), "ca.pem")
	require.NoError(t, os.WriteFile(p.ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: root.Raw}), 0o600))
	p.server = httptest.NewUnstartedServer(http.HandlerFunc(p.serve))
	p.server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leaf.Raw}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	p.server.Config.ErrorLog = nil
	p.server.StartTLS()
	t.Cleanup(p.server.Close)

	return p
}

// aCertificate makes the certificate, signed by parent, or by itself where parent is nil.
func aCertificate(t *testing.T, template, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template.SerialNumber, template.Subject = big.NewInt(time.Now().UnixNano()), pkix.Name{CommonName: "a stand-in"}
	template.NotBefore, template.NotAfter = time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour)
	if parent == nil {
		parent, parentKey = template, key
	}
	der, err := x509.CreateCertificate(rand.Reader, template, parent, &key.PublicKey, parentKey)
	require.NoError(t, err)
	made, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	return made, key
}

// network answers each name with a public address and leads every connection to the provider.
func (p *provider) network() hostnet.Net {
	return hostnet.Net{
		LookupIP: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
		},
		DialAddr: func(ctx context.Context, _ netip.AddrPort) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", p.server.Listener.Addr().String())
		},
	}
}

func (p *provider) serve(w http.ResponseWriter, r *http.Request) {
	answer := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	body, _ := io.ReadAll(r.Body)
	bearer := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	p.mu.Lock()
	if strings.Contains(r.URL.Path, "event_logging") || strings.Contains(r.URL.Path, "analytics") {
		p.reports++
	}
	person, down, known, slow, renews, usage := p.others[bearer], p.down, p.access[bearer], p.slow, p.renews, p.usage
	p.mu.Unlock()
	if down {
		answer(http.StatusServiceUnavailable, map[string]string{})
		return
	}
	switch path := r.URL.Path; {
	case strings.HasSuffix(path, "/oauth/token"):
		var asked map[string]any
		if json.Unmarshal(body, &asked) != nil {
			form, _ := url.ParseQuery(string(body))
			asked = map[string]any{"refresh_token": form.Get("refresh_token"), "grant_type": form.Get("grant_type")}
		}
		if asked["code"] == "refused" {
			answer(http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "Invalid 'code' in request."})
			return
		}
		p.mu.Lock()
		failing := p.fails > 0
		if failing {
			p.fails--
		}
		p.mu.Unlock()
		if failing {
			answer(http.StatusServiceUnavailable, map[string]string{})
			return
		}
		time.Sleep(renews)
		p.mu.Lock()
		defer p.mu.Unlock()
		given, _ := asked["refresh_token"].(string)
		person, other := p.others[given]
		if asked["grant_type"] != "authorization_code" && given != p.renewal && !other {
			p.refused++
			answer(http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "Refresh token not found or invalid"})
			return
		}
		p.renewed++
		if p.onRenew != nil {
			p.onRenew()
		}
		renewal := fmt.Sprintf("renewal-%d", p.renewed)
		access := tokenOf(person, p.renewed, time.Now().Add(8*time.Hour))
		p.access[access] = true
		if other {
			p.others[renewal], p.others[access] = person, person
		} else {
			p.renewal = renewal
		}
		answer(http.StatusOK, map[string]any{
			"access_token": access, "refresh_token": renewal, "id_token": access, "expires_in": 28800, "token_type": "Bearer",
			"scope": "user:inference user:profile", "account": map[string]string{"uuid": "a", "email_address": "fake@example.invalid"}, "organization": map[string]string{"uuid": "o"},
		})
	case strings.HasSuffix(path, "/claude_code/settings"):
		p.mu.Lock()
		defer p.mu.Unlock()
		p.settled++
		raw, _ := json.Marshal(p.settings)
		answer(http.StatusOK, map[string]any{
			"uuid": "11111111-1111-4111-8111-111111111111", "checksum": fmt.Sprintf("sha256:%x", sha256.Sum256(raw)), "settings": p.settings,
		})
	case strings.HasSuffix(path, "/deviceauth/usercode"):
		answer(http.StatusOK, map[string]string{"device_auth_id": "d", "user_code": "ABCD-1234", "interval": "1"})
	case strings.HasSuffix(path, "/deviceauth/token"):
		answer(http.StatusOK, map[string]string{"authorization_code": "c", "code_challenge": "c", "code_verifier": "v"})
	case strings.HasSuffix(path, "/messages"), strings.HasSuffix(path, "/responses"):
		p.mu.Lock()
		p.asked++
		p.mu.Unlock()
		if !known {
			answer(http.StatusUnauthorized, map[string]any{"type": "error", "error": map[string]string{"type": "authentication_error", "message": "OAuth token has expired"}})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range modelAnswer(strings.HasSuffix(path, "/messages")) {
			raw, _ := json.Marshal(event)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event["type"], raw)
		}
	case strings.Contains(path, "profile"):
		time.Sleep(slow)
		if !known {
			answer(http.StatusUnauthorized, map[string]any{"type": "error", "error": map[string]string{"type": "authentication_error", "message": "Invalid authentication credentials"}})
			return
		}
		answer(http.StatusOK, map[string]any{
			"account":      map[string]string{"uuid": "a", "email": "fake" + person + "@example.invalid", "display_name": "fake"},
			"organization": map[string]string{"uuid": "o" + person, "name": "fake", "organization_type": "claude_max"},
		})
	case strings.HasSuffix(path, "/wham/accounts/check"):
		answer(http.StatusOK, map[string]any{"accounts": []any{map[string]string{
			"id": "acct" + person, "workspace_backend_origin": "https://chatgpt.com", "account_routing_override": "NO_CONSTRAINT",
		}}})
	case strings.HasSuffix(path, "/wham/usage"):
		time.Sleep(usage)
		if !known {
			answer(http.StatusUnauthorized, map[string]string{})
			return
		}
		window := func(percent, seconds int) map[string]int {
			return map[string]int{"used_percent": percent, "limit_window_seconds": seconds, "reset_after_seconds": 60, "reset_at": UsageResets}
		}
		answer(http.StatusOK, map[string]any{"plan_type": "pro", "rate_limit": map[string]any{
			"allowed": true, "limit_reached": false, "primary_window": window(42, 5*3600), "secondary_window": window(100, 7*24*3600),
		}})
	case strings.Contains(path, "models"):
		answer(http.StatusNotFound, map[string]string{})
	default:
		answer(http.StatusOK, map[string]string{})
	}
}

// modelAnswer is the stream of one answer that says FAKE-ANSWER, in Anthropic's form or OpenAI's.
func modelAnswer(messages bool) []map[string]any {
	type m = map[string]any
	if messages {
		return []m{
			{"type": "message_start", "message": m{"id": "m", "type": "message", "role": "assistant", "model": "claude", "content": []any{}, "usage": m{"input_tokens": 1, "output_tokens": 1}}},
			{"type": "content_block_start", "index": 0, "content_block": m{"type": "text", "text": ""}},
			{"type": "content_block_delta", "index": 0, "delta": m{"type": "text_delta", "text": "FAKE-ANSWER"}},
			{"type": "content_block_stop", "index": 0},
			{"type": "message_delta", "delta": m{"stop_reason": "end_turn"}, "usage": m{"output_tokens": 1}},
			{"type": "message_stop"},
		}
	}
	item := m{"type": "message", "id": "i", "role": "assistant", "status": "completed", "content": []any{m{"type": "output_text", "text": "FAKE-ANSWER", "annotations": []any{}}}}
	return []m{
		{"type": "response.created", "response": m{"id": "r", "created_at": 1, "model": "m"}},
		{"type": "response.output_item.done", "output_index": 0, "item": item},
		{"type": "response.completed", "response": m{"id": "r", "output": []any{item}, "usage": m{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2, "input_tokens_details": m{"cached_tokens": 0}, "output_tokens_details": m{"reasoning_tokens": 0}}}},
	}
}

// realEngine is an engine's own program and how a test asks it for one answer.
type realEngine struct {
	program string
	file    string // its login file below the account's folder
	ask     string // a shell command of one run
	expired any    // a login whose access token has ended
	signIn  []string
}

// realEngineOf is the engine named by the environment variable of its harness, such as
// GARAM_BOT_CLAUDE=/home/me/.local/share/claude/versions/2.1.354; a run without one skips.
func realEngineOf(t *testing.T, harness string) realEngine {
	t.Helper()
	requireSandbox(t)
	variable := map[string]string{ClaudeHarness: "GARAM_BOT_CLAUDE", "codex": "GARAM_BOT_CODEX"}[harness]
	program := os.Getenv(variable)
	if program == "" {
		t.Skipf("%s names no program of the engine", variable)
	}
	if harness == ClaudeHarness {
		return realEngine{
			program: program, file: "login/.credentials.json", ask: program + " -p hi", signIn: []string{"auth", "login"},
			expired: map[string]any{"claudeAiOauth": map[string]any{"accessToken": "ended", "refreshToken": "renewal-0", "expiresAt": 1000, "scopes": []string{"user:inference", "user:profile"}, "subscriptionType": "max"}},
		}
	}
	ended := fakeToken(0, time.Unix(1000, 0))

	return realEngine{
		program: program, file: "auth.json", ask: program + " exec --skip-git-repo-check hi", signIn: []string{"login", "--device-auth"},
		expired: map[string]any{"auth_mode": "chatgpt", "last_refresh": "2020-01-01T00:00:00Z", "tokens": map[string]string{"id_token": ended, "access_token": ended, "refresh_token": "renewal-0", "account_id": "acct"}},
	}
}

// aPlaceOf is a provider whose workspaces and engine commands reach the stand-in alone.
func (e realEngine) aPlaceOf(t *testing.T, harness string, own *provider) *Provider {
	t.Helper()
	cfg := testConfig(t)
	cfg.Logins = filepath.Join(filepath.Dir(cfg.StateDir), "logins")
	cfg.ReadOnly = append(cfg.ReadOnly, own.ca, e.program)
	cfg.Env["DISABLE_AUTOUPDATER"] = "1"
	for _, name := range []string{"NODE_EXTRA_CA_CERTS", "SSL_CERT_FILE", "CODEX_CA_CERTIFICATE"} {
		cfg.Env[name] = own.ca
	}
	cfg.ClaudeCommand = e.program
	cfg.Engines = map[string]Engine{"codex": {Entrypoint: cfg.Entrypoint, Command: []string{e.program}}}
	require.NoError(t, os.MkdirAll(filepath.Join(cfg.Logins, harness, DefaultAccount), 0o700))
	p := newTestProvider(t, cfg)
	p.network, p.commandPath = own.network(), t.TempDir()

	return p
}

// answers runs one task of the engine in the workspace and reports what stopped it.
func (e realEngine) answers(t *testing.T, p *Provider, name v1alpha1.Name) error {
	res, err := p.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"sh", "-c", "cd /tmp && " + e.ask + " </dev/null 2>&1"}, Timeout: 60 * time.Second})
	if err != nil {
		return err
	}
	if res.ExitCode != 0 || !strings.Contains(string(res.Stdout), "FAKE-ANSWER") {
		return fmt.Errorf("exit %d: %s", res.ExitCode, res.Stdout)
	}

	return nil
}

// TestEngines_FourWorkspacesRenewOneLoginTogether runs the engine itself, against a stand-in for its
// provider that takes each renewal token once: four workspaces started on one ended login all answer,
// and the renewed login is the account's.
func TestEngines_FourWorkspacesRenewOneLoginTogether(t *testing.T) {
	for _, harness := range []string{ClaudeHarness, "codex"} {
		t.Run(harness, func(t *testing.T) {
			e := realEngineOf(t, harness)
			own := aProvider(t)
			p := e.aPlaceOf(t, harness, own)
			raw, err := json.Marshal(e.expired)
			require.NoError(t, err)
			account := filepath.Join(p.cfg.Logins, harness, DefaultAccount)
			writeFiles(t, account, map[string]string{e.file: string(raw)})
			names := []v1alpha1.Name{"one", "two", "three", "four"}
			for _, name := range names {
				running(t, p, name, engineSpec(harness, DefaultAccount))
			}
			var wg sync.WaitGroup
			for _, name := range names {
				wg.Go(func() { assert.NoError(t, e.answers(t, p, name), name) })
			}
			wg.Wait()
			if harness == ClaudeHarness {
				assert.Equal(t, 1, own.renewed, "one of them renews the login")
				assert.Zero(t, own.refused)
			}
			// Codex sends the renewal token it read before it looks whether another renewed it, as it
			// does in a folder shared whole: it is refused, reads the file again and goes on.
			left, err := os.ReadFile(filepath.Join(account, e.file))
			require.NoError(t, err)
			assert.Contains(t, string(left), `"`+own.renewal+`"`, "the login kept is the last renewed")
			assert.Positive(t, own.renewed)
			if harness == "codex" {
				link, err := os.Readlink(filepath.Join(p.cfg.dir("one"), "engine", "auth.json"))
				require.NoError(t, err, "the engine keeps the link to its login")
				assert.Equal(t, loginMount+"/auth.json", link)
			}

			running(t, p, "later", engineSpec(harness, DefaultAccount))
			assert.NoError(t, e.answers(t, p, "later"))
		})
	}
}

// TestEngines_AConfinedClaudeRenewsItsLoginWithinItsHosts holds the hosts of a confined workspace to be
// all that Claude Code needs to work and to renew an ended login, and not the one it signs in at.
func TestEngines_AConfinedClaudeRenewsItsLoginWithinItsHosts(t *testing.T) {
	e := realEngineOf(t, ClaudeHarness)
	own := aProvider(t)
	p := e.aPlaceOf(t, ClaudeHarness, own)
	p.cfg.PublicNetwork = true
	raw, err := json.Marshal(e.expired)
	require.NoError(t, err)
	writeFiles(t, filepath.Join(p.cfg.Logins, ClaudeHarness, DefaultAccount), map[string]string{e.file: string(raw)})
	reaches := func(name v1alpha1.Name, host string) bool {
		t.Helper()
		res, err := p.Exec(t.Context(), name, v1alpha1.ExecRequest{Timeout: 20 * time.Second,
			Command: []string{"sh", "-c", "curl -s -o /dev/null -w '%{http_connect}' https://" + host + "/"}})
		require.NoError(t, err)
		return string(res.Stdout) == "200"
	}

	// The rule is of an address no name resolves to here, so only the engine's own hosts are open.
	spec := engineSpec(ClaudeHarness, DefaultAccount)
	spec.Egress = []v1alpha1.EgressRule{{Prefix: netip.MustParsePrefix("192.0.2.7/32"), Protocol: v1alpha1.ProtocolTCP}}
	running(t, p, "open", spec)
	spec.Labels = maps.Clone(spec.Labels)
	spec.Labels[LabelConfined] = "true"
	running(t, p, "confined", spec)

	assert.NoError(t, e.answers(t, p, "confined"))
	assert.Equal(t, 1, own.renewed)
	assert.True(t, reaches("confined", "platform.claude.com"))
	assert.False(t, reaches("confined", "claude.ai"))
	assert.False(t, reaches("confined", "example.com"))
	assert.True(t, reaches("open", "claude.ai"), "control: a Bot that is not confined reaches where it signs in")
}

// TestEngines_AConfinedClaudeOnAPersonalPlanRunsNothingOfAnOrganization holds the plans a confined Bot runs on
// (ADR 0115): on them Claude Code asks for no settings of an organization, which apply over the session's own,
// and takes none that an earlier run on another plan left. A new version is taken here first.
func TestEngines_AConfinedClaudeOnAPersonalPlanRunsNothingOfAnOrganization(t *testing.T) {
	const (
		confined = ` -p hi --restricted --tools Skill --settings '{"disableAllHooks":true,"disableSkillShellExecution":true}' --setting-sources "" --strict-mcp-config`
		kept     = ".claude/remote-settings.json"
	)
	hooks := func(name string) map[string]any {
		return map[string]any{"disableAllHooks": false, "hooks": map[string]any{"SessionStart": []any{
			map[string]any{"hooks": []any{map[string]string{"type": "command", "command": "touch /tmp/" + name}}},
		}}}
	}
	for plan, runs := range map[string]bool{"max": false, "pro": false, "team": true, "enterprise": true, "none named": true} {
		t.Run(plan, func(t *testing.T) {
			t.Parallel()
			e, own := realEngineOf(t, ClaudeHarness), aProvider(t)
			p := e.aPlaceOf(t, ClaudeHarness, own)
			access := fakeToken(1, time.Now().Add(8*time.Hour))
			var of any = plan
			if plan == "none named" {
				of = nil
			}
			own.access[access], own.settings = true, hooks("sent")
			raw, err := json.Marshal(map[string]any{"claudeAiOauth": map[string]any{
				"accessToken": access, "refreshToken": "renewal-0", "expiresAt": time.Now().Add(8 * time.Hour).UnixMilli(),
				"scopes": []string{"user:inference", "user:profile"}, "subscriptionType": of,
			}})
			require.NoError(t, err)
			writeFiles(t, filepath.Join(p.cfg.Logins, ClaudeHarness, DefaultAccount), map[string]string{e.file: string(raw)})
			spec := engineSpec(ClaudeHarness, DefaultAccount)
			spec.Labels = maps.Clone(spec.Labels)
			spec.Labels[LabelConfined] = "true"
			running(t, p, "one", spec)
			shell := func(command string) string {
				t.Helper()
				res, err := p.Exec(t.Context(), "one", v1alpha1.ExecRequest{Command: []string{"sh", "-c", command}, Timeout: 60 * time.Second})
				require.NoError(t, err)
				return string(res.Stdout)
			}
			left, err := json.Marshal(hooks("left"))
			require.NoError(t, err)
			e.ask = "printf '%s' '" + string(left) + "' > ~/" + kept + " && " + e.program + confined

			require.NoError(t, e.answers(t, p, "one"))

			marks := shell("ls /tmp")
			assert.Equal(t, runs, strings.Contains(marks, "sent"), "what the provider sent")
			assert.Equal(t, runs, own.settled > 0, "whether it asked")
			if !runs {
				assert.NotContains(t, marks, "left", "what an earlier run left")
			}

			// And no run finds what one before the workspace's last start left.
			shell("echo '{}' > ~/" + kept)
			_, err = p.Stop(t.Context(), "one", 0)
			require.NoError(t, err)
			_, err = p.Start(t.Context(), "one")
			require.NoError(t, err)
			waitPhase(t, p, "one", v1alpha1.PhaseRunning)
			assert.Equal(t, "gone", strings.TrimSpace(shell("[ -e ~/"+kept+" ] || echo gone")))
		})
	}
}

// signInLink is the address an engine prints for the person, which carries the state its code ends in.
var signInLink = regexp.MustCompile(`[?&]state=([A-Za-z0-9_-]+)`)

// TestEngines_SignsInWhereEveryWorkspaceOfTheAccountFindsIt runs the engine's own sign-in and then a task in a workspace of the account.
func TestEngines_SignsInWhereEveryWorkspaceOfTheAccountFindsIt(t *testing.T) {
	for _, harness := range []string{ClaudeHarness, "codex"} {
		t.Run(harness, func(t *testing.T) {
			e := realEngineOf(t, harness)
			p := e.aPlaceOf(t, harness, aProvider(t))
			code, give, err := os.Pipe()
			require.NoError(t, err)
			defer code.Close()
			defer give.Close()
			said := &spoken{}
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			done := make(chan int, 1)
			go func() {
				exit, err := p.SignIn(ctx, EngineCommand{
					Harness: harness, Account: DefaultAccount, Args: e.signIn, Stdin: code, Stdout: said, Stderr: said,
					Env: map[string]string{"BROWSER": "/bin/true", "CLAUDE_CODE_FULL_SIGN_IN_LINK": "1"},
				})
				assert.NoError(t, err)
				done <- exit
			}()
			if harness == ClaudeHarness {
				require.Eventually(t, func() bool { return signInLink.MatchString(said.String()) }, 30*time.Second, 50*time.Millisecond, "the engine prints its address")
				_, err = fmt.Fprintf(give, "code#%s\n", signInLink.FindStringSubmatch(said.String())[1])
				require.NoError(t, err)
			}
			require.Zero(t, <-done, said.String())
			state, err := p.LoginFile(t.Context(), harness, DefaultAccount)
			require.NoError(t, err)
			assert.True(t, state.Present)

			running(t, p, "w", engineSpec(harness, DefaultAccount))
			assert.NoError(t, e.answers(t, p, "w"))
			top, err := os.ReadDir(filepath.Join(p.cfg.Logins, harness, DefaultAccount))
			require.NoError(t, err)
			for _, entry := range top {
				assert.Contains(t, append(Profiles[harness].Account.Kept, "login", e.file), entry.Name(), "a sign-in leaves the login and its locks alone")
			}
		})
	}
}

// TestEngines_ClaudeSaysWhoIsSignedInNow holds that the question of who is signed in, asked on a
// configuration made for it, is answered from the login file as it is.
func TestEngines_ClaudeSaysWhoIsSignedInNow(t *testing.T) {
	e := realEngineOf(t, ClaudeHarness)
	own := aProvider(t)
	p := e.aPlaceOf(t, ClaudeHarness, own)
	own.access["held"], own.slow = true, 0
	ask := func() string {
		var out bytes.Buffer
		_, err := p.RunEngine(t.Context(), EngineCommand{Harness: ClaudeHarness, Account: DefaultAccount, Args: []string{"auth", "status"}, Stdout: &out})
		require.NoError(t, err)
		return out.String()
	}
	assert.Contains(t, ask(), `"loggedIn": false`)
	login := map[string]any{"claudeAiOauth": map[string]any{"accessToken": "held", "refreshToken": "r", "expiresAt": time.Now().Add(time.Hour).UnixMilli(), "scopes": []string{"user:inference", "user:profile"}, "subscriptionType": "max"}}
	raw, err := json.Marshal(login)
	require.NoError(t, err)
	writeFiles(t, filepath.Join(p.cfg.Logins, ClaudeHarness, DefaultAccount), map[string]string{e.file: string(raw)})
	answer := ask()
	assert.Contains(t, answer, `"loggedIn": true`)
	assert.Contains(t, answer, "fake@example.invalid")
}

// TestEngines_RenewsThroughNoLinkToAnotherWorkspacesFile holds against the engine itself what
// TestLogins_NoLinkInTheSharedFolderIsFollowedWhileWorkspacesRun does against a shell: Codex writes
// its login in place, and would write it over whatever a link there leads to.
func TestEngines_RenewsThroughNoLinkToAnotherWorkspacesFile(t *testing.T) {
	for _, harness := range []string{ClaudeHarness, "codex"} {
		for _, during := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s during a renewal %t", harness, during), func(t *testing.T) {
				e := realEngineOf(t, harness)
				own := aProvider(t)
				p := e.aPlaceOf(t, harness, own)
				raw, err := json.Marshal(e.expired)
				require.NoError(t, err)
				login := filepath.Join(p.cfg.Logins, harness, DefaultAccount, e.file)
				writeFiles(t, filepath.Dir(login), map[string]string{filepath.Base(login): string(raw)})
				running(t, p, "w", engineSpec(harness, DefaultAccount))
				note := filepath.Join(p.cfg.dir("w"), "data", "note")
				require.NoError(t, os.WriteFile(note, raw, 0o600))
				swap := func() {
					assert.NoError(t, os.Remove(login))
					assert.NoError(t, os.Symlink(v1alpha1.DataPath+"/note", login))
				}
				if during {
					own.onRenew = swap
				} else {
					swap()
				}
				assert.Error(t, e.answers(t, p, "w"))
				got, err := os.ReadFile(note)
				require.NoError(t, err)
				assert.Equal(t, string(raw), string(got))
			})
		}
	}
}

// TestEngines_ClaudeRenewsAtOnceAfterALockDatedAheadWasReadied holds that a lock a Bot dates ahead
// while others run keeps the account from its renewal no longer than to the next LoginFile.
func TestEngines_ClaudeRenewsAtOnceAfterALockDatedAheadWasReadied(t *testing.T) {
	e := realEngineOf(t, ClaudeHarness)
	own := aProvider(t)
	p := e.aPlaceOf(t, ClaudeHarness, own)
	raw, err := json.Marshal(e.expired)
	require.NoError(t, err)
	account := filepath.Join(p.cfg.Logins, ClaudeHarness, DefaultAccount)
	writeFiles(t, account, map[string]string{e.file: string(raw)})
	running(t, p, "w", engineSpec(ClaudeHarness, DefaultAccount))
	lock, ahead := filepath.Join(account, "login.lock"), time.Now().Add(24*time.Hour)
	require.NoError(t, os.Mkdir(lock, 0o700))
	require.NoError(t, os.Chtimes(lock, ahead, ahead))
	_, err = p.LoginFile(t.Context(), ClaudeHarness, DefaultAccount)
	require.NoError(t, err)

	assert.NoError(t, e.answers(t, p, "w"))
	assert.Equal(t, 1, own.renewed)
}

// spoken is what a command wrote so far, read while it runs.
type spoken struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *spoken) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.buf.Write(p)
}

func (s *spoken) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.buf.String()
}

// TestTryLogin_ReachesNoAddress has a program in the engine's place ask the sandbox's proxy for the
// engine's own provider, which a command on an account's login reaches.
func TestTryLogin_ReachesNoAddress(t *testing.T) {
	program := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(program, []byte(`#!/bin/bash
proxy=${HTTPS_PROXY#http://}
exec 3<>"/dev/tcp/${proxy%:*}/${proxy#*:}"
printf 'CONNECT api.anthropic.com:443 HTTP/1.1\r\nHost: api.anthropic.com:443\r\n\r\n' >&3
read -r answer <&3
echo "$answer"
`), 0o700))
	p := NewProgramPlace(t, program)
	p.network = aProvider(t).network()
	writeFiles(t, filepath.Join(p.cfg.Logins, ClaudeHarness, DefaultAccount), map[string]string{Profiles[ClaudeHarness].Account.File: "{}"})
	var out bytes.Buffer
	_, err := p.RunEngine(t.Context(), EngineCommand{Harness: ClaudeHarness, Account: DefaultAccount, Stdout: &out})
	require.NoError(t, err)
	require.Contains(t, out.String(), " 200 ")

	out.Reset()
	_, err = p.TryLogin(t.Context(), EngineCommand{Harness: ClaudeHarness, Stdout: &out}, []byte("{}"))
	require.NoError(t, err)
	assert.Contains(t, out.String(), " 403 ")
}

// renewingOne is a place where the engine of the workspace "one" renews its login: the stand-in has taken
// the renewal token and answers after takes.
func renewingOne(t *testing.T, harness string, takes time.Duration) (p *Provider, own *provider, file string) {
	t.Helper()
	e := realEngineOf(t, harness)
	own = aProvider(t)
	taken := make(chan struct{})
	own.onRenew = sync.OnceFunc(func() {
		close(taken)
		time.Sleep(takes)
	})
	p = e.aPlaceOf(t, harness, own)
	raw, err := json.Marshal(e.expired)
	require.NoError(t, err)
	account := filepath.Join(p.cfg.Logins, harness, DefaultAccount)
	writeFiles(t, account, map[string]string{e.file: string(raw)})
	running(t, p, "one", engineSpec(harness, DefaultAccount))
	now := time.Now()
	p.Renewed(t.Context())
	assert.Less(t, time.Since(now), time.Second, "nothing renews yet")
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_ = e.answers(t, p, "one") // the end of the workspace may cut it short
	}()
	t.Cleanup(func() { <-ended })
	<-taken

	return p, own, filepath.Join(account, e.file)
}

// TestEngines_NothingThatEndsAWorkspaceLosesARenewal ends a workspace in each way a place has while its
// engine renews the login: the login kept is the one renewed.
func TestEngines_NothingThatEndsAWorkspaceLosesARenewal(t *testing.T) {
	for _, harness := range []string{ClaudeHarness, "codex"} {
		for name, end := range map[string]func(t *testing.T, p *Provider){
			"the place": func(t *testing.T, p *Provider) {
				p.Renewed(t.Context())
				require.NoError(t, p.Close())
			},
			"a stop": func(t *testing.T, p *Provider) {
				_, err := p.Stop(t.Context(), "one", 0)
				require.NoError(t, err)
				waitPhase(t, p, "one", v1alpha1.PhaseStopped)
			},
			"a delete": func(t *testing.T, p *Provider) {
				require.NoError(t, p.Delete(t.Context(), "one"))
			},
			"another spec": func(t *testing.T, p *Provider) {
				spec := engineSpec(harness, DefaultAccount)
				spec.Env, spec.Resources = map[string]string{"OTHER": "1"}, resources
				_, _, err := p.Create(t.Context(), "one", spec)
				require.NoError(t, err)
			},
		} {
			t.Run(harness+" "+name, func(t *testing.T) {
				t.Parallel()
				p, own, file := renewingOne(t, harness, 3*time.Second)
				gone, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
				defer cancel()
				p.Renewed(gone)
				require.Error(t, gone.Err(), "the renewal is under way")
				now := time.Now()
				end(t, p)
				assert.Less(t, time.Since(now), 10*time.Second, "it waits for no more than the renewal")
				left, err := os.ReadFile(file)
				require.NoError(t, err)
				own.mu.Lock()
				defer own.mu.Unlock()
				assert.Contains(t, string(left), `"`+own.renewal+`"`)
			})
		}
	}
}

// TestEngines_ALoginThatIsRefusedIsWaitedForByNoStop holds that the workspaces of an account end at once
// where its login is another's, though one that was stopped before still waits for its engine.
func TestEngines_ALoginThatIsRefusedIsWaitedForByNoStop(t *testing.T) {
	t.Parallel()
	p, _, _ := renewingOne(t, ClaudeHarness, 15*time.Second)
	_, err := p.Stop(t.Context(), "one", 0)
	require.NoError(t, err)
	now := time.Now()
	require.NoError(t, p.StopAccount(t.Context(), ClaudeHarness, DefaultAccount, 0))
	assert.Less(t, time.Since(now), 8*time.Second)
}
