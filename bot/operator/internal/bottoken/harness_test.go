package bottoken_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
)

const (
	connectorHost = "garam-connector.garam.svc"
	record        = "grn:acme/iam/cluster/c-1"
	issuer        = "https://kubernetes.default.svc"
	garamAudience = "https://garam.example/api"
	watched       = "game-team"
	otherTeam     = "other-team"
	mira          = "mira"
	// The members and codes of interface 6's refusals.
	errorKey     = "error"
	useNonce     = "use_dpop_nonce"
	invalidProof = "invalid_dpop_proof"
	unavailable  = "temporarily_unavailable"
)

// apiServer stands in for the API server's ServiceAccount issuer: it signs credentials with its key.
type apiServer struct {
	key *rsa.PrivateKey
}

func newAPIServer(t *testing.T) *apiServer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	return &apiServer{key: key}
}

func (a *apiServer) Keys(context.Context) (bottoken.Issuer, error) {
	public := jose.JSONWebKey{Key: &a.key.PublicKey, KeyID: "sa-key", Algorithm: string(jose.RS256), Use: "sig"}
	return bottoken.Issuer{URL: issuer, Keys: jose.JSONWebKeySet{Keys: []jose.JSONWebKey{public}}}, nil
}

// credential is how a credential is signed and what it claims.
type credential struct {
	key     *rsa.PrivateKey
	issuer  string
	subject string
	// audience is the credential's aud, several separated by commas.
	audience string
	// issuedAt defaults to now, and expiry to 10 minutes after issuedAt.
	issuedAt time.Time
	expiry   time.Time
	// bound is the kubernetes.io claim, and unbound leaves it out.
	bound   *kubernetesIO
	unbound bool
}

// kubernetesIO is a projected ServiceAccount token's kubernetes.io claim.
type kubernetesIO struct {
	Namespace      string `json:"namespace"`
	Pod            *named `json:"pod,omitempty"`
	Secret         *named `json:"secret,omitempty"`
	ServiceAccount named  `json:"serviceaccount"`
}

type named struct {
	Name string `json:"name"`
	UID  string `json:"uid"`
}

// workloadPod is the name of the one Pod of Bot name's StatefulSet, and podUID its UID.
func workloadPod(name string) string { return name + "-0" }
func podUID(name string) string      { return "pod-uid-" + name }

// credentialFor is the projected ServiceAccount token of the ServiceAccount namespace/name, bound to
// the Pod of the Bot of that name.
func (a *apiServer) credentialFor(t *testing.T, namespace, name string) string {
	t.Helper()
	return a.sign(t, credential{subject: "system:serviceaccount:" + namespace + ":" + name})
}

func (a *apiServer) sign(t *testing.T, c credential) string {
	t.Helper()
	if c.key == nil {
		c.key = a.key
	}
	if c.issuer == "" {
		c.issuer = issuer
	}
	if c.audience == "" {
		c.audience = bottoken.DefaultAudience
	}
	if c.issuedAt.IsZero() {
		c.issuedAt = time.Now()
	}
	if c.expiry.IsZero() {
		c.expiry = c.issuedAt.Add(10 * time.Minute)
	}
	if c.bound == nil && !c.unbound {
		parts := strings.Split(c.subject, ":")
		namespace, name := parts[len(parts)-2], parts[len(parts)-1]
		c.bound = &kubernetesIO{Namespace: namespace, Pod: &named{Name: workloadPod(name), UID: podUID(name)},
			ServiceAccount: named{Name: name, UID: "sa-uid-" + name}}
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: c.key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "sa-key"))
	require.NoError(t, err)
	private := map[string]any{}
	if c.bound != nil {
		private["kubernetes.io"] = c.bound
	}
	raw, err := jwt.Signed(signer).Claims(jwt.Claims{
		Issuer: c.issuer, Subject: c.subject, Audience: jwt.Audience(strings.Split(c.audience, ",")),
		IssuedAt: jwt.NewNumericDate(c.issuedAt), NotBefore: jwt.NewNumericDate(c.issuedAt),
		Expiry: jwt.NewNumericDate(c.expiry), ID: rand.Text(),
	}).Claims(private).Serialize()
	require.NoError(t, err)
	return raw
}

