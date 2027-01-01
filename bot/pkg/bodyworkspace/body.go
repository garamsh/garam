package bodyworkspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// Bodies says what the body of a workspace is, which interface 3's Spec has no member for.
type Bodies interface {
	// Body is asked for each time a body is made or looked at again, once its computer runs.
	Body(ctx context.Context, name v1alpha1.Name) (Body, error)
	// Leaving is whether the Bot of the workspace name is declared on another engine, while its process may
	// still run in the body.
	Leaving(ctx context.Context, name v1alpha1.Name) (bool, error)
}

// UnmetError says that the workspace is given no body until something the place or its Bot declares changes. Why is
// what the workspace's status says, and names nothing of the cluster.
type UnmetError struct{ Why string }

func (e *UnmetError) Error() string { return "no body is made: " + e.Why }

// Body is what a body is made from beside the place's configuration. A change of it is a new Pod.
type Body struct {
	// Route is the name of the bot's model route in Config.Routes.
	Route string
	// Models are what the brain may call, the first one unless the bot says otherwise.
	Models []Model
	// MaxTaskMicroUSD ends a task that costs more, by the prices of Models. Zero is no limit.
	MaxTaskMicroUSD uint64
	// Computer is the workspace at the node API.
	Computer Computer
	// Tools are the tool servers the bot uses, each at the tool proxy. Their order is that of their
	// containers.
	Tools []Tool
}

// Model is one model of the bot's ModelProvider.
type Model struct {
	// Provider is whose API it is behind, such as "anthropic", and Name the provider's name for it.
	Provider, Name string
	// WindowTokens bounds a request with its answer, and MaxAnswerTokens the answer.
	WindowTokens, MaxAnswerTokens uint32
	// Price is needed where Body.MaxTaskMicroUSD is set.
	Price *Price
}

// Price is in millionths of a US dollar for a million tokens.
type Price struct {
	Input, CacheWrite, CacheRead, Output uint64
}

// Computer is a Sandbox as the node API knows it.
type Computer struct {
	// URL is the node API's address at the Sandbox's node.
	URL string
	// Namespace is the Sandbox's. Its name is the workspace's.
	Namespace string
}

// Tool is one tool server.
type Tool struct {
	// Name is the bot's name for it, and URL its address at the tool proxy, whose path ends with the name.
	Name, URL string
}

// maxTools is how many tool servers a body has at most: the policy's two digits, within Adam's limit of 64
// plugins.
const maxTools = 60

func (b Body) check() error {
	switch {
	case len(b.Models) == 0:
		return errors.New("a body names no model")
	case len(b.Tools) > maxTools:
		return fmt.Errorf("a body has %d tool servers, and %d at most", len(b.Tools), maxTools)
	case b.Computer.Namespace == "":
		return errors.New("a body's computer names no namespace")
	}
	for _, tool := range b.Tools {
		if tool.Name == "" || !strings.HasSuffix(tool.URL, "/"+tool.Name) {
			return fmt.Errorf("the address %q is not the tool server %q's at the tool proxy", tool.URL, tool.Name)
		}
	}

	return nil
}

// connectionOf is the name a container's EgressPolicy gives the one token the container uses.
func connectionOf(container string) string {
	if strings.HasPrefix(container, toolsPrefix) {
		return toolConnection
	}

	return nodeConnection
}

const (
	nodeConnection = "node-api"
	toolConnection = "tool"
)

// placeholderOf is what a container sends in place of the token of connection, for which the gateway puts
// the token in.
func placeholderOf(connection string) string { return "{sandbox-route:" + connection + "}" }

// hostOf is the host and port of raw as an EgressPolicy and Adam's spec name them.
func hostOf(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Scheme != "https" {
		return "", fmt.Errorf("%q is no https address", raw)
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}

	return net.JoinHostPort(u.Hostname(), port), nil
}

