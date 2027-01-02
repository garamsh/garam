package v1alpha1

import (
	"errors"
	"regexp"
)

// MaxEnginesPerReport bounds the items of one report's engines (REP-18).
const MaxEnginesPerReport = 100

// MaxModelsPerEngineRoute bounds the models of one route of an engine
// (REP-18).
const MaxModelsPerEngineRoute = 1000

// engineName is REP-18's form of an engine's name, as a declaration's
// agent.harness names it.
var engineName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// Engine is Engine of openapi.yaml: one engine the client's place runs
// (REP-18).
type Engine struct {
	Name string `json:"name"`
	// Skills is whether a bot on the engine can be given applied skills.
	Skills bool `json:"skills"`
	// Routes are the model routes the engine runs on. Nil, it runs on
	// every route of the cluster; empty, on none.
	Routes []EngineRoute `json:"routes,omitzero"`
}

// EngineRoute is a model route an engine runs on, by the name REP-15
// reports, and the models of that route it runs.
type EngineRoute struct {
	Name   string   `json:"name"`
	Models []string `json:"models"`
}

// ErrEngines is a report's engines a server refuses with 400
// invalid_request (REP-18).
var ErrEngines = errors.New("REP-18: engines holds an item that does not check")

// CheckEngines answers ErrEngines for more than MaxEnginesPerReport
// items, an item whose name is not of the form or names another item's
// engine, or a route of an item that is not a DNS label, is named twice
// in it, or lists more than MaxModelsPerEngineRoute models or an empty
// one.
func CheckEngines(engines []Engine) error {
	if len(engines) > MaxEnginesPerReport {
		return ErrEngines
	}
	seen := make(map[string]bool, len(engines))
	for _, e := range engines {
		if !engineName.MatchString(e.Name) || seen[e.Name] || !checkEngineRoutes(e.Routes) {
			return ErrEngines
		}
		seen[e.Name] = true
	}
	return nil
}

func checkEngineRoutes(routes []EngineRoute) bool {
	if len(routes) > MaxRoutesPerReport {
		return false
	}
	seen := make(map[string]bool, len(routes))
	for _, r := range routes {
		if !routeName.MatchString(r.Name) || seen[r.Name] || len(r.Models) > MaxModelsPerEngineRoute {
			return false
		}
		seen[r.Name] = true
		for _, model := range r.Models {
			if model == "" {
				return false
			}
		}
	}
	return true
}
