package bottoken_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/bottoken"
	"github.com/garamsh/garam/connector/internal/bottoken/httpserver"
	"github.com/garamsh/garam/connector/internal/bottoken/oauth"
	"github.com/garamsh/garam/connector/internal/identity"
)

const (
	record = "grn:acme/iam/cluster/pc-1"
	issuer = "urn:garam-bot:place:test"
	nonce  = "nonce-1"
)

// garam is a stand-in for garam's token endpoint: it asks for a nonce,
// verifies a proof's signature and binds the token to its key.
type garam struct {
	server *httptest.Server

	mu sync.Mutex
	// answer, where set, answers every exchange instead.
	answer func(w http.ResponseWriter)
	// refuseActors is how many exchanges are answered 401 first.
	refuseActors int
	exchanges    []string // the actor token of each
	subjects     []string
	proofs       []string
	// bound maps an issued token to the thumbprint it is bound to.
	bound map[string]string
}

func newGaram(t *testing.T) *garam {
	t.Helper()
	g := &garam{bound: map[string]string{}}
	g.server = httptest.NewTLSServer(http.HandlerFunc(g.token))
	t.Cleanup(g.server.Close)
	return g
}

func (g *garam) url() string { return g.server.URL + "/oauth/token" }

func (g *garam) root() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE",
		Bytes: g.server.Certificate().Raw})
}

func refusal(status int, code string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
	}
}

func (g *garam) token(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.exchanges = append(g.exchanges, r.PostFormValue("actor_token"))
	g.subjects = append(g.subjects, r.PostFormValue("subject_token"))
	g.proofs = append(g.proofs, r.Header.Get("DPoP"))
	w.Header().Set("DPoP-Nonce", nonce)
	if g.refuseActors > 0 {
		g.refuseActors--
		refusal(http.StatusUnauthorized, "invalid_token")(w)
		return
	}
	if g.answer != nil {
		g.answer(w)
		return
	}
	jkt, carried, ok := verifyProof(r.Header.Get("DPoP"))
	switch {
	case !ok:
		refusal(http.StatusBadRequest, "invalid_dpop_proof")(w)
		return
	case carried != nonce:
		refusal(http.StatusBadRequest, "use_dpop_nonce")(w)
		return
	}
	issued := "access-" + rand.Text()
	g.bound[issued] = jkt
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": issued,
		"token_type": "DPoP", "expires_in": 300})
}

func verifyProof(proof string) (jkt, carried string, ok bool) {
	parsed, err := jwt.ParseSigned(proof,
		[]jose.SignatureAlgorithm{jose.ES256})
	if err != nil || parsed.Headers[0].JSONWebKey == nil {
		return "", "", false
	}
	key := parsed.Headers[0].JSONWebKey
	var claims struct {
		Nonce string `json:"nonce"`
	}
	if parsed.Claims(key.Key, &claims) != nil {
		return "", "", false
	}
	sum, err := key.Thumbprint(crypto.SHA256)
	if err != nil {
		return "", "", false
	}
	return base64.RawURLEncoding.EncodeToString(sum), claims.Nonce, true
}

// place stands in for the daemon, and issues credentials as it does.
type place struct {
	key *ecdsa.PrivateKey

	mu      sync.Mutex
	holders map[string]bottoken.Holder
	// owners maps namespace/name to the Bot's owner.
	owners map[string]string
	// replaced names the Bots made again since they were applied.
	replaced map[string]bool
	// assigned maps a host instance to the names assigned to it.
	assigned map[string]map[string]bool
}

func newPlace(t *testing.T) *place {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	return &place{key: key, holders: map[string]bottoken.Holder{},
		owners: map[string]string{}, replaced: map[string]bool{},
		assigned: map[string]map[string]bool{}}
}

func (p *place) Keys(context.Context) (string, jose.JSONWebKeySet, error) {
	return issuer, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{
		Key: &p.key.PublicKey, KeyID: "k1"}}}, nil
}

func (p *place) Holder(_ context.Context,
	instance string) (bottoken.Holder, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	holder, ok := p.holders[instance]
	return holder, ok, nil
}

