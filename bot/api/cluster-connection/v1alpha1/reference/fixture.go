package reference

import (
	"encoding/json"
	"net/http"
)

// maxFixtureBytes bounds a fixture request; a declared object is its largest member.
const maxFixtureBytes = 1 << 20

// errNoCluster answers a fixture action naming no record this server holds.
var errNoCluster = refuse(http.StatusNotFound, codeNotFound, "no such cluster record")

// FixtureRequest is the body of every fixture action; each reads the members it names.
type FixtureRequest struct {
	Cluster GRN             `json:"cluster,omitempty"`
	KID     string          `json:"kid,omitempty"`
	Expired bool            `json:"expired,omitempty"`
	ID      string          `json:"id,omitempty"`
	Object  json.RawMessage `json:"object,omitempty"`
	// Traceparent is declare's stand-in for the traceparent of the request that wrote the declaration (DECL-18).
	Traceparent string `json:"traceparent,omitempty"`
	// Resource is declare's stand-in for the identifier a server draws for a resource whose declaration
	// identifier is an alias (DECL-19): the GRN's identifier, which is the declaration's where it is empty.
	Resource string `json:"resource,omitempty"`
	// TrustPolicy is trust-policy's setting, null to clear it.
	TrustPolicy json.RawMessage `json:"trustPolicy,omitempty"`
	// Place is place's setting.
	Place Place `json:"place,omitzero"`
	// Connection is connection's file, a ConnectionFile.
	Connection json.RawMessage `json:"connection,omitempty"`
}

// TrustPolicySet is the fixture's answer to trust-policy.
type TrustPolicySet struct {
	Cluster     GRN             `json:"cluster"`
	TrustPolicy json.RawMessage `json:"trustPolicy"`
}

// PlaceSet is the fixture's answer to place.
type PlaceSet struct {
	Cluster GRN   `json:"cluster"`
	Place   Place `json:"place"`
}

// ClusterChanged is the fixture's answer to revoke-keys, revoke-key and delete-cluster.
type ClusterChanged struct {
	Cluster GRN `json:"cluster"`
}

// Fixture serves the fixture subcommands of conformance.md §Suites, each as POST /<name>, over the
// same memory Handler serves. It authenticates nothing, so it is served only where the suite alone reaches it.
func (s *Server) Fixture() http.Handler {
	actions := map[string]func(FixtureRequest) (any, error){
		"mint-token": func(q FixtureRequest) (any, error) { return s.mintToken(q.Cluster, q.Expired) },
		"declare": func(q FixtureRequest) (any, error) {
			return s.declare(q.Cluster, q.ID, q.Resource, q.Traceparent, q.Object)
		},
		"tombstone": func(q FixtureRequest) (any, error) { return s.tombstone(q.ID) },
		"latest-report": func(q FixtureRequest) (any, error) {
			return s.latestReport(q.Cluster)
		},
		"revoke-keys":    func(q FixtureRequest) (any, error) { return s.revokeKeys(q.Cluster) },
		"revoke-key":     func(q FixtureRequest) (any, error) { return s.revokeKey(q.Cluster, keyID(q.KID)) },
		"delete-cluster": func(q FixtureRequest) (any, error) { return s.deleteCluster(q.Cluster) },
		"expire-cursors": func(q FixtureRequest) (any, error) { return s.expireCursors(q.Cluster) },
		"trust-policy":   func(q FixtureRequest) (any, error) { return s.setTrustPolicy(q.Cluster, q.TrustPolicy) },
		"place":          func(q FixtureRequest) (any, error) { return s.setPlace(q.Cluster, q.Place) },
		"usage":          func(q FixtureRequest) (any, error) { return s.usageOf(q.Cluster) },
		"connection":     func(q FixtureRequest) (any, error) { return s.keepConnection(q.Cluster, q.Connection) },
		"workload-identity": func(q FixtureRequest) (any, error) {
			return s.workloadIdentityOf(q.Cluster)
		},
	}
	mux := http.NewServeMux()
	for name, act := range actions {
		mux.Handle("POST /"+name, serve(s.cfg.Log, func(w http.ResponseWriter, r *http.Request) error {
			var q FixtureRequest
			if err := decodeBody(w, r, maxFixtureBytes, bodyTooLarge, &q); err != nil {
				return err
			}
			answer, err := act(q)
			if err != nil {
				return err
			}
			writeJSON(w, http.StatusOK, answer)
			return nil
		}))
	}
	return mux
}

// revokeKeys withdraws every key of a record (AUTH-2).
func (s *Server) revokeKeys(grn GRN) (ClusterChanged, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clusters[grn]
	if !ok {
		return ClusterChanged{}, errNoCluster
	}
	c.keys = map[keyID]*recordKey{}
	c.notify()
	return ClusterChanged{Cluster: grn}, nil
}

// revokeKey withdraws one key of a record (AUTH-2). The record still holds it, so ROT-4 refuses it as a
// successor again.
func (s *Server) revokeKey(grn GRN, kid keyID) (ClusterChanged, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clusters[grn]
	if !ok {
		return ClusterChanged{}, errNoCluster
	}
	if _, live := c.keys[kid]; !live {
		return ClusterChanged{}, refuse(http.StatusNotFound, codeNotFound, "no live key %s on the record", kid)
	}
	delete(c.keys, kid)
	c.notify()
	return ClusterChanged{Cluster: grn}, nil
}

// deleteCluster deletes a record (AUTH-2). Its declarations stay, so their identifiers are never placed again.
func (s *Server) deleteCluster(grn GRN) (ClusterChanged, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clusters[grn]
	if !ok {
		return ClusterChanged{}, errNoCluster
	}
	delete(s.clusters, grn)
	c.notify()
	return ClusterChanged{Cluster: grn}, nil
}

// setPlace keeps what the record and its organization are called, none where both are empty (DECL-20).
// Every declarations answer from then on carries it.
func (s *Server) setPlace(grn GRN, place Place) (PlaceSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clusters[grn]
	if !ok {
		return PlaceSet{}, errNoCluster
	}
	c.place = nil
	if place.Organization != "" || place.Cluster != "" || len(place.Bots) > 0 {
		c.place = &place
	}
	c.notify()
	return PlaceSet{Cluster: grn, Place: place}, nil
}

// setTrustPolicy keeps policy as the trusted signers the record's organization keeps, and a null or
// absent policy as none (DECL-17). Every declarations answer from then on carries it.
func (s *Server) setTrustPolicy(grn GRN, policy json.RawMessage) (TrustPolicySet, error) {
	if len(policy) > 0 && string(policy) != "null" {
		var spec map[string]json.RawMessage
		if err := json.Unmarshal(policy, &spec); err != nil {
			return TrustPolicySet{}, refuse(http.StatusBadRequest, codeInvalidRequest, "trustPolicy is not an object")
		}
	} else {
		policy = nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clusters[grn]
	if !ok {
		return TrustPolicySet{}, errNoCluster
	}
	c.trustPolicy = policy
	c.notify()
	answer := TrustPolicySet{Cluster: grn, TrustPolicy: policy}
	if answer.TrustPolicy == nil {
		answer.TrustPolicy = json.RawMessage("null")
	}
	return answer, nil
}
