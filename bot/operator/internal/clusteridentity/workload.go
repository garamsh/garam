package clusteridentity

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	// workloadType is the typ header of WID-2's authorization.
	workloadType = "workload-identity+jwt"
	// workloadPeriod is how often the identity is read again, so a key the issuer or the trust domain
	// replaced reaches garam (WID-3).
	workloadPeriod = 5 * time.Minute
	// workloadRetry bounds the wait after a sync that did not take place: it doubles from firstBackoff.
	workloadRetry = 5 * time.Minute
)

// WorkloadIdentity is what the connector's workload proves itself by at garam's bot-token exchange
// (cluster-connection WID-1).
type WorkloadIdentity struct {
	Kind    string          `json:"kind"`
	Issuer  string          `json:"issuer"`
	Subject string          `json:"subject"`
	JWKS    json.RawMessage `json:"jwks"`
}

// workloadClaims are WID-2's claims: the registered ones and the identity.
type workloadClaims struct {
	jwt.Claims
	WorkloadIdentity WorkloadIdentity `json:"workloadIdentity"`
}

// signWorkload signs WID-2's authorization by key for client, carrying id.
func (s *service) signWorkload(key *rsa.PrivateKey, client string, id WorkloadIdentity) (string, error) {
	kid, err := thumbprint(key)
	if err != nil {
		return "", err
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: kid}},
		(&jose.SignerOptions{}).WithType(jose.ContentType(workloadType)),
	)
	if err != nil {
		return "", fmt.Errorf("prepare a workload identity signer: %w", err)
	}
	nonce := make([]byte, jtiBytes)
	if _, err := io.ReadFull(s.cfg.Random, nonce); err != nil {
		return "", fmt.Errorf("draw a jti: %w", err)
	}
	issued := s.cfg.Now().Truncate(time.Second)
	return jwt.Signed(signer).Claims(workloadClaims{
		Issuer:           client,
		Subject:          client,
		Audience:         jwt.Audience{s.cfg.BaseURL + workloadPath},
		IssuedAt:         jwt.NewNumericDate(issued),
		Expiry:           jwt.NewNumericDate(issued.Add(signedLifetime)),
		ID:               base64.RawURLEncoding.EncodeToString(nonce),
		WorkloadIdentity: id,
	}).Serialize()
}

// WorkloadStatus is how the last attempt to bring garam's workload identity to the cluster's own ended:
// nil where garam holds the identity the cluster reads now, or no workload is configured.
func (c *connection) WorkloadStatus() error {
	c.workloadMu.Lock()
	defer c.workloadMu.Unlock()
	return c.workloadErr
}

// SyncWorkload sends the identity at start and whenever it is read to differ from the one garam answered,
// until ctx ends. A sync that fails is logged with its reason, held as WorkloadStatus, and sent again
// after a doubling wait (T-6). A refusal other than 429 is retried at the slowest wait, as an
// administrator may correct the cause.
func (c *connection) SyncWorkload(ctx context.Context) error {
	read := c.s.cfg.Workload
	if read == nil {
		return nil
	}
	var sent []byte
	wait := firstBackoff
	for {
		id, err := read(ctx)
		if err == nil {
			var encoded []byte
			if encoded, err = json.Marshal(id); err == nil && !bytes.Equal(encoded, sent) {
				if err = c.putWorkload(ctx, id); err == nil {
					sent = encoded
				}
			}
		}
		c.setWorkloadErr(err)
		next := workloadPeriod
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			c.s.cfg.Log.Error("the cluster's workload identity is not at garam; sending it again", "error", err, "wait", wait)
			next, wait = wait, min(2*wait, workloadRetry)
		} else {
			wait = firstBackoff
		}
		if err := c.s.cfg.Sleep(ctx, next); err != nil {
			return err
		}
	}
}

func (c *connection) setWorkloadErr(err error) {
	c.workloadMu.Lock()
	c.workloadErr = err
	c.workloadMu.Unlock()
}

// putWorkload is WID-2's request, once.
func (c *connection) putWorkload(ctx context.Context, id WorkloadIdentity) error {
	state, _ := c.current()
	authorization, err := c.s.signWorkload(state.Key, state.Record.ClientID, id)
	if err != nil {
		return err
	}
	got := c.s.send(ctx, c.Client(), http.MethodPut, workloadPath, map[string]string{"authorization": authorization})
	if got.outcome == accepted {
		c.s.cfg.Log.Info("the cluster's workload identity is at garam", "kind", id.Kind, "issuer", id.Issuer, "subject", id.Subject)
		return nil
	}
	if got.status == 0 {
		return errors.New("garam did not answer the workload identity")
	}
	return fmt.Errorf("garam answered the workload identity with status %d", got.status)
}
