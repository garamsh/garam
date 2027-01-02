package main

import (
	"context"
	"maps"
	"slices"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"

	"github.com/garamsh/garam/bot/operator/internal/enginechange"
)

// enginesOf answers what a report says of the engines (REP-18): each harness the connector has an image of,
// on every route and with skills, and adam where the bodies' place, nil where bodies are off, would make a
// body. The image of adam is not one: a Bot on adam runs on a body alone. It is nil where the connector has
// neither, and so cannot tell.
func enginesOf(
	images map[string]string, adam func(context.Context) (connection.Engine, bool, error),
) func(context.Context) ([]connection.Engine, error) {
	if len(images) == 0 && adam == nil {
		return nil
	}

	return func(ctx context.Context) ([]connection.Engine, error) {
		engines := []connection.Engine{}
		for _, harness := range slices.Sorted(maps.Keys(images)) {
			engine := connection.Engine{Name: harness, Skills: true}
			// A name a report cannot carry would have garam refuse the whole report.
			if harness != enginechange.Body && connection.CheckEngines([]connection.Engine{engine}) == nil {
				engines = append(engines, engine)
			}
		}
		if adam == nil {
			return engines, nil
		}
		engine, listed, err := adam(ctx)
		switch {
		case err != nil:
			return nil, err
		case listed:
			engines = append(engines, engine)
		}

		return engines, nil
	}
}

// placedImages are the workspaces' images by harness, none where the connector places no workspace.
func placedImages(o workspaceOptions) (map[string]string, error) {
	if o.namespace == "" {
		return nil, nil
	}

	return agentImages(o.agentImages)
}

// adamOf answers adam's entry, and false where no body can be made: on the routes served names, once makes
// finds that the place would make a body. Adam takes no skills yet (bot ADR 0160 decision 10).
func adamOf(
	served func(context.Context) ([]connection.EngineRoute, bodyworkspace.Body, error),
	makes func(context.Context, bodyworkspace.Body) (bool, error),
) func(context.Context) (connection.Engine, bool, error) {
	return func(ctx context.Context) (connection.Engine, bool, error) {
		var none connection.Engine
		routes, sample, err := served(ctx)
		if err != nil || len(routes) == 0 {
			return none, false, err
		}
		ok, err := makes(ctx, sample)
		if err != nil || !ok {
			return none, false, err
		}

		return connection.Engine{Name: enginechange.Body, Routes: routes}, true, nil
	}
}
