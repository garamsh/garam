package report

import (
	"cmp"
	"encoding/json"
	"slices"
	"time"

	"github.com/garamsh/garam-bot/api/daemon/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	ownerGaram = "garam"
	kindBot    = "Bot"
	// maxReport is the largest report garam takes (REP-6).
	maxReport = 4 << 20
	// maxMessage is the longest outcome message, in characters.
	maxMessage = 1024
	// reasonUnanswered is the STA-2 reason of a Bot whose daemon does
	// not answer.
	reasonUnanswered  = "NotReady"
	messageUnanswered = "garam-bot daemon does not answer"
)

// compose answers record's report of view.
func compose(record string, view View, declared Declared) Report {
	report := Report{
		Connector:    Connector{Mode: "apply", Namespaces: []string{view.Namespace}},
		Declarations: []Outcome{},
		Objects:      []ReportedObject{},
	}
	if declared.Record != record {
		declared = Declared{}
	}
	for _, outcome := range declared.Outcomes {
		if message := []rune(outcome.Message); len(message) > maxMessage {
			outcome.Message = string(message[:maxMessage])
		}
		report.Declarations = append(report.Declarations, outcome)
	}
	slices.SortFunc(report.Declarations, func(a, b Outcome) int {
		return cmp.Compare(a.ID, b.ID)
	})
	for _, object := range view.Objects {
		reported := ReportedObject{
			APIVersion: object.APIVersion, Kind: object.Kind,
			Namespace: object.Namespace, Name: object.Name, UID: object.UID,
			Generation: object.Generation, Status: object.Status,
		}
		switch {
		case object.Marker.Record == record:
			orphaned := slices.Contains(declared.Orphaned, object.Marker.ID)
			reported.Owner, reported.Cluster = ownerGaram, record
			reported.DeclarationID = object.Marker.ID
			reported.Orphaned = &orphaned
		case object.Marker == Marker{} && object.Binding == v1alpha1.OwnerCluster:
			reported.Owner, reported.Spec = v1alpha1.OwnerCluster, object.Spec
		default:
			// Another record's, or another controller's.
			continue
		}
		report.Objects = append(report.Objects, reported)
	}
	slices.SortFunc(report.Objects, func(a, b ReportedObject) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name))
	})
	return report
}

// encode answers report as sent, degraded where it is over 4 MiB.
func encode(report Report) ([]byte, error) {
	encoded, err := json.Marshal(report)
	if err == nil && len(encoded) > maxReport {
		report.ObjectsOmitted = len(report.Objects)
		report.Objects = []ReportedObject{}
		encoded, err = json.Marshal(report)
	}
	if err != nil {
		return nil, errorx.Wrap(err, "encode a report", errorx.KindInternal)
	}
	return encoded, nil
}

// unanswered answers view with each Bot not available since now.
func unanswered(view View, now time.Time) (View, error) {
	objects := slices.Clone(view.Objects)
	for i, object := range objects {
		if object.Kind != kindBot {
			continue
		}
		status := map[string]json.RawMessage{}
		var conditions []metav1.Condition
		if err := json.Unmarshal(object.Status, &status); err != nil {
			return View{}, errorx.Wrap(err, "read a status", errorx.KindInternal)
		}
		if held, ok := status["conditions"]; ok {
			if err := json.Unmarshal(held, &conditions); err != nil {
				return View{}, errorx.Wrap(err, "read conditions",
					errorx.KindInternal)
			}
		}
		at := slices.IndexFunc(conditions, func(c metav1.Condition) bool {
			return c.Type == v1alpha1.ConditionAvailable
		})
		if at < 0 {
			at = len(conditions)
			conditions = append(conditions, metav1.Condition{
				Type: v1alpha1.ConditionAvailable, ObservedGeneration: object.Generation})
		}
		if conditions[at].Status != metav1.ConditionFalse {
			conditions[at].LastTransitionTime = metav1.NewTime(now)
		}
		conditions[at].Status = metav1.ConditionFalse
		conditions[at].Reason = reasonUnanswered
		conditions[at].Message = messageUnanswered
		encoded, err := json.Marshal(conditions)
		if err == nil {
			status["conditions"] = encoded
			objects[i].Status, err = json.Marshal(status)
		}
		if err != nil {
			return View{}, errorx.Wrap(err, "write a status", errorx.KindInternal)
		}
	}
	view.Objects = objects
	return view, nil
}
