// Package report holds interface 4's report (REP-1) as a connector
// sends it: the place's objects, each declaration's outcome and the ids
// left orphaned.
package report

import (
	"context"
	"encoding/json"
	"time"
)

// Report is interface 4's report, as it is sent.
type Report struct {
	ObservedAt   time.Time        `json:"observedAt"`
	Connector    Connector        `json:"connector"`
	Declarations []Outcome        `json:"declarations"`
	Objects      []ReportedObject `json:"objects"`
	// ObjectsOmitted counts what the degraded form leaves out (REP-6).
	ObjectsOmitted int `json:"objectsOmitted,omitempty"`
}

// Connector is what a report says of its sender.
type Connector struct {
	Version    string   `json:"version"`
	Mode       string   `json:"mode"`
	Namespaces []string `json:"namespaces"`
	// ContactInterval is in seconds (REP-11).
	ContactInterval int `json:"contactInterval"`
	// Definitions is the cluster's definitions of interface 1, nil
	// where they could not be read (REP-12).
	Definitions *Definitions `json:"definitions,omitempty"`
}

// Definitions is a report's connector.definitions (REP-12).
type Definitions struct {
	Release string `json:"release"`
}

// Outcome is one declaration's result at a generation.
type Outcome struct {
	ID         string `json:"id"`
	Generation int64  `json:"generation"`
	Outcome    string `json:"outcome"`
	Message    string `json:"message,omitempty"`
}

// ReportedObject is one own object of the report (REP-2).
type ReportedObject struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace"`
	Name       string `json:"name"`
	UID        string `json:"uid"`
	Owner      string `json:"owner"`
	Generation int64  `json:"generation"`
	// Cluster, DeclarationID and Orphaned are a garam-owned object's,
	// Spec a cluster-owned one's.
	Cluster       string          `json:"cluster,omitempty"`
	DeclarationID string          `json:"declarationId,omitempty"`
	Orphaned      *bool           `json:"orphaned,omitempty"`
	Spec          json.RawMessage `json:"spec,omitempty"`
	Status        json.RawMessage `json:"status"`
}

// Garam takes reports. Its errors are identity's.
type Garam interface {
	Report(ctx context.Context, bearer string, report []byte) error
}
