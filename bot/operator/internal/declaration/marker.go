package declaration

import (
	"fmt"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// Controller is the name of the controller binding garam's objects name in interface 1's
// bot.garam.sh/managed-by (OWN-1).
const Controller = "garam"

// AnnotationRecord is garam's own annotation, beside interface 1's marker, of the cluster record that
// applied a garam-owned object, grn:<org>/iam/<type>/<id>. Interface 1 does not name it, and only
// garam's connector reads it.
const AnnotationRecord = "garam.sh/cluster"

// AnnotationTraceparent is garam's own annotation of the W3C traceparent of the request that wrote the
// declaration an object was applied for (DECL-18). It is telemetry: the operator's reconcile of the object
// continues that trace, and nothing acts on its value. The connector writes it, and drops one a
// declaration carries.
const AnnotationTraceparent = "garam.sh/traceparent"

// tracerName is the name of the tracer the connector's spans come from.
const tracerName = "github.com/garamsh/garam/bot/operator/internal/declaration"

// traceparentHeader is the W3C trace-context header name, the key of a propagation carrier.
const traceparentHeader = "traceparent"

// Origin is where a garam-owned object comes from (DECL-11).
type Origin struct {
	// Cluster is the GRN of the cluster record that applied the object, grn:<org>/iam/<type>/<id>.
	Cluster string
	// ID is the declaration's identifier.
	ID string
	// Generation is the declaration's generation, from 1.
	Generation int64
}

// Marker is an object's parsed ownership marker: interface 1's, and for a garam-owned object, garam's
// record annotation.
type Marker struct {
	owner   string
	applied *Origin
}

// Owner answers the object's owner as a report names it: garam, cluster, or the name of another
// controller binding.
func (m Marker) Owner() string {
	return m.owner
}

// Garam answers where a garam-owned object comes from, and false for any other.
func (m Marker) Garam() (Origin, bool) {
	if m.applied == nil {
		return Origin{}, false
	}
	return *m.applied, true
}

// MarkerOf parses obj's marker. A marker malformed by interface 1's rules, or a garam-owned object
// whose record annotation or source does not read, answers an error wrapping botv1.ErrInvalidMarker.
func MarkerOf(obj metav1.Object) (Marker, error) {
	management, err := botv1.ManagementOf(obj)
	if err != nil {
		return Marker{}, err
	}
	source, controlled := management.Source()
	switch {
	case !controlled:
		return Marker{owner: botv1.ManagedByCluster}, nil
	case source.Controller != Controller:
		return Marker{owner: source.Controller}, nil
	}
	cluster := obj.GetAnnotations()[AnnotationRecord]
	org, ok := organization(cluster)
	if !ok {
		return Marker{}, fmt.Errorf("%w: %s is %q, not grn:<org>/iam/<type>/<id>", botv1.ErrInvalidMarker, AnnotationRecord, cluster)
	}
	rest, ok := strings.CutPrefix(source.Record, "grn:"+org+"/iam/")
	kind, id, found := strings.Cut(rest, "/")
	if !ok || !found || kind == "" || id == "" || strings.Contains(id, "/") {
		return Marker{}, fmt.Errorf("%w: %s is %q, not a record of %s's organization", botv1.ErrInvalidMarker, botv1.AnnotationSource, source.Record, cluster)
	}
	return Marker{owner: Controller, applied: &Origin{Cluster: cluster, ID: id, Generation: source.Generation}}, nil
}

// RecordKey is the key of the connector's trust ConfigMap under which it publishes the GRN of its cluster
// record, which the manager checks each Bot's marker against.
const RecordKey = "garam-cluster"

// OfRecord answers whether obj carries the whole marker of an object record applied (DECL-11).
func OfRecord(obj metav1.Object, record string) bool {
	marker, err := MarkerOf(obj)
	if err != nil {
		return false
	}
	applied, garamOwned := marker.Garam()
	return garamOwned && applied.Cluster == record
}

// Mark sets obj, an object of kind, garam-owned under a: interface 1's marker naming the binding garam
// and the object's record at garam, grn:<org>/iam/<kind, lower case>/<declaration id>, which for a Bot
// is the bot's GRN its messages are addressed to, and garam's record annotation.
func Mark(obj metav1.Object, kind string, a Origin) error {
	org, ok := organization(a.Cluster)
	if !ok {
		return fmt.Errorf("%w: the record %q is not grn:<org>/iam/<type>/<id>", botv1.ErrInvalidMarker, a.Cluster)
	}
	if a.ID == "" || strings.Contains(a.ID, "/") {
		return fmt.Errorf("%w: the declaration identifier %q is empty or holds a /", botv1.ErrInvalidMarker, a.ID)
	}
	record := "grn:" + org + "/iam/" + strings.ToLower(kind) + "/" + a.ID
	if err := botv1.MarkControlled(obj, botv1.Source{Controller: Controller, Record: record, Generation: a.Generation}); err != nil {
		return err
	}
	annotations := obj.GetAnnotations()
	annotations[AnnotationRecord] = a.Cluster
	obj.SetAnnotations(annotations)
	return nil
}

// organization answers the organization of a record's GRN, grn:<org>/iam/<type>/<id>, each part
// non-empty visible ASCII with no /.
func organization(record string) (string, bool) {
	rest, ok := strings.CutPrefix(record, "grn:")
	parts := strings.Split(rest, "/")
	if !ok || len(parts) != 4 || parts[1] != "iam" {
		return "", false
	}
	for _, part := range []string{parts[0], parts[2], parts[3]} {
		if part == "" || strings.ContainsFunc(part, func(r rune) bool { return r <= ' ' || r > '~' }) {
			return "", false
		}
	}
	return parts[0], true
}