// bots stands in for the declarations the connector holds and the Bots it applied from them.
type bots struct {
	mu      sync.Mutex
	applied map[bottoken.Bot]bottoken.Applied
}

func (b *bots) Applied(bot bottoken.Bot) (bottoken.Applied, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	applied, ok := b.applied[bot]
	return applied, ok
}

func (b *bots) set(bot bottoken.Bot, applied bottoken.Applied, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ok {
		b.applied[bot] = applied
	} else {
		delete(b.applied, bot)
	}
}

// pods stands in for the API server's Pods.
type pods struct {
	mu   sync.Mutex
	held map[[2]string]bottoken.Pod
}

func (p *pods) Pod(_ context.Context, namespace, name string) (bottoken.Pod, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pod, ok := p.held[[2]string{namespace, name}]
	return pod, ok, nil
}

func (p *pods) set(namespace, name string, pod bottoken.Pod, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ok {
		p.held[[2]string{namespace, name}] = pod
	} else {
		delete(p.held, [2]string{namespace, name})
	}
}

// botUID is the UID of the object the connector made for Bot name.
func botUID(name string) string { return "bot-uid-" + name }

// place makes namespace/name a Bot the connector applied from declaration id, run by its Pod.
func (s *server) place(namespace, name, id string) {
	s.bots.set(bottoken.Bot{Namespace: namespace, Name: name},
		bottoken.Applied{DeclarationID: id, UID: botUID(name)}, true)
	s.pods.set(namespace, workloadPod(name),
		bottoken.Pod{UID: podUID(name), ServiceAccount: name, BotUID: botUID(name)}, true)
}

// placeGRN is place for a Bot garam drew grn for, apart from the declaration's id.
func (s *server) placeGRN(namespace, name, id, grn string) {
	s.place(namespace, name, id)
	s.bots.set(bottoken.Bot{Namespace: namespace, Name: name},
		bottoken.Applied{DeclarationID: id, UID: botUID(name), GRN: grn}, true)
}

// trust stands in for the trust ConfigMap: every bundle published, in order.
type trust struct {
	mu      sync.Mutex
	bundles [][]byte
	// failing is how many publishes from now fail, and failed how many have.
	failing int
	failed  int
}

func (s *trust) Publish(_ context.Context, bundle []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failing > 0 {
		s.failing--
		s.failed++
		return errors.New("the ConfigMap is not writable")
	}
	s.bundles = append(s.bundles, bytes.Clone(bundle))
	return nil
}

func (s *trust) fail(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failing = n
}

func (s *trust) failures() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failed
}

func (s *trust) published() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][]byte(nil), s.bundles...)
}

// exchange is one delegation exchange the stand-in mint was asked for.
type exchange struct {
	bot, run string
	jkt      string
	audience string
	scope    []string
}

// mint stands in for the delegation exchange with garam (machinetoken.Delegation): it binds each token to
// the key it is asked for, and answers fail in place of a token where fail is set.
type mint struct {
	mu        sync.Mutex
	exchanges []exchange
	// bound is each token answered, with the RFC 7638 thumbprint of the key it is bound to.
	bound map[string]string
	fail  error
	delay time.Duration
}

func newMint() *mint { return &mint{bound: map[string]string{}} }

func (m *mint) Exchange(_ context.Context, bot, run string, jwk any, jkt, audience string,
	scope []string) (machinetoken.Delegated, error) {
	m.mu.Lock()
	m.exchanges = append(m.exchanges, exchange{bot: bot, run: run, jkt: jkt, audience: audience, scope: scope})
	failure, delay := m.fail, m.delay
	m.mu.Unlock()
	time.Sleep(delay)
	if failure != nil {
		return machinetoken.Delegated{}, failure
	}
	if key, ok := jwk.(*jose.JSONWebKey); !ok || thumbprint(key) != jkt {
		return machinetoken.Delegated{}, errors.New("the stand-in is asked for a key that is not the thumbprint's")
	}
	token := "garam_dt_" + rand.Text()
	m.mu.Lock()
	m.bound[token] = jkt
	m.mu.Unlock()
	return machinetoken.Delegated{AccessToken: token, TokenType: "DPoP", ExpiresIn: 10 * time.Minute,
		Owner: "grn:acme/iam/user/u-1"}, nil
}

