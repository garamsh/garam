// Package report sends garam the whole view of the place, interface 4's
// report (REP-1): the daemon's objects, each declaration's outcome and
// the ids left orphaned. A daemon that stops answering is reported with
// the objects last read, each Bot's Available condition False.
//
// The daemon's activity has no member in the report and is not sent.
package report

import (
	"context"
	"encoding/json"
	"time"

	"github.com/garamsh/garam/connector/internal/identity"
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
}

// Outcome is one declaration's result at a generation.
type Outcome struct {
	ID         string `json:"id"`
	Generation int64  `json:"generation"`
	Outcome    string `json:"outcome"`
	Message    string `json:"message,omitempty"`
	// Reason is why a refused outcome was refused (DECL-12, release
	// 0.7.0).
	Reason string `json:"reason,omitempty"`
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

// Object is one object of a declared kind, as the daemon holds it.
type Object struct {
	APIVersion, Kind, Namespace, Name, UID string
	Generation                             int64
	// Binding is the owner the daemon holds the object for.
	Binding string
	// Marker is the garam declaration the object names, zero where it
	// names none.
	Marker       Marker
	Spec, Status json.RawMessage
}

// Marker is the record and declaration a garam-owned object names.
type Marker struct {
	Record, ID string
}

// View is the daemon's state at one cursor.
type View struct {
	Namespace string
	Objects   []Object
	Cursor    string
}

// Declared is what carrying the declarations out has come to.
type Declared struct {
	// Record is the record the outcomes were received for.
	Record   string
	Outcomes []Outcome
	// Orphaned is every id no full set named (DECL-13).
	Orphaned []string
}

// Declarations answers Declared. It is safe for concurrent use.
type Declarations interface {
	Declared() Declared
}

// Daemon is the place's garam-bot daemon.
type Daemon interface {
	View(ctx context.Context) (View, error)
	// Await returns when something changed after cursor, or wait
	// passed.
	Await(ctx context.Context, cursor string, wait time.Duration) error
}

// Garam takes reports. Its errors are identity's.
type Garam interface {
	Report(ctx context.Context, bearer string, report []byte) error
}

// Identity is the record reports are sent as. identity.Service is one.
type Identity interface {
	Registration() (identity.Record, uint64, bool)
	Token(ctx context.Context) (string, error)
	Invalidate(token string)
}
