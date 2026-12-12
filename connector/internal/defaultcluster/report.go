package defaultcluster

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/report"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	// maxMessage bounds a reported message (REP-1).
	maxMessage = 1024
	// modeReportOnly is the mode of a connector that carries nothing
	// out and watches no namespace.
	modeReportOnly = "reportOnly"
)

// compose encodes an instance's report: the outcome of each declaration
// received, and no object, since the connector watches no namespace. A
// zero at stamps no time, which is how two reports are compared.
func compose(version string, at time.Time,
	outcomes map[string]declaration.Outcome) ([]byte, error) {
	out := report.Report{
		ObservedAt: at,
		Connector: report.Connector{Version: version, Mode: modeReportOnly,
			Namespaces:      []string{},
			ContactInterval: int(contactInterval / time.Second)},
		Declarations: []report.Outcome{},
		Objects:      []report.ReportedObject{},
	}
	for _, id := range slices.SortedFunc(maps.Keys(outcomes), cmp.Compare) {
		outcome := outcomes[id]
		message := []rune(outcome.Message)
		if len(message) > maxMessage {
			message = message[:maxMessage]
		}
		out.Declarations = append(out.Declarations, report.Outcome{ID: id,
			Generation: outcome.Generation, Outcome: string(outcome.Result),
			Message: string(message)})
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, errorx.Wrap(err, "encode a report", errorx.KindInternal)
	}
	return encoded, nil
}
