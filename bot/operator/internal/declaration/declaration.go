package declaration

import (
	"time"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// ClaimName is the name of a namespace's claim, the Lease naming the release that acts in it (CLAIM-1).
const ClaimName = "garam-connector-claim"

// kindBot is the kind of a Bot, whose objects the connector answers the bot token domain for.
const kindBot = "Bot"

// kindWorkspace is the kind of a workspace declared by itself.
const kindWorkspace = "Workspace"

// Kinds are the kinds the connector applies, watches and reports: those of interface 1's that a cluster
// reads (garam ADR 0442 decision 2). It neither reads nor changes an object of another.
var Kinds = []string{kindBot, kindWorkspace}

// APIVersion is the apiVersion of every declared kind.
var APIVersion = botv1.GroupVersion.String()

// Outcome is what came of a declaration, as a report carries it (REP-1).
type Outcome string

const (
	// Applied is a declaration whose object is the cluster's garam-owned object for it.
	Applied Outcome = "applied"
	// Conflict is a declaration whose namespace and name another object holds (DECL-11).
	Conflict Outcome = "conflict"
	// Invalid is a declaration that breaks DECL-7, DECL-8 or DECL-9, or that the API server refused.
	Invalid Outcome = "invalid"
	// NamespaceNotWatched is a declaration for a namespace the connector does not watch (DECL-12).
	NamespaceNotWatched Outcome = "namespaceNotWatched"
)

// Result is one declaration's outcome.
type Result struct {
	ID         string
	Generation int64
	Outcome    Outcome
	Message    string
}

// AppliedBot is a Bot this record applied for a declaration it holds: the declaration's identifier, and
// the UID of the object the connector created or applied for it.
type AppliedBot struct {
	DeclarationID string
	UID           string
	// GRN is the Bot's GRN as the declaration's change named it (DECL-19), empty where the server named
	// none: the Bot is then known by the GRN its declaration identifier makes.
	GRN string
	// Services are the services the declaration garam sent last names, never what the cluster's Bot object
	// says.
	Services []botv1.ServicePermission
}

// Ref names one object of a declared kind.
type Ref struct {
	Kind      string
	Namespace string
	Name      string
}

func (r Ref) String() string { return r.Kind + " " + r.Namespace + "/" + r.Name }

// Object is an own object as a report carries it (REP-1, REP-2): this record's garam-owned object, or a
// cluster-owned one, in a claimed namespace. An object whose marker is malformed is neither (OWN-4).
type Object struct {
	Ref        Ref
	UID        string
	Generation int64
	Owner      string
	// DeclarationID and Orphaned are a garam-owned object's, and Spec a cluster-owned object's.
	DeclarationID string
	Orphaned      bool
	Spec          map[string]any
	Status        map[string]any
}

// Names are what garam calls the record's organization and the record, each empty where it names none
// (DECL-20). A person wrote them.
type Names struct {
	Organization string `json:"organization"`
	Cluster      string `json:"cluster"`
}

// Status is what the last pass found: what a report is built from.
type Status struct {
	// ObservedAt is when the pass read the cluster.
	ObservedAt time.Time
	ReportOnly bool
	// Namespaces are the watched namespaces whose claim names this release.
	Namespaces []string
	// ClaimedElsewhere are the watched namespaces with no claim, or a claim naming another release.
	ClaimedElsewhere []string
	// Declarations are the outcomes of the declarations held, by identifier. A declaration for a
	// namespace claimed elsewhere has none.
	Declarations []Result
	// Orphans are this record's garam-owned objects that no declaration held names (DECL-13).
	Orphans []Ref
	// Objects are the own objects of the claimed namespaces, by namespace, kind and name.
	Objects []Object
	// DefinitionsRelease is the lowest release of interface 1 the declared kinds' definitions carry, and
	// empty where the pass could not read it of both kinds (REP-12).
	DefinitionsRelease string
	// TrustPolicyAccess is the right the connector holds on the cluster's TrustPolicy (REP-13), and
	// TrustPolicy that policy's spec as the pass read it, nil where it holds no read or the cluster none.
	TrustPolicyAccess string
	TrustPolicy       *connection.TrustPolicySpec
	// Routes are the cluster's model and API routes as the pass read them (REP-15), by name, and nil
	// where the pass could not list them.
	Routes []connection.Route
	// Capabilities are the capabilities the cluster's RuntimeClass announces as the pass read them
	// (REP-16), valid entries as announced, and nil where the pass could not read them.
	Capabilities []string
	// Engines are what the place runs as the pass asked it (REP-18), and nil where it could not tell.
	Engines []connection.Engine
}
