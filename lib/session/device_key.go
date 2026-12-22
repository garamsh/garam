package session

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/garamsh/garam/lib/errorx"
)

// deviceNameMax is the longest device_name the issuer takes.
const deviceNameMax = 100

// nonceHeader is the header the issuer carries its DPoP nonce in
// (RFC 9449 §8).
const nonceHeader = "DPoP-Nonce"

// newDeviceKey makes the P-256 key a native client's session is bound
// to and answers it as PKCS #8, the form an Entry keeps.
func newDeviceKey() (*ecdsa.PrivateKey, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, errorx.Wrap(err, "device key")
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, errorx.Wrap(err, "device key")
	}
	return key, der, nil
}

// parseDeviceKey reads the key an Entry keeps.
func parseDeviceKey(der []byte) (*ecdsa.PrivateKey, error) {
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, errorx.Wrap(err, "device key", errorx.KindFailedPrecondition)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errorx.New(errorx.KindFailedPrecondition, "the device key is not a P-256 key")
	}
	return key, nil
}

// proof is the DPoP proof (RFC 9449 §4) of key for a POST to target,
// naming nonce where the issuer gave one. The proof carries the public
// key as its jwk, a jti no other proof shares, and the time it was made.
func proof(key *ecdsa.PrivateKey, target string, nonce string, now time.Time) (string, error) {
	htu, err := normalizeURL(target)
	if err != nil {
		return "", err
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key},
		(&jose.SignerOptions{}).WithType("dpop+jwt").WithHeader("jwk", jose.JSONWebKey{Key: &key.PublicKey}))
	if err != nil {
		return "", errorx.Wrap(err, "dpop proof")
	}
	id, err := randomToken()
	if err != nil {
		return "", err
	}
	claims := map[string]any{"jti": id, "htm": http.MethodPost, "htu": htu, "iat": now.Unix()}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	signed, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		return "", errorx.Wrap(err, "dpop proof")
	}
	return signed, nil
}

// normalizeURL is target as an htu names it (RFC 9449 §4.2): scheme and
// host in lower case, the scheme's default port dropped, and no query
// or fragment.
func normalizeURL(target string) (string, error) {
	u, err := url.Parse(target)
	if err != nil || u.Host == "" {
		return "", errorx.New(errorx.KindInvalidArgument, "dpop proof: the token endpoint is not an absolute URL")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		port = ""
	}
	u.Host = host
	if port != "" {
		u.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	}
	u.User, u.RawQuery, u.Fragment, u.ForceQuery = nil, "", "", false
	return u.String(), nil
}

// nonces remembers the nonce the issuer last gave, which the next
// proof names so the request is not refused for lacking one.
type nonces struct {
	mu   sync.Mutex
	last string
}

func (n *nonces) get() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.last
}

func (n *nonces) set(nonce string) {
	if nonce == "" {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.last = nonce
}

// post sends form to target proved by key, as postMade does, for a
// form that holds nothing that lapses.
func (s *Session) post(ctx context.Context, target string, form url.Values, key *ecdsa.PrivateKey) (*http.Response, error) {
	return s.postMade(ctx, target, func() (url.Values, error) { return form, nil }, key)
}

// postMade sends the form made answers to target proved by key, asking
// for it anew at each send, so that what it holds is as young as the
// proof. It sends it once more, with a proof made anew, where the issuer answers use_dpop_nonce and names
// a nonce, and once more where it answers invalid_dpop_proof: a proof
// that left late, as across the PC's sleep, is outside the issuer's
// window, and the issuer spends nothing for a proof it refuses.
func (s *Session) postMade(
	ctx context.Context, target string, made func() (url.Values, error), key *ecdsa.PrivateKey,
) (*http.Response, error) {
	nonced, reproved := false, false
	for {
		form, err := made()
		if err != nil {
			return nil, err
		}
		signed, err := proof(key, target, s.nonces.get(), s.Now())
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(form.Encode()))
		if err != nil {
			return nil, errorx.Wrap(err, "token request")
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("DPoP", signed)
		resp, err := s.HTTP.Do(req)
		if err != nil {
			return nil, errorx.Wrap(err, "token request", errorx.KindUnavailable)
		}
		given := resp.Header.Get(nonceHeader)
		s.nonces.set(given)
		switch refused := refusalOf(resp); {
		case refused == useNonce && given != "" && !nonced:
			nonced = true
		case refused == invalidProof && !reproved:
			reproved = true
		default:
			return resp, nil
		}
		_ = resp.Body.Close()
	}
}

// deviceName is what the session opened at the issuer is named, the
// host the app runs on cut to what the issuer takes; empty where the
// host names itself nothing.
func (s *Session) deviceName() string {
	name := s.Device
	if name == "" {
		name, _ = os.Hostname()
	}
	name = strings.TrimSpace(name)
	if len(name) > deviceNameMax {
		name = strings.ToValidUTF8(name[:deviceNameMax], "")
	}
	return name
}

// deviceKeyOf reads the key e's session is bound to. An entry holding
// none is a session of before keys, which the issuer no longer accepts,
// so the person signs in again.
func (s *Session) deviceKeyOf(e *Entry) (*ecdsa.PrivateKey, error) {
	if len(e.DeviceKey) == 0 {
		return nil, s.notSignedIn()
	}
	return parseDeviceKey(e.DeviceKey)
}

// The issuer's refusals of a proof (RFC 9449 §5 and §8).
const (
	useNonce     = "use_dpop_nonce"
	invalidProof = "invalid_dpop_proof"
)

// refusalOf is the OAuth error resp refuses with, empty for any other
// answer, leaving its body to be read again.
func refusalOf(resp *http.Response) string {
	if resp.StatusCode != http.StatusBadRequest {
		return ""
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil {
		return ""
	}
	var refusal struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &refusal) != nil {
		return ""
	}
	return refusal.Error
}
