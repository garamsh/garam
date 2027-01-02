// Package bodyplace says what the body of a Bot's workspace is (bot ADR 0153): the model route and models of its
// brain, its computer at the node API, and its tool servers.
package bodyplace

import (
	"context"
	"errors"
	"fmt"
	"slices"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"

	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	"github.com/garamsh/garam/bot/operator/internal/modelprovider"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// Config is what Bodies are made from.
type Config struct {
	Release workspaceaccess.Release
	// Computers reads the workspaces, whose labels name their Bots.
	Computers interface {
		Get(ctx context.Context, name workspace.Name) (workspace.Workspace, error)
	}
	Bots      workspaceaccess.Bots
	Providers modelprovider.Lister
	Routes    Routes
	// Endpoint answers the base URL of the node API that runs a computer, and false where none is named yet.
	Endpoint func(ctx context.Context, name string) (string, bool, error)
	// ComputerNamespace is the computers'.
	ComputerNamespace string
	// Tools answers the tools of a Bot, each at its tool proxy. workspaceaccess.Service.Endpoints is one.
	Tools func(ctx context.Context, bot workspaceaccess.Bot, uid string) ([]access.Tool, error)
}

// Bodies implements bodyworkspace.Bodies.
type Bodies struct{ cfg Config }

var _ bodyworkspace.Bodies = (*Bodies)(nil)

// New returns Bodies under cfg.
func New(cfg Config) (*Bodies, error) {
	if cfg.Computers == nil || cfg.Bots == nil || cfg.Providers == nil || cfg.Endpoint == nil || cfg.Tools == nil {
		return nil, errors.New("bodyplace: Computers, Bots, Providers, Endpoint and Tools are required")
	}
	if len(cfg.Routes) == 0 || cfg.ComputerNamespace == "" {
		return nil, errors.New("bodyplace: the model routes and the computers' namespace are required")
	}

	return &Bodies{cfg: cfg}, nil
}

// Body implements bodyworkspace.Bodies.
func (b *Bodies) Body(ctx context.Context, name workspace.Name) (bodyworkspace.Body, error) {
	bot, declared, err := b.owner(ctx, name)
	if err != nil {
		return bodyworkspace.Body{}, err
	}
	route, models, err := b.models(ctx, declared)
	if err != nil {
		return bodyworkspace.Body{}, err
	}
	endpoint, ok, err := b.cfg.Endpoint(ctx, string(name))
	switch {
	case err != nil:
		return bodyworkspace.Body{}, fmt.Errorf("read the node API of the computer: %w", err)
	case !ok:
		return bodyworkspace.Body{}, unmet("the computer has no node API yet")
	}
	tools, err := b.cfg.Tools(ctx, bot, declared.UID)
	if err != nil {
		return bodyworkspace.Body{}, fmt.Errorf("read the Bot's tools: %w", err)
	}
	body := bodyworkspace.Body{
		Route: route.ModelProvider, Models: models, MaxTaskMicroUSD: route.MaxTaskMicroUSD,
		Computer: bodyworkspace.Computer{URL: endpoint, Namespace: b.cfg.ComputerNamespace},
	}
	for _, tool := range tools {
		body.Tools = append(body.Tools, bodyworkspace.Tool{Name: tool.Name, URL: tool.URL})
	}

	return body, nil
}

// Leaving implements bodyworkspace.Bodies.
func (b *Bodies) Leaving(ctx context.Context, name workspace.Name) (bool, error) {
	_, declared, err := b.owner(ctx, name)
	if err != nil {
		return false, err
	}

	return declared.Harness != enginechange.Body, nil
}

// owner is the Bot the workspace name is of, as it is declared now.
func (b *Bodies) owner(ctx context.Context, name workspace.Name) (workspaceaccess.Bot, workspaceaccess.Declared, error) {
	var none workspaceaccess.Declared
	held, err := b.cfg.Computers.Get(ctx, name)
	if err != nil {
		return workspaceaccess.Bot{}, none, fmt.Errorf("read the computer of %s: %w", name, err)
	}
	labels := held.Spec.Labels
	bot := workspaceaccess.Bot{
		Namespace: labels[workspaceaccess.LabelBotNamespace], Name: labels[workspaceaccess.LabelBotName],
	}
	uid := labels[workspaceaccess.LabelBotUID]
	expected, _ := workspaceaccess.WorkspaceOf(b.cfg.Release, bot, uid, labels[workspaceaccess.LabelAttachment])
	if expected != string(name) {
		return bot, none, fmt.Errorf("the workspace %s is none of this release's Bots'", name)
	}
	declared, exists, err := b.cfg.Bots.Bot(ctx, bot)
	switch {
	case err != nil:
		return bot, none, err
	case !exists || declared.UID != uid || declared.NotFromGaram:
		return bot, none, unmet("the Bot of the workspace is gone or is not garam's")
	}

	return bot, declared, nil
}

// models are the route of the first of the Bot's accounts that has one, and the models a body of it may call.
func (b *Bodies) models(ctx context.Context, declared workspaceaccess.Declared) (Route, []bodyworkspace.Model, error) {
	if !declared.PaidKeys {
		return Route{}, nil, unmet("a model route's key is a paid key, which the Bot does not allow")
	}
	providers, err := b.cfg.Providers.Routes(ctx)
	if err != nil {
		return Route{}, nil, fmt.Errorf("read the ModelProviders: %w", err)
	}
	accounts := declared.Accounts
	if len(accounts) == 0 {
		for _, provider := range providers {
			accounts = append(accounts, provider.Name)
		}
	}
	for _, account := range accounts {
		route, ok := b.cfg.Routes[account]
		if !ok {
			continue
		}
		for _, provider := range providers {
			if provider.Name != account || provider.LLM == nil {
				continue
			}
			models := modelsOf(route, *provider.LLM)
			switch {
			case len(models) == 0:
				return Route{}, nil, unmet("the model route lists no model its ModelProvider allows")
			case declared.Model != "" && !slices.ContainsFunc(models, func(m bodyworkspace.Model) bool {
				return m.Name == declared.Model
			}):
				return Route{}, nil, unmet("the Bot's model is not one the model route lists and its ModelProvider allows")
			}

			return route, models, nil
		}
	}

	return Route{}, nil, unmet("the Bot has no account with a model route")
}

// modelsOf are the models of route that a body may call: those its ModelProvider allows.
func modelsOf(route Route, llm connection.RouteLLM) []bodyworkspace.Model {
	var models []bodyworkspace.Model
	for _, m := range route.Models {
		if !slices.Contains(llm.AllowedModels, m.Name) {
			continue
		}
		model := bodyworkspace.Model{
			Provider: llm.Provider, Name: m.Name,
			WindowTokens: m.WindowTokens, MaxAnswerTokens: m.MaxAnswerTokens,
		}
		if m.Price != nil {
			price := bodyworkspace.Price(*m.Price)
			model.Price = &price
		}
		models = append(models, model)
	}

	return models
}

// Served are the routes a body can be made on, each with the models it may call (REP-18), and what one such
// body is made of but for its computer and tools. There is no route where no body can be made on any.
func (b *Bodies) Served(ctx context.Context) ([]connection.EngineRoute, bodyworkspace.Body, error) {
	var sample bodyworkspace.Body
	providers, err := b.cfg.Providers.Routes(ctx)
	if err != nil {
		return nil, sample, fmt.Errorf("read the ModelProviders: %w", err)
	}
	var served []connection.EngineRoute
	for _, provider := range providers {
		route, ok := b.cfg.Routes[provider.Name]
		if !ok || provider.LLM == nil {
			continue
		}
		models := modelsOf(route, *provider.LLM)
		if len(models) == 0 {
			continue
		}
		entry := connection.EngineRoute{Name: provider.Name}
		for _, model := range models {
			entry.Models = append(entry.Models, model.Name)
		}
		if served == nil {
			sample = bodyworkspace.Body{
				Route: route.ModelProvider, Models: models, MaxTaskMicroUSD: route.MaxTaskMicroUSD,
				Computer: bodyworkspace.Computer{Namespace: b.cfg.ComputerNamespace},
			}
		}
		served = append(served, entry)
	}

	return served, sample, nil
}

func unmet(why string) error { return &bodyworkspace.UnmetError{Why: why} }
