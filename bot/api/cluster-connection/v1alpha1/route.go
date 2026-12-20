package v1alpha1

import (
	"errors"
	"regexp"
	"slices"
)

// The statuses a route's ready member takes (REP-15): those of the EgressRoute's Ready condition, and
// Unknown for a route whose condition no node agent wrote yet.
const (
	RouteReadyTrue    = "True"
	RouteReadyFalse   = "False"
	RouteReadyUnknown = "Unknown"
)

// MaxRoutesPerReport bounds the items of one report's routes (REP-15).
const MaxRoutesPerReport = 1000

// routeName is REP-15's form of a route's name: a DNS label of at most 63 characters, as a cluster names an
// EgressRoute an EgressPolicy names.
var routeName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// Route is Route of openapi.yaml: one model or API route of the cluster, the cluster-scoped
// EgressRoute, by its name and never its key (REP-15).
type Route struct {
	Name  string     `json:"name"`
	Hosts []string   `json:"hosts"`
	LLM   *RouteLLM  `json:"llm,omitempty"`
	Ready RouteReady `json:"ready"`
}

// RouteLLM is a model route's model API and the models it allows, as the EgressRoute's spec.llm names
// them.
type RouteLLM struct {
	Provider      string   `json:"provider"`
	AllowedModels []string `json:"allowedModels"`
}

// RouteReady is the EgressRoute's Ready condition: its status, and the reason and message the node
// agents wrote, which never hold a key or a part of one.
type RouteReady struct {
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// ErrRoutes is a report's routes a server refuses with 400 invalid_request (REP-15).
var ErrRoutes = errors.New("REP-15: routes holds an item that does not check")

// CheckRoutes answers ErrRoutes for more than MaxRoutesPerReport items, an item whose name is not a DNS
// label or names another item's route, or whose ready status is not True, False or Unknown.
func CheckRoutes(routes []Route) error {
	if len(routes) > MaxRoutesPerReport {
		return ErrRoutes
	}
	seen := make(map[string]bool, len(routes))
	for _, r := range routes {
		if !routeName.MatchString(r.Name) || seen[r.Name] ||
			!slices.Contains([]string{RouteReadyTrue, RouteReadyFalse, RouteReadyUnknown}, r.Ready.Status) {
			return ErrRoutes
		}
		seen[r.Name] = true
	}
	return nil
}
