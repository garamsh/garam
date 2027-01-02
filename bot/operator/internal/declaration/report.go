package declaration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"time"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

const (
	reportsPath = "/cluster-connection/v1alpha1/clusters/self/reports"
	// reportEvery is REP-4's longest time between two reports.
	reportEvery = 5 * time.Minute
	// reportTimeout bounds one report's request.
	reportTimeout = 30 * time.Second
	// modeApply and modeReportOnly are a report's connector.mode.
	modeApply      = "apply"
	modeReportOnly = "reportOnly"
	// largestReport is REP-6's largest body garam need take.
	largestReport = 4 << 20
)

// errReportTooLarge is a report over largestReport even in REP-6's degraded form: garam answered 413, or
// the connector found it too large before sending it.
var errReportTooLarge = errors.New("the report is over 4 MiB")

// report and its members are Report of openapi.yaml (REP-1, REP-2).
type report struct {
	ObservedAt   time.Time        `json:"observedAt"`
	Connector    reportConnector  `json:"connector"`
	Declarations []reportOutcome  `json:"declarations"`
	Objects      []reportedObject `json:"objects"`
	// ObjectsOmitted is REP-6's degraded form: the own objects left out of a report that would be over 4 MiB.
	ObjectsOmitted int `json:"objectsOmitted,omitempty"`
	// Usage and UsageDropped are REP-14's: the egress gateway's events no accepted report carried, and
	// how many were dropped since the last one. The degraded form keeps them.
	Usage        []connection.UsageEvent `json:"usage,omitempty"`
	UsageDropped int                     `json:"usageDropped,omitempty"`
	// Routes is REP-15's: every route of the cluster, absent where the pass could not list them and
	// empty where the cluster has none. The degraded form keeps it.
	Routes []connection.Route `json:"routes,omitzero"`
	// Capabilities is REP-16's: the capabilities the cluster's RuntimeClass announces, absent where the
	// pass could not read them and empty where it announces none. The degraded form keeps it.
	Capabilities []string `json:"capabilities,omitzero"`
	// Engines is REP-18's: the engines the place runs, absent where it cannot tell.
	Engines []connection.Engine `json:"engines,omitzero"`
}

// Usage hands the reports the egress gateway's events the connector took (REP-14).
type Usage interface {
	// Pending answers the events no accepted report carried, oldest first and at most max, the number
	// dropped since the last accepted report, and the mark Taken takes back.
	Pending(max int) ([]connection.UsageEvent, int, UsageMark)
	// Taken forgets the events and the drops a report carried, once garam accepted it (204).
	Taken(mark UsageMark)
	// Changed is signalled when an event is taken or dropped: a change the client observed (REP-4).
	Changed() <-chan struct{}
}

// UsageMark names what one report carried of Usage: the events up to Through and Dropped drops.
type UsageMark struct {
	Through int64
	Dropped int
}

// pendingUsage is what the next report carries of Usage.
type pendingUsage struct {
	events  []connection.UsageEvent
	dropped int
	mark    UsageMark
}

func (p pendingUsage) any() bool { return len(p.events) > 0 || p.dropped > 0 }

type reportConnector struct {
	Version          string             `json:"version"`
	Mode             string             `json:"mode"`
	Namespaces       []string           `json:"namespaces"`
	ClaimedElsewhere []string           `json:"claimedElsewhere"`
	Definitions      *reportDefinitions `json:"definitions,omitempty"`
	// Hub is REP-17's.
	Hub bool `json:"hub,omitempty"`
	// TrustPolicyAccess and TrustPolicy are REP-13's.
	TrustPolicyAccess string                      `json:"trustPolicyAccess"`
	TrustPolicy       *connection.TrustPolicySpec `json:"trustPolicy,omitempty"`
}

// reportDefinitions is REP-12's connector.definitions.
type reportDefinitions struct {
	Release string `json:"release"`
}

type reportOutcome struct {
	ID         string  `json:"id"`
	Generation int64   `json:"generation"`
	Outcome    Outcome `json:"outcome"`
	Message    string  `json:"message,omitempty"`
}

type reportedObject struct {
	APIVersion    string         `json:"apiVersion"`
	Kind          string         `json:"kind"`
	Namespace     string         `json:"namespace"`
	Name          string         `json:"name"`
	UID           string         `json:"uid"`
	Owner         string         `json:"owner"`
	Generation    int64          `json:"generation"`
	Cluster       string         `json:"cluster,omitempty"`
	DeclarationID string         `json:"declarationId,omitempty"`
	Orphaned      *bool          `json:"orphaned,omitempty"`
	Spec          map[string]any `json:"spec,omitempty"`
	Status        map[string]any `json:"status"`
}