func (m *mint) read() []exchange {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]exchange(nil), m.exchanges...)
}

func (m *mint) boundTo(token string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bound[token]
}

// set makes the exchange fail with failure, and wait delay first.
func (m *mint) set(failure error, delay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fail, m.delay = failure, delay
}

func thumbprint(key *jose.JSONWebKey) string {
	sum, err := key.Thumbprint(crypto.SHA256)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(sum)
}

// process stands in for a bot's process: it holds its key and signs proofs with it.
type process struct {
	key *ecdsa.PrivateKey
}

func newProcess(t *testing.T) process {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	return process{key: key}
}

func (p process) thumbprint() string {
	return thumbprint(&jose.JSONWebKey{Key: &p.key.PublicKey})
}

// proof is a DPoP proof for htu, carrying nonce where it is not empty.
func (p process) proof(t *testing.T, htu, nonce string) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: p.key}, (&jose.SignerOptions{
		EmbedJWK: true,
	}).WithType("dpop+jwt"))
	require.NoError(t, err)
	claims := map[string]any{"htm": "POST", "htu": htu, "iat": time.Now().Unix(), "jti": rand.Text()}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	raw, err := jwt.Signed(signer).Claims(claims).Serialize()
	require.NoError(t, err)
	return raw
}

// server is a Service serving on a port of its own, and what it was built over.
type server struct {
	url    string
	addr   string
	trust  *trust
	mint   *mint
	api    *apiServer
	bots   *bots
	pods   *pods
	logs   *lockedWriter
	client *http.Client
}

// options change the Config a test's server is built from.
type options func(*bottoken.Config)

func start(t *testing.T, change ...options) *server {
	t.Helper()
	s := &server{trust: &trust{}, mint: newMint(), api: newAPIServer(t), logs: &lockedWriter{},
		bots: &bots{applied: map[bottoken.Bot]bottoken.Applied{}}, pods: &pods{held: map[[2]string]bottoken.Pod{}},
	}
	s.place(watched, mira, "decl-mira")
	s.launch(t, change...)
	return s
}

// restart starts the connector again over what the first one read and wrote: the same API server, Pods,
// Bots and garam, a new process whose pins are empty and whose certificate is made anew. It answers the
// new server; s is left running, as a connector stopped is unreachable anyway.
func (s *server) restart(t *testing.T, change ...options) *server {
	t.Helper()
	again := &server{trust: &trust{}, mint: s.mint, api: s.api, logs: &lockedWriter{}, bots: s.bots, pods: s.pods}
	again.launch(t, change...)
	return again
}

// launch serves s's stores under cfg, which change adjusts, and points s at the listener.
func (s *server) launch(t *testing.T, change ...options) {
	t.Helper()
	cfg := bottoken.Config{
		Record:        record,
		Namespaces:    []string{watched, otherTeam},
		Keys:          s.api,
		Bots:          s.bots,
		Pods:          s.pods,
		Trust:         s.trust,
		Delegation:    s.mint,
		GaramAudience: garamAudience,
		DNSNames:      []string{connectorHost},
		Log:           slog.New(slog.NewJSONHandler(s.logs, nil)),
	}
	for _, c := range change {
		c(&cfg)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- bottoken.NewService(cfg).Serve(ctx, listener) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})
	require.Eventually(t, func() bool { return len(s.trust.published()) > 0 }, 5*time.Second, 10*time.Millisecond)
	// A process reaches the connector by a name its certificate holds, which the test dials at the listener.
	s.addr = listener.Addr().String()
	_, port, err := net.SplitHostPort(s.addr)
	require.NoError(t, err)
	s.url = "https://" + net.JoinHostPort(connectorHost, port) + bottoken.Path
	s.client = s.trusting(t, s.trust.published()[0])
}

// trusting is a client trusting bundle alone, as a bot's process trusts what the place publishes (T-1).
func (s *server) trusting(t *testing.T, bundle []byte) *http.Client {
	t.Helper()
	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM(bundle))
	return &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: connectorHost, MinVersion: tls.VersionTLS13},
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			_, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
		},
	}}
}

