package reference

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

// The delegation exchange, as garam answers it (garam-server ADR-0362): the record's token is the subject,
// an assertion the record's key signs for the bot is the actor, and the workload proof authenticates the
// cluster (WID-5). It is garam's machine API and not part of this interface.
const (
	tokenTypeJWT = "urn:ietf:params:oauth:token-type:jwt"
	// The client_assertion_type each kind of workload identity presents its proof under.
	assertionTypeKubernetes = "urn:garam:params:oauth:client-assertion-type:kubernetes-service-account"
	assertionTypeSPIFFE     = "urn:ietf:params:oauth:client-assertion-type:jwt-spiffe"
	// delegatedLifetime is the lifetime of the token, and maxProofLifetime WID-5's exp - iat at most.
	delegatedLifetime = 10 * time.Minute
	maxProofLifetime  = time.Hour
	// delegator is the person every bot of this server acts for.
	delegator = "grn:" + org + "/iam/user/delegator"
)

// workloadAlgorithms are the algorithms WID-5 takes a workload proof under.
var workloadAlgorithms = []jose.SignatureAlgorithm{
	jose.RS256, jose.RS384, jose.RS512, jose.PS256, jose.PS384, jose.PS512, jose.ES256, jose.ES384,
}

// delegatedClaims are the claims of a delegated token beside the registered ones.
type delegatedClaims struct {
	Actor        map[string]string `json:"act"`
	Confirmation map[string]string `json:"cnf"`
	Scope        string            `json:"scope"`
}

// exchangeDelegation answers a token of ten minutes for the bot the actor assertion names, bound to the key
// that assertion carries.
func (s *Server) exchangeDelegation(w http.ResponseWriter, form url.Values) {
	s.mu.Lock()
	defer s.mu.Unlock()
	refused := func(status int, code, description string) {
		writeJSON(w, status, oauthError{Error: code, Description: description})
	}
	audience, scope := form.Get("audience"), strings.TrimSpace(form.Get("scope"))
	switch {
	case form.Get("actor_token_type") != tokenTypeJWT || form.Get("requested_token_type") != tokenTypeJWT:
		refused(http.StatusBadRequest, "invalid_request", "actor_token_type and requested_token_type are "+tokenTypeJWT)
		return
	case audience == "":
		refused(http.StatusBadRequest, "invalid_target", "audience is required")
		return
	case scope == "":
		refused(http.StatusBadRequest, "invalid_scope", "scope is required")
		return
	}
	c, ok := s.holderOf(form.Get("subject_token"))
	if !ok {
		refused(http.StatusUnauthorized, "invalid_token", "the subject token is not accepted")
		return
	}
	if err := s.checkWorkloadProof(c, form.Get("client_assertion_type"), form.Get("client_assertion")); err != nil {
		refused(http.StatusUnauthorized, "invalid_client", err.Error())
		return
	}
	bot, bound, err := s.checkBotAssertion(c, form.Get("actor_token"))
	if err != nil {
		refused(http.StatusBadRequest, "invalid_grant", err.Error())
		return
	}
	token, err := s.delegate(bot, bound, audience, scope)
	if err != nil {
		s.cfg.Log.Error("delegation exchange failed", "trace_id", traceID(), "error", err)
		refused(http.StatusInternalServerError, "server_error", internalError)
		return
	}
	writeJSON(w, http.StatusOK, issuedToken{
		oauthToken:      oauthToken{AccessToken: token, TokenType: "DPoP", ExpiresIn: int64(delegatedLifetime.Seconds())},
		IssuedTokenType: tokenTypeJWT,
	})
}

