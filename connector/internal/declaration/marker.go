package declaration

import (
	"strings"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// Controller is the name of the controller binding garam's objects
// name in interface 1's bot.garam.sh/managed-by (OWN-1).
const Controller = "garam"

// AnnotationRecord is garam's own annotation, beside interface 1's
// marker, of the cluster record that applied a garam-owned object.
// Interface 1 does not name it.
const AnnotationRecord = "garam.sh/cluster"

// sourceOf answers the source of an object of kind applied under
// marker: its record at garam, grn:<org>/iam/<kind, lower case>/<id>,
// in the organization of the cluster record, which for a Bot is the
// bot's GRN its messages are addressed to.
func sourceOf(kind string, marker Marker) (string, error) {
	record, err := grn.Parse(marker.Record)
	if err != nil {
		return "", errorx.Wrap(ErrInvalidObject, "the cluster record is not a GRN")
	}
	if kind == "" || marker.ID == "" || strings.Contains(marker.ID, "/") {
		return "", errorx.Wrap(ErrInvalidObject,
			"the object has no kind, or the declaration identifier is empty or holds a /")
	}
	return "grn:" + record.Organization + "/iam/" + strings.ToLower(kind) + "/" + marker.ID, nil
}

// OriginOf answers the cluster record and the declaration identifier a
// garam-owned object was applied under, read from its labels and
// annotations: interface 1's marker naming garam's binding, its source
// a record of the cluster record's organization, and garam's record
// annotation. Any other object answers false.
func OriginOf(labels, annotations map[string]string) (record, id string, ok bool) {
	if labels[declared.LabelManagedBy] != Controller {
		return "", "", false
	}
	record = annotations[AnnotationRecord]
	parsed, err := grn.Parse(record)
	if err != nil {
		return "", "", false
	}
	rest, found := strings.CutPrefix(annotations[declared.AnnotationSource],
		"grn:"+parsed.Organization+"/iam/")
	_, id, typed := strings.Cut(rest, "/")
	if !found || !typed || id == "" || strings.Contains(id, "/") {
		return "", "", false
	}
	return record, id, true
}