// The parts of Adam's adam.body.v1alpha1.Spec that a body sets, in its JSON form (garamsh/adam at
// a63583d9adaf98ba643da79e973c25d6d9d967fd).
type (
	adamSpec struct {
		Name    string       `json:"name"`
		Plugins []adamPlugin `json:"plugins"`
		Routes  []adamRoute  `json:"routes"`
	}
	adamPlugin struct {
		Name       string          `json:"name"`
		Program    adamProgram     `json:"program"`
		Image      string          `json:"image"`
		Box        adamBox         `json:"box"`
		Settings   map[string]any  `json:"settings,omitempty"`
		Brain      *adamBrain      `json:"brain,omitempty"`
		Connection *adamConnection `json:"connection,omitempty"`
	}
	adamProgram struct {
		Path string `json:"path"`
	}
	adamBox struct {
		Hosts        []string     `json:"hosts"`
		PrivateHosts []string     `json:"privateHosts,omitempty"`
		Secrets      []adamSecret `json:"secrets,omitempty"`
	}
	adamSecret struct {
		Name        string   `json:"name"`
		Hosts       []string `json:"hosts"`
		Placeholder string   `json:"placeholder"`
	}
	adamBrain struct {
		Key      string            `json:"key"`
		Settings adamBrainSettings `json:"settings"`
	}
	adamBrainSettings struct {
		Models []adamModel `json:"models"`
		Limits *adamLimits `json:"limits,omitempty"`
	}
	adamModel struct {
		Provider        string     `json:"provider"`
		Name            string     `json:"name"`
		WindowTokens    uint32     `json:"windowTokens"`
		MaxAnswerTokens uint32     `json:"maxAnswerTokens"`
		Price           *adamPrice `json:"price,omitempty"`
	}
	adamPrice struct {
		Input      uint64 `json:"input,string"`
		CacheWrite uint64 `json:"cacheWrite,string"`
		CacheRead  uint64 `json:"cacheRead,string"`
		Output     uint64 `json:"output,string"`
	}
	adamLimits struct {
		MaxCostMicroUSD uint64 `json:"maxCostMicrousd,string"`
	}
	adamConnection struct{}
	adamRoute      struct {
		Connection     string   `json:"connection"`
		Brain          string   `json:"brain"`
		TrustedSources []string `json:"trustedSources,omitempty"`
	}
)

// specOf is Adam's spec of the body of name. The adapter adds the bot's instructions to it, and nothing in
// it is secret.
func (p *Provider) specOf(name v1alpha1.Name, body Body) ([]byte, error) {
	route, ok := p.cfg.Routes[body.Route]
	if !ok {
		return nil, fmt.Errorf("%w: the place has no key for the model route %q", v1alpha1.ErrUnsupported, body.Route)
	}
	baseURL, err := route.baseURL()
	if err != nil {
		return nil, fmt.Errorf("the model route %q: %w", body.Route, err)
	}
	brain := &adamBrain{Key: keyName}
	for _, m := range body.Models {
		model := adamModel{Provider: m.Provider, Name: m.Name, WindowTokens: m.WindowTokens, MaxAnswerTokens: m.MaxAnswerTokens}
		if m.Price != nil {
			price := adamPrice(*m.Price)
			model.Price = &price
		}
		brain.Settings.Models = append(brain.Settings.Models, model)
	}
	if body.MaxTaskMicroUSD > 0 {
		brain.Settings.Limits = &adamLimits{MaxCostMicroUSD: body.MaxTaskMicroUSD}
	}
	node, err := p.adamBoxOf(body.Computer.URL, containerComputer)
	if err != nil {
		return nil, fmt.Errorf("the computer's address: %w", err)
	}
	spec := adamSpec{
		Name: string(name),
		Plugins: []adamPlugin{
			{
				Name: containerBrain, Program: adamProgram{Path: programs + "adam-brain-llm"}, Image: p.cfg.AdamImage,
				Box: adamBox{Hosts: []string{route.Host}}, Brain: brain,
				// Written for the provider's own host too, so that the brain calls no other than the route's.
				Settings: map[string]any{"base_url": baseURL},
			},
			{
				Name: containerComputer, Program: adamProgram{Path: programs + "adam-mica"}, Image: p.cfg.AdamImage,
				Box: node, Connection: &adamConnection{},
				Settings: map[string]any{
					"url": body.Computer.URL, "namespace": body.Computer.Namespace, "sandbox": string(name),
					"secret": nodeConnection, "folder": v1alpha1.DataPath,
				},
			},
		},
		Routes: []adamRoute{
			// What the host says is a turn, which garam marks where it is not a person's own words (ADR 0148).
			{Connection: "host", Brain: containerBrain, TrustedSources: []string{"person"}},
			{Connection: containerComputer, Brain: containerBrain},
		},
	}
	for i, tool := range body.Tools {
		container := toolsContainer(i)
		box, err := p.adamBoxOf(tool.URL, container)
		if err != nil {
			return nil, fmt.Errorf("the address of the tool server %q: %w", tool.Name, err)
		}
		spec.Plugins = append(spec.Plugins, adamPlugin{
			Name: container, Program: adamProgram{Path: programs + "adam-tools"}, Image: p.cfg.AdamImage,
			Box: box, Connection: &adamConnection{},
			Settings: map[string]any{"url": tool.URL, "key": map[string]any{"secret": toolConnection}},
		})
		spec.Routes = append(spec.Routes, adamRoute{Connection: container, Brain: containerBrain})
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("encode the body's spec: %w", err)
	}

	return raw, nil
}

// adamBoxOf is the box of a container that reaches address alone, with the token of its connection.
func (p *Provider) adamBoxOf(address, container string) (adamBox, error) {
	host, err := hostOf(address)
	if err != nil {
		return adamBox{}, err
	}
	connection, hosts := connectionOf(container), []string{host}

	return adamBox{Hosts: hosts, PrivateHosts: hosts, Secrets: []adamSecret{{
		Name: connection, Hosts: hosts, Placeholder: placeholderOf(connection),
	}}}, nil
}
