package bodyplace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
)

// Route is a model route as the administrator gives it (bot ADR 0153 decision 7).
type Route struct {
	// ModelProvider is the name of the cluster's ModelProvider the route is of.
	ModelProvider string `json:"modelProvider"`
	// Secret, EgressPolicy, Host and BasePath are bodyworkspace.Route's.
	Secret       string `json:"secret"`
	EgressPolicy string `json:"egressPolicy"`
	Host         string `json:"host"`
	BasePath     string `json:"basePath,omitempty"`
	// Models are the models of the ModelProvider a body may call, the first one unless its Bot declares another.
	Models []Model `json:"models"`
	// MaxTaskMicroUSD ends a task that costs more, in millionths of a US dollar. Zero is no limit.
	MaxTaskMicroUSD uint64 `json:"maxTaskMicroUSD,omitempty"`
}

// Model is what a body's brain must know of a model, which the ModelProvider does not say.
type Model struct {
	Name            string `json:"name"`
	WindowTokens    uint32 `json:"windowTokens"`
	MaxAnswerTokens uint32 `json:"maxAnswerTokens"`
	Price           *Price `json:"price,omitempty"`
}

// Price is in millionths of a US dollar for a million tokens, as Adam's ModelPrice is.
type Price struct {
	Input      uint64 `json:"input"`
	CacheWrite uint64 `json:"cacheWrite"`
	CacheRead  uint64 `json:"cacheRead"`
	Output     uint64 `json:"output"`
}

// Routes are the model routes, by their ModelProvider's name.
type Routes map[string]Route

// ParseRoutes reads the JSON list of the model routes.
func ParseRoutes(text string) (Routes, error) {
	var list []Route
	decoder := json.NewDecoder(bytes.NewReader([]byte(text)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&list); err != nil {
		return nil, fmt.Errorf("the model routes are not a JSON list: %w", err)
	}
	if len(list) == 0 {
		return nil, errors.New("no model route is named")
	}
	routes := make(Routes, len(list))
	for _, route := range list {
		if err := route.check(); err != nil {
			return nil, fmt.Errorf("the model route of %q: %w", route.ModelProvider, err)
		}
		if _, held := routes[route.ModelProvider]; held {
			return nil, fmt.Errorf("two model routes are of the ModelProvider %q", route.ModelProvider)
		}
		routes[route.ModelProvider] = route
	}

	return routes, nil
}

func (r Route) check() error {
	if r.ModelProvider == "" || r.Secret == "" || r.EgressPolicy == "" || r.Host == "" {
		return errors.New("modelProvider, secret, egressPolicy and host are required")
	}
	if len(r.Models) == 0 {
		return errors.New("it names no model")
	}
	for _, model := range r.Models {
		switch {
		case model.Name == "":
			return errors.New("a model has no name")
		case model.MaxAnswerTokens == 0 || model.MaxAnswerTokens >= model.WindowTokens:
			return fmt.Errorf("the model %q needs windowTokens, and maxAnswerTokens above zero and below it", model.Name)
		case r.MaxTaskMicroUSD > 0 && (model.Price == nil || model.Price.Input == 0 || model.Price.Output == 0):
			return fmt.Errorf("the model %q needs the price of input and output, since a task's cost is limited", model.Name)
		}
	}

	return nil
}

// Places are the routes as bodyworkspace.Config takes them.
func (r Routes) Places() map[string]bodyworkspace.Route {
	places := make(map[string]bodyworkspace.Route, len(r))
	for name, route := range r {
		places[name] = bodyworkspace.Route{Secret: route.Secret, EgressPolicy: route.EgressPolicy, Host: route.Host, BasePath: route.BasePath}
	}

	return places
}
