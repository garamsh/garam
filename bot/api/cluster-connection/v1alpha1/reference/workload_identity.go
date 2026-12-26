package reference

import (
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

// maxWorkloadIdentityBytes bounds a workload identity request; eight 4096-bit keys are well under it.
const maxWorkloadIdentityBytes = 64 << 10

// workloadIdentityRequest is WorkloadIdentityRequest of openapi.yaml.
type workloadIdentityRequest struct {
	Authorization string `json:"authorization"`
}

// WorkloadIdentityAnswer is WID-3's answer, and the fixture's workload-identity answer with Cluster set.
type WorkloadIdentityAnswer struct {
	Cluster          GRN                          `json:"cluster,omitempty"`
	WorkloadIdentity *connection.WorkloadIdentity `json:"workloadIdentity"`
}

// registeredWorkloadIdentity reads REG-9's member: none where raw is absent or null, and a refusal where it
// does not read as WID-1.
func registeredWorkloadIdentity(raw json.RawMessage) (*connection.WorkloadIdentity, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var id connection.WorkloadIdentity
	if json.Unmarshal(raw, &id) != nil || connection.CheckWorkloadIdentity(id) != nil {
		return nil, refuse(http.StatusBadRequest, codeInvalidRequest, "%s", connection.ErrWorkloadIdentity)
	}
	return &id, nil
}

// setWorkloadIdentity replaces the record's workload identity with the one authorization carries, signed by
// a live key of the record (WID-2, WID-3).
func (s *Server) setWorkloadIdentity(w http.ResponseWriter, r *http.Request) error {
	if err := s.authenticateFirst(r); err != nil {
		return err
	}
	var req workloadIdentityRequest
	if err := decodeBody(w, r, maxWorkloadIdentityBytes, bodyTooLarge, &req); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.authenticate(r)
	if err != nil {
		return err
	}
	if len(req.Authorization) > connection.MaxWorkloadIdentityAuthorization {
		return refuse(http.StatusBadRequest, codeInvalidRequest, "authorization is over 16 KiB")
	}
	live := c.liveKeys(s.cfg.Now())
	audience := s.cfg.BaseURL + connection.WorkloadIdentityPath
	_, claims, err := verifyJWS(req.Authorization, expectedJWS{
		typ: connection.WorkloadIdentityType, clientID: string(c.grn), audience: audience, now: s.cfg.Now(),
		keyOf: func(id keyID) (*rsa.PublicKey, bool) {
			k, ok := live[id]
			if !ok {
				return nil, false
			}
			return k.public.key, true
		},
	})
	if err != nil {
		return refuse(http.StatusBadRequest, codeInvalidProof, "authorization: %v", err)
	}
	if s.replayed(audience, claims) {
		return refuse(http.StatusBadRequest, codeInvalidProof, "authorization: %v", errors.New("jti was seen before"))
	}
	if claims.WorkloadIdentity == nil || connection.CheckWorkloadIdentity(*claims.WorkloadIdentity) != nil {
		return refuse(http.StatusBadRequest, codeInvalidRequest, "%s", connection.ErrWorkloadIdentity)
	}
	c.workloadIdentity = claims.WorkloadIdentity
	writeJSON(w, http.StatusOK, WorkloadIdentityAnswer{WorkloadIdentity: c.workloadIdentity})
	return nil
}

// workloadIdentityOf is the fixture's workload-identity: the identity the record holds, null for none.
func (s *Server) workloadIdentityOf(grn GRN) (WorkloadIdentityAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clusters[grn]
	if !ok {
		return WorkloadIdentityAnswer{}, errNoCluster
	}
	return WorkloadIdentityAnswer{Cluster: grn, WorkloadIdentity: c.workloadIdentity}, nil
}