// checkWorkloadProof holds proof, presented under kind, to WID-5 against the identity c holds. The caller
// holds s.mu.
func (s *Server) checkWorkloadProof(c *cluster, kind, proof string) error {
	id := c.workloadIdentity
	if id == nil {
		return errors.New("the record holds no workload identity")
	}
	want := map[string]string{
		connection.WorkloadKindKubernetes: assertionTypeKubernetes, connection.WorkloadKindSPIFFE: assertionTypeSPIFFE,
	}[id.Kind]
	if kind != want {
		return errors.New("client_assertion_type is not the record's identity's")
	}
	token, err := jwt.ParseSigned(proof, workloadAlgorithms)
	if err != nil {
		return errors.New("the workload proof is not a JWS of an accepted algorithm")
	}
	var set jose.JSONWebKeySet
	if err := json.Unmarshal(id.JWKS, &set); err != nil {
		return errors.New("the record's keys do not read")
	}
	keys := set.Key(token.Headers[0].KeyID)
	if len(keys) == 0 {
		return errors.New("the workload proof's kid names no key of the record's identity")
	}
	var claims jwt.Claims
	if err := token.Claims(keys[0].Key, &claims); err != nil {
		return errors.New("the workload proof's signature does not verify")
	}
	if claims.IssuedAt == nil || claims.Expiry == nil ||
		claims.Expiry.Time().Sub(claims.IssuedAt.Time()) > maxProofLifetime {
		return errors.New("the workload proof's iat or exp is missing, or they are over an hour apart")
	}
	expected := jwt.Expected{Subject: id.Subject, AnyAudience: jwt.Audience{s.tokenURL()}, Time: s.cfg.Now()}
	if id.Kind == connection.WorkloadKindKubernetes {
		expected.Issuer = id.Issuer
	}
	if err := claims.ValidateWithLeeway(expected, 0); err != nil {
		return errors.New("the workload proof's claims do not hold")
	}
	return nil
}

// checkBotAssertion proves compact is an assertion a live key of c signs for a bot placed on c, and answers
// the bot's GRN and the thumbprint of the key it carries. The caller holds s.mu.
func (s *Server) checkBotAssertion(c *cluster, compact string) (string, keyID, error) {
	unverified, err := jwt.ParseSigned(compact, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		return "", "", errors.New("the actor token is not a compact RS256 JWS")
	}
	var named jwt.Claims
	if err := unverified.UnsafeClaimsWithoutVerification(&named); err != nil || named.Subject == "" {
		return "", "", errors.New("the actor token names no bot")
	}
	live := c.liveKeys(s.cfg.Now())
	_, claims, err := verifyJWS(compact, expectedJWS{
		clientID: string(c.grn), subject: named.Subject, audience: s.tokenURL(), now: s.cfg.Now(),
		keyOf: func(id keyID) (*rsa.PublicKey, bool) {
			k, ok := live[id]
			if !ok {
				return nil, false
			}
			return k.public.key, true
		},
	})
	if err != nil {
		return "", "", errors.New("the actor token does not hold: " + err.Error())
	}
	if !s.places(c.grn, claims.Subject) {
		return "", "", errors.New("the actor is not a bot placed on this record")
	}
	var bound jose.JSONWebKey
	if err := json.Unmarshal(claims.Confirmation.JWK, &bound); err != nil {
		return "", "", errors.New("the actor token carries no cnf.jwk")
	}
	if key, ok := bound.Key.(*ecdsa.PublicKey); !ok || key.Curve != elliptic.P256() {
		return "", "", errors.New("the actor token's cnf.jwk is not a P-256 public key")
	}
	if s.replayed(s.tokenURL(), claims) {
		return "", "", errors.New("the actor token's jti was seen before")
	}
	id, err := thumbprint(bound.Key)
	return claims.Subject, id, err
}

// delegate signs the token, under a key made for it alone, since nothing here verifies one.
func (s *Server) delegate(bot string, bound keyID, audience, scope string) (string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), s.cfg.Random)
	if err != nil {
		return "", err
	}
	jti, err := s.secret()
	if err != nil {
		return "", err
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, nil)
	if err != nil {
		return "", err
	}
	now := s.cfg.Now()
	return jwt.Signed(signer).Claims(jwt.Claims{
		Issuer: s.cfg.BaseURL, Subject: delegator, Audience: jwt.Audience{audience}, ID: jti,
		IssuedAt: jwt.NewNumericDate(now), Expiry: jwt.NewNumericDate(now.Add(delegatedLifetime)),
	}).Claims(delegatedClaims{
		Actor: map[string]string{"sub": bot}, Confirmation: map[string]string{"jkt": string(bound)}, Scope: scope,
	}).Serialize()
}
