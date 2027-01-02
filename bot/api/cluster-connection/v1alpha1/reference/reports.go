package reference

import (
	"cmp"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"time"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

// maxReportBytes is REP-6's bound.
const maxReportBytes = 4 << 20

// REP-11's bounds on connector.contactInterval, in seconds.
const (
	minContactInterval = 30
	maxContactInterval = 300
)

// release is REP-12's form of connector.definitions.release: <major>.<minor>.<patch> of whole numbers.
var release = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Report is Report of openapi.yaml, as this server keeps it.
type Report struct {
	ObservedAt   time.Time            `json:"observedAt"`
	Connector    ReportConnector      `json:"connector"`
	Declarations []DeclarationOutcome `json:"declarations"`
	Objects      []ReportedObject     `json:"objects"`
	// ObjectsOmitted is REP-6's degraded form: how many own objects a report over 4 MiB leaves out.
	ObjectsOmitted *int `json:"objectsOmitted,omitempty"`
	// Usage is REP-14's egress gateway events, which this server keeps apart, once each by source and id,
	// and not with the report.
	Usage []connection.UsageEvent `json:"usage,omitempty"`
	// UsageDropped is the events the client dropped since the last report accepted (REP-14).
	UsageDropped *int `json:"usageDropped,omitempty"`
	// Routes is REP-15's routes of the cluster, kept with the report: nil where the client sent none,
	// empty where its cluster has none.
	Routes []connection.Route `json:"routes,omitzero"`
	// Capabilities is REP-16's capabilities the cluster announced, kept with the report: nil where the client
	// sent none, empty where its cluster announced none.
	Capabilities []string `json:"capabilities,omitzero"`
	// Engines is REP-18's engines of the client's place, kept with the
	// report: nil where the client could not tell.
	Engines []connection.Engine `json:"engines,omitzero"`
}

// ReportConnector is a report's connector member.
type ReportConnector struct {
	Version          string   `json:"version"`
	Mode             string   `json:"mode"`
	Namespaces       []string `json:"namespaces"`
	ClaimedElsewhere []string `json:"claimedElsewhere,omitempty"`
	ContactInterval  *int     `json:"contactInterval,omitempty"`
	// Hub is true where the client serves hub to every Bot it applied (REP-17).
	Hub bool `json:"hub,omitempty"`
	// Definitions is the cluster's definitions of interface 1 (REP-12), nil where the client could not read them.
	Definitions *Definitions `json:"definitions,omitempty"`
	// TrustPolicyAccess is the client's right on its cluster's TrustPolicy (REP-13), empty where it sent none.
	TrustPolicyAccess string `json:"trustPolicyAccess,omitempty"`
	// TrustPolicy is the spec of the cluster's TrustPolicy as the client read it (REP-13), kept as display data.
	TrustPolicy json.RawMessage `json:"trustPolicy,omitempty"`
}

// Definitions is a report's connector.definitions (REP-12).
type Definitions struct {
	Release string `json:"release"`
}

// DeclarationOutcome is DeclarationOutcome of openapi.yaml.
type DeclarationOutcome struct {
	ID         string `json:"id"`
	Generation int64  `json:"generation"`
	Outcome    string `json:"outcome"`
	Message    string `json:"message,omitempty"`
}

// ReportedObject is ReportedObject of openapi.yaml. spec and status are display data (REP-9), kept as
// they came and never read.
type ReportedObject struct {
	APIVersion    string          `json:"apiVersion"`
	Kind          string          `json:"kind"`
	Namespace     string          `json:"namespace"`
	Name          string          `json:"name"`
	UID           string          `json:"uid"`
	Owner         string          `json:"owner"`
	Generation    int64           `json:"generation"`
	Cluster       GRN             `json:"cluster,omitempty"`
	DeclarationID string          `json:"declarationId,omitempty"`
	Orphaned      *bool           `json:"orphaned,omitempty"`
	Spec          json.RawMessage `json:"spec,omitempty"`
	Status        json.RawMessage `json:"status"`
}

var (
	modes    = []string{"apply", "reportOnly"}
	outcomes = []string{"applied", "conflict", "invalid", "namespaceNotWatched", "refused"}
	owners   = []string{"garam", "cluster"}
)

func (s *Server) report(w http.ResponseWriter, r *http.Request) error {
	tooLarge := refuse(http.StatusRequestEntityTooLarge, codeReportTooLarge, "the report is over 4 MiB")
	if err := s.authenticateFirst(r); err != nil {
		return err
	}
	var report Report
	if err := decodeBody(w, r, maxReportBytes, tooLarge, &report); err != nil {
		return err
	}
	if err := checkReport(report); err != nil {
		return err
	}
	usage, err := connection.CheckUsage(report.Usage)
	if err != nil {
		return refuse(http.StatusBadRequest, codeInvalidRequest, "%v", err)
	}
	if err := connection.CheckRoutes(report.Routes); err != nil {
		return refuse(http.StatusBadRequest, codeInvalidRequest, "%v", err)
	}
	if err := connection.CheckCapabilities(report.Capabilities); err != nil {
		return refuse(http.StatusBadRequest, codeInvalidRequest, "%v", err)
	}
	if err := connection.CheckEngines(report.Engines); err != nil {
		return refuse(http.StatusBadRequest, codeInvalidRequest, "%v", err)
	}
	report.Usage = nil

	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.authenticate(r)
	if err != nil {
		return err
	}
	// REP-5: the last report accepted is kept, whatever its observedAt.
	kept := s.placedOn(c.grn, report)
	c.report = &kept
	s.keepUsage(c, usage)
	s.resendTombstones(c, kept)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// checkReport refuses a report missing a required member, or carrying an object of a kind that is not
// declared, a Secret and a ConfigMap among them (REP-7).
func checkReport(report Report) error {
	invalid := func(format string, args ...any) error {
		return refuse(http.StatusBadRequest, codeInvalidRequest, format, args...)
	}
	switch {
	case report.ObservedAt.IsZero():
		return invalid("observedAt is missing")
	case report.Connector.Version == "" || !slices.Contains(modes, report.Connector.Mode):
		return invalid("connector.version or connector.mode is missing or unknown")
	case report.Connector.ContactInterval != nil &&
		(*report.Connector.ContactInterval < minContactInterval || *report.Connector.ContactInterval > maxContactInterval):
		return invalid("REP-11: connector.contactInterval is not from %d to %d seconds", minContactInterval, maxContactInterval)
	case report.Connector.Definitions != nil && !release.MatchString(report.Connector.Definitions.Release):
		return invalid("REP-12: connector.definitions.release is not a release <major>.<minor>.<patch>")
	case !slices.Contains([]string{"", "none", "read", "write"}, report.Connector.TrustPolicyAccess):
		return invalid("REP-13: connector.trustPolicyAccess is not none, read or write")
	case len(report.Connector.TrustPolicy) > 0 &&
		(report.Connector.TrustPolicyAccess == "" || report.Connector.TrustPolicyAccess == "none"):
		return invalid("REP-13: connector.trustPolicy is sent with no access to read it")
	case report.UsageDropped != nil && *report.UsageDropped < 1:
		return invalid("REP-14: usageDropped is 1 or more")
	case report.ObjectsOmitted != nil && (*report.ObjectsOmitted < 1 || len(report.Objects) > 0):
		return invalid("REP-6: objectsOmitted is 1 or more, and a report that carries it carries no object")
	case report.Connector.Namespaces == nil || report.Declarations == nil || report.Objects == nil:
		return invalid("connector.namespaces, declarations or objects is missing")
	}
	for _, o := range report.Declarations {
		if o.ID == "" || o.Generation < 1 || !slices.Contains(outcomes, o.Outcome) {
			return invalid("declaration outcome %q is incomplete or unknown", o.ID)
		}
	}
	for _, o := range report.Objects {
		if o.APIVersion != declaredAPIVersion || !slices.Contains(declaredKinds, o.Kind) {
			return invalid("REP-7: an object of %s %s is not of a declared kind", o.APIVersion, o.Kind)
		}
		if !slices.Contains(owners, o.Owner) || o.Generation < 1 || o.Status == nil {
			return invalid("object %s/%s lacks owner, generation or status", o.Namespace, o.Name)
		}
	}
	return nil
}

// placedOn is report without the outcomes and objects that name a declaration not placed on grn (REP-8).
// The caller holds s.mu.
func (s *Server) placedOn(grn GRN, report Report) Report {
	placed := func(id string) bool {
		d, ok := s.declarations[id]
		return ok && d.cluster == grn
	}
	report.Declarations = slices.DeleteFunc(report.Declarations, func(o DeclarationOutcome) bool {
		return !placed(o.ID)
	})
	report.Objects = slices.DeleteFunc(report.Objects, func(o ReportedObject) bool {
		if o.Owner != "garam" {
			return o.DeclarationID != "" && !placed(o.DeclarationID)
		}
		return !placed(o.DeclarationID) || (o.Cluster != "" && o.Cluster != grn)
	})
	return report
}

// resendTombstones writes a delete again for each declaration the report names on an orphaned garam-owned
// object and that was deleted, once per identifier (DECL-16). A live declaration's orphan is left as it
// is: nothing was asked to delete it. The report is already without any identifier not placed on c.
// The caller holds s.mu.
func (s *Server) resendTombstones(c *cluster, report Report) {
	sent := map[string]bool{}
	for _, o := range report.Objects {
		if o.Owner != "garam" || o.Orphaned == nil || !*o.Orphaned || sent[o.DeclarationID] {
			continue
		}
		d := s.declarations[o.DeclarationID]
		if d == nil || !d.tombstoned {
			continue
		}
		sent[d.id] = true
		d.generation++
		c.write(d, opDelete)
	}
}

// LatestReport is the fixture's latest-report answer.
type LatestReport struct {
	Cluster       GRN        `json:"cluster"`
	LastContactAt *time.Time `json:"lastContactAt"`
	Report        *Report    `json:"report"`
}

func (s *Server) latestReport(grn GRN) (LatestReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clusters[grn]
	if !ok {
		return LatestReport{}, errNoCluster
	}
	answer := LatestReport{Cluster: grn, Report: c.report}
	if !c.lastContactAt.IsZero() {
		contact := c.lastContactAt
		answer.LastContactAt = &contact
	}
	return answer, nil
}

// usageKey is what REP-14 keeps an event once by.
type usageKey struct {
	source, id string
}

// keepUsage keeps each event of a Bot declaration placed on c once by its source and id, and ignores
// the rest (REP-14, REP-8). The caller holds s.mu.
func (s *Server) keepUsage(c *cluster, usage []connection.UsageEvent) {
	for _, e := range usage {
		d, ok := s.declarations[e.Data.DeclarationID]
		if !ok || d.cluster != c.grn || !isBot(d.object) {
			continue
		}
		key := usageKey{e.Source, e.ID}
		if _, kept := c.usage[key]; kept {
			continue
		}
		if c.usage == nil {
			c.usage = map[usageKey]connection.UsageEvent{}
		}
		c.usage[key] = e
	}
}

func isBot(object json.RawMessage) bool {
	var o struct {
		Kind string `json:"kind"`
	}
	return json.Unmarshal(object, &o) == nil && o.Kind == "Bot"
}

// UsageTotal is one line of the fixture's usage answer: what the events kept for one Bot, route and
// model sum to.
type UsageTotal struct {
	DeclarationID string `json:"declarationId"`
	Route         string `json:"route"`
	Model         string `json:"model"`
	Requests      int64  `json:"requests"`
	InputTokens   int64  `json:"inputTokens"`
	OutputTokens  int64  `json:"outputTokens"`
	Refused       int64  `json:"refused"`
	Limits        int64  `json:"limits"`
}

// UsageAnswer is the fixture's usage answer.
type UsageAnswer struct {
	Cluster GRN          `json:"cluster"`
	Usage   []UsageTotal `json:"usage"`
}

func (s *Server) usageOf(grn GRN) (UsageAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clusters[grn]
	if !ok {
		return UsageAnswer{}, errNoCluster
	}
	type line struct{ declaration, route, model string }
	sums := map[line]*UsageTotal{}
	for _, e := range c.usage {
		k := line{e.Data.DeclarationID, e.Data.Route, e.Data.Model}
		t := sums[k]
		if t == nil {
			t = &UsageTotal{DeclarationID: k.declaration, Route: k.route, Model: k.model}
			sums[k] = t
		}
		switch e.Type {
		case connection.UsageTypeLLMUsage:
			t.Requests += e.Data.Requests
			t.InputTokens += e.Data.InputTokens
			t.OutputTokens += e.Data.OutputTokens
			t.Refused += e.Data.Refused
		case connection.UsageTypeLLMLimit:
			t.Limits++
		}
	}
	answer := UsageAnswer{Cluster: grn, Usage: []UsageTotal{}}
	for _, t := range sums {
		answer.Usage = append(answer.Usage, *t)
	}
	slices.SortFunc(answer.Usage, func(a, b UsageTotal) int {
		return cmp.Or(cmp.Compare(a.DeclarationID, b.DeclarationID), cmp.Compare(a.Route, b.Route),
			cmp.Compare(a.Model, b.Model))
	})
	return answer, nil
}