func (p *place) Runs(_ context.Context,
	instance, namespace, name, stamp string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	assigned, host := p.assigned[instance]
	if host && !assigned[name] {
		return false, nil
	}
	key := namespace + "/" + name
	return p.owners[key] == "garam" && !p.replaced[key] &&
		stamp == "s-"+key, nil
}

// Applied answers as the connector's declarations do: it applied every
// Bot that garam owns.
func (p *place) Applied(namespace, name string) (string, string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := namespace + "/" + name
	return "d-" + namespace + "-" + name, "s-" + key,
		p.owners[key] == "garam"
}

func (p *place) replace(namespace, name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.replaced[namespace+"/"+name] = true
}

func (p *place) bot(namespace, name, owner string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.owners[namespace+"/"+name] = owner
}

// host gives the host instance its namespace and Bots.
func (p *place) host(instance, namespace string, names ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.holders[instance] = bottoken.Holder{Namespace: namespace}
	p.assigned[instance] = map[string]bool{}
	for _, name := range names {
		p.assigned[instance][name] = true
	}
}

// single makes an instance of one bot's own process.
func (p *place) single(namespace, name string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	instance := "bot-" + namespace + "-" + name
	p.holders[instance] = bottoken.Holder{Namespace: namespace, Bot: name}
	return instance
}

// issued says what a credential departs from the ordinary in.
type issued struct {
	audiences []string
	issuedAt  time.Time
	lifetime  time.Duration
}

func (p *place) credential(instance string, as issued) (string, error) {
	if len(as.audiences) == 0 {
		as.audiences = []string{bottoken.Audience}
	}
	if as.issuedAt.IsZero() {
		as.issuedAt = time.Now()
	}
	if as.lifetime == 0 {
		as.lifetime = time.Hour
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.ES256, Key: p.key},
		(&jose.SignerOptions{}).WithHeader("kid", "k1"))
	if err != nil {
		return "", err
	}
	return jwt.Signed(signer).Claims(jwt.Claims{Issuer: issuer,
		Subject: instance, Audience: as.audiences, ID: rand.Text(),
		IssuedAt: jwt.NewNumericDate(as.issuedAt),
		Expiry:   jwt.NewNumericDate(as.issuedAt.Add(as.lifetime)),
	}).Serialize()
}

// connector is the connector's own identity.
type connector struct {
	garam *garam

	mu          sync.Mutex
	generation  int
	invalidated []string
	err         error
}

func (c *connector) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = err
}

func (c *connector) Token(context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return "actor-" + strconv.Itoa(c.generation), c.err
}

func (c *connector) Invalidate(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	c.invalidated = append(c.invalidated, token)
}

func (c *connector) Registration() (identity.Record, uint64, bool) {
	return identity.Record{GRN: record, TokenURL: c.garam.url()}, 1, true
}

// server is the connector's bot token server over TLS on loopback.
type server struct {
	url   string
	trust string
	http  *http.Client
	garam *garam
	place *place
	own   *connector
	log   *syncBuffer
}

type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newServer(t *testing.T) *server {
	t.Helper()
	s := &server{garam: newGaram(t), place: newPlace(t), log: &syncBuffer{}}
	s.own = &connector{garam: s.garam}
	client, err := oauth.New(s.garam.root())
	require.NoError(t, err)
	certificates, err := httpserver.NewCertificates(
		net.IPv4(127, 0, 0, 1), time.Now)
	require.NoError(t, err)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	log := slog.New(slog.NewTextHandler(s.log, nil))
	handler := httpserver.NewHandler(bottoken.NewService(bottoken.Config{
		Place: s.place, Bots: s.place, Identity: s.own, Garam: client}), log)
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() {
		served <- httpserver.Serve(ctx, listener, handler, certificates, log)
	}()
	t.Cleanup(func() {
		cancel()
		assert.ErrorIs(t, <-served, context.Canceled)
	})
	s.url, s.trust = "https://"+listener.Addr().String(), certificates.Trust()
	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM([]byte(s.trust)))
	s.http = &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots,
			MinVersion: tls.VersionTLS13}}}
	return s
}