// reports sends the last pass's whole view within moments of each pass that found it changed, and at
// least every 5 minutes (REP-1, REP-4). A report garam did not take is sent again no sooner than T-6
// allows. A pass that ends before then is held until then, and the latest view is the one sent.
func (s *service) reports(ctx context.Context) error {
	var sent *Status
	due := s.cfg.Now().Add(reportEvery)
	var notBefore time.Time
	wait := firstBackoff
	held := false
	var usageChanged <-chan struct{}
	if s.cfg.Usage != nil {
		usageChanged = s.cfg.Usage.Changed()
	}
	for {
		next := due
		if held {
			next = notBefore
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.passDone:
			held = true
			if s.cfg.Now().Before(notBefore) {
				continue
			}
		case <-usageChanged:
			held = true
			if s.cfg.Now().Before(notBefore) {
				continue
			}
		case <-s.cfg.After(max(next.Sub(s.cfg.Now()), 0)):
		}
		now := s.cfg.Now()
		if !now.Before(due) {
			sent = nil
		}
		status, ok := s.Status()
		usage := s.pendingUsage()
		if !ok || (sent != nil && sameView(*sent, status) && !usage.any()) {
			held = false
			continue
		}
		err := s.send(ctx, status, usage)
		// T-6's waits run from the answer, not from the send.
		answered := s.cfg.Now()
		var refused *unanswered
		switch {
		case err == nil, errors.Is(err, errReportTooLarge):
			if err == nil && usage.any() {
				// REP-14: an event a report garam accepted carried is not sent again.
				s.cfg.Usage.Taken(usage.mark)
			}
			if err != nil {
				// REP-6: reported, and declarations go on being applied. The next change is reported again.
				s.cfg.Log.Error("the report is too large for garam; it is sent again when the view changes",
					"error", err, "objects", len(status.Objects))
			}
			sent, due, notBefore, wait, held = &status, now.Add(reportEvery), time.Time{}, firstBackoff, false
			continue
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.As(err, &refused) && refused.status == http.StatusTooManyRequests:
			notBefore = answered.Add(refused.retryAfter)
		default:
			s.notTaken(err, wait)
			notBefore = answered.Add(wait)
			wait = min(2*wait, lastBackoff)
		}
		held = true
	}
}

// notTaken logs a report garam did not take: at Error where the answer says the report itself is wrong,
// since sending it again cannot help, and at Warn where garam or the network may yet take it.
func (s *service) notTaken(err error, wait time.Duration) {
	var refused *unanswered
	if errors.As(err, &refused) && refused.status >= 400 && refused.status < 500 {
		s.cfg.Log.Error("garam refused the report; sending it again", "error", err, "wait", wait)
		return
	}
	s.cfg.Log.Warn("the report was not taken; sending it again", "error", err, "wait", wait)
}

// sameView is whether two passes found the same view, whenever each observed it.
func sameView(a, b Status) bool {
	a.ObservedAt, b.ObservedAt = time.Time{}, time.Time{}
	return reflect.DeepEqual(a, b)
}

// pendingUsage is what the next report carries of the egress gateway's events, none without Usage.
func (s *service) pendingUsage() pendingUsage {
	if s.cfg.Usage == nil {
		return pendingUsage{}
	}
	events, dropped, mark := s.cfg.Usage.Pending(connection.MaxUsagePerReport)
	return pendingUsage{events: events, dropped: dropped, mark: mark}
}

// send posts status, with usage, as one report.
func (s *service) send(ctx context.Context, status Status, usage pendingUsage) error {
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()
	full := s.reportOf(status)
	full.Usage, full.UsageDropped = usage.events, usage.dropped
	body, err := json.Marshal(full)
	if err != nil {
		return fmt.Errorf("encode the report: %w", err)
	}
	if len(body) > largestReport {
		// REP-6: the degraded form keeps the outcomes and names how many objects it leaves out.
		degraded := full
		degraded.Objects, degraded.ObjectsOmitted = []reportedObject{}, len(status.Objects)
		if body, err = json.Marshal(degraded); err != nil {
			return fmt.Errorf("encode the degraded report: %w", err)
		}
		s.cfg.Log.Warn("the report is over 4 MiB; sending its degraded form", "objects", len(status.Objects))
	}
	if len(body) > largestReport {
		return fmt.Errorf("%w: %d bytes encoded, not sent", errReportTooLarge, len(body))
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.BaseURL+reportsPath, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build the report request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := s.cfg.HTTP.Do(request)
	if err != nil {
		return &unanswered{err: err}
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusNoContent:
		return nil
	case http.StatusRequestEntityTooLarge:
		return fmt.Errorf("%w: garam answered 413", errReportTooLarge)
	case http.StatusTooManyRequests:
		return &unanswered{status: response.StatusCode, retryAfter: retryAfter(response.Header.Get("Retry-After"))}
	}
	return &unanswered{status: response.StatusCode}
}

// reportOf is status as a report carries it.
func (s *service) reportOf(status Status) report {
	mode := modeApply
	if status.ReportOnly {
		mode = modeReportOnly
	}
	out := report{
		ObservedAt: status.ObservedAt.UTC(),
		Connector: reportConnector{Version: s.cfg.Version, Mode: mode, Namespaces: nonNil(status.Namespaces),
			ClaimedElsewhere: nonNil(status.ClaimedElsewhere), Hub: s.cfg.ServesHub},
		Declarations: make([]reportOutcome, 0, len(status.Declarations)),
		Objects:      make([]reportedObject, 0, len(status.Objects)),
	}
	out.Connector.TrustPolicyAccess, out.Connector.TrustPolicy = status.TrustPolicyAccess, status.TrustPolicy
	out.Routes = status.Routes
	out.Capabilities = status.Capabilities
	out.Engines = status.Engines
	if status.DefinitionsRelease != "" {
		out.Connector.Definitions = &reportDefinitions{Release: status.DefinitionsRelease}
	}
	for _, r := range status.Declarations {
		out.Declarations = append(out.Declarations, reportOutcome(r))
	}
	for _, o := range status.Objects {
		reported := reportedObject{APIVersion: APIVersion, Kind: o.Ref.Kind, Namespace: o.Ref.Namespace,
			Name: o.Ref.Name, UID: o.UID, Owner: o.Owner, Generation: o.Generation, Spec: o.Spec, Status: o.Status}
		if reported.Status == nil {
			reported.Status = map[string]any{}
		}
		if o.Owner == Controller {
			orphaned := o.Orphaned
			reported.Cluster, reported.DeclarationID, reported.Orphaned = s.cfg.Record, o.DeclarationID, &orphaned
		}
		out.Objects = append(out.Objects, reported)
	}
	return out
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