// answer is what one call answered.
type answer struct {
	status     int
	nonce      string
	retryAfter string
	body       map[string]any
}

func (a answer) code() any { return a.body[errorKey] }

// call makes the one call with credential and, where proof is not empty, proof.
func (s *server) call(t *testing.T, credential, proof string, botHeader ...string) answer {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, s.url, nil)
	require.NoError(t, err)
	if credential != "" {
		request.Header.Set("Authorization", "Bearer "+credential)
	}
	if proof != "" {
		request.Header.Set("DPoP", proof)
	}
	for _, name := range botHeader {
		request.Header.Add("Garam-Bot", name)
	}
	response, err := s.client.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	read, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	body := map[string]any{}
	require.NoError(t, json.Unmarshal(read, &body), string(read))
	return answer{status: response.StatusCode, nonce: response.Header.Get("DPoP-Nonce"),
		retryAfter: response.Header.Get("Retry-After"), body: body}
}

// callProofs is call with each of proofs as a DPoP header of its own.
func (s *server) callProofs(t *testing.T, credential string, proofs ...string) answer {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, s.url, nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer "+credential)
	for _, proof := range proofs {
		request.Header.Add("DPoP", proof)
	}
	response, err := s.client.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	read, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	body := map[string]any{}
	require.NoError(t, json.Unmarshal(read, &body), string(read))
	return answer{status: response.StatusCode, nonce: response.Header.Get("DPoP-Nonce"), body: body}
}

// forged is a proof of p's key for htu and nonce whose header and claims change edits before they are
// signed ES256: a proof that is well formed in all but what edit breaks.
func (p process) forged(t *testing.T, htu, nonce string, edit func(header, claims map[string]any)) string {
	t.Helper()
	public := jose.JSONWebKey{Key: &p.key.PublicKey}
	encoded, err := public.MarshalJSON()
	require.NoError(t, err)
	var jwk map[string]any
	require.NoError(t, json.Unmarshal(encoded, &jwk))
	header := map[string]any{"alg": "ES256", "typ": "dpop+jwt", "jwk": jwk}
	claims := map[string]any{"htm": "POST", "htu": htu, "iat": time.Now().Unix(), "jti": rand.Text(), "nonce": nonce}
	edit(header, claims)
	part := func(v any) string {
		raw, err := json.Marshal(v)
		require.NoError(t, err)
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	signing := part(header) + "." + part(claims)
	digest := sha256.Sum256([]byte(signing))
	r, sigS, err := ecdsa.Sign(rand.Reader, p.key, digest[:])
	require.NoError(t, err)
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	sigS.FillBytes(signature[32:])
	return signing + "." + base64.RawURLEncoding.EncodeToString(signature)
}

// nonce asks the server for the nonce to sign with.
func (s *server) nonce(t *testing.T) string {
	t.Helper()
	asked := s.call(t, s.api.credentialFor(t, watched, mira), "")
	require.NotEmpty(t, asked.nonce)
	return asked.nonce
}

// obtain is the calls a process makes for a token: one for the nonce and htu, then one with its proof.
func (s *server) obtain(t *testing.T, credential string, p process) answer {
	t.Helper()
	asked := s.call(t, credential, "")
	if asked.code() != useNonce {
		return asked
	}
	htu, _ := asked.body["htu"].(string)
	return s.call(t, credential, p.proof(t, htu, asked.nonce))
}

// lockedWriter is the server's log, which a test reads while the server writes it.
type lockedWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedWriter) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// certificates stands in for the Secret the serving certificate is kept in.
type certificates struct {
	mu   sync.Mutex
	kept *tls.Certificate
	// loadErr and saveErr are what the next calls answer, while set.
	loadErr, saveErr error
	saved            int
}

func (c *certificates) Load(context.Context) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.kept, c.loadErr
}

func (c *certificates) Save(_ context.Context, cert *tls.Certificate) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.saveErr != nil {
		return c.saveErr
	}
	c.kept = cert
	c.saved++
	return nil
}

func (c *certificates) current() *tls.Certificate {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.kept
}

func (c *certificates) saves() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.saved
}

// keeping is the option that keeps the server's certificate in kept.
func keeping(kept *certificates) options {
	return func(c *bottoken.Config) { c.Certificates = kept }
}
