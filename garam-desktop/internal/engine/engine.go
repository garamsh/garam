// Package engine is the catalog of the engines a bot can run on: the
// agent harnesses garam supports, each named as a Bot's
// spec.agent.harness names it (ADR-0226).
package engine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
)

// Default is the engine a bot runs on when it is given none.
const Default = "claude-code"

// SignInKind says how an engine is signed in to on this PC.
type SignInKind string

// The kinds of a SignIn.
const (
	// SignInPlace is a login the app signs in to through the PC's
	// daemon, which keeps it outside every workspace.
	SignInPlace SignInKind = "place"
	// SignInCommand is a login the owner signs in to once by running
	// the engine's own command in a terminal.
	SignInCommand SignInKind = "command"
	// SignInKey is no login: a bot on the engine runs on a model key
	// alone (bot ADR 0138), whose provider its model names.
	SignInKey SignInKind = "key"
)

// SignIn is how the owner's own account reaches an engine.
type SignIn struct {
	Kind SignInKind `json:"kind"`
	// Command is what the owner runs for a SignInCommand, empty for the
	// other kinds.
	Command string `json:"command"`
}

// Model is one model an engine runs, by the name it takes.
type Model struct {
	// ID is the name a Bot's spec.agent.model takes.
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Advice is what the person can do at the place an engine's official
// installer puts it in, where a bot takes it from there.
type Advice string

const (
	// AdviceNone is an engine or a system with no such place, or one
	// with nothing to do there.
	AdviceNone Advice = ""
	// AdviceInstall is an engine on this PC where no bot uses it, which
	// the installer would put where one does.
	AdviceInstall Advice = "install"
	// AdviceReinstall is something at the installer's place that no bot
	// is given.
	AdviceReinstall Advice = "reinstall"
)

// Engine is one engine of the catalog.
type Engine struct {
	// ID is the name a Bot's spec.agent.harness takes.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Company is whose models the engine runs. Empty is an engine whose
	// company follows what its owner signs in with, which garam does not
	// read.
	Company string `json:"company"`
	// Command is the program the engine runs as on the host.
	Command string `json:"command"`
	// Installed reports whether a bot on the engine finds its programs
	// on this PC: Command, or every one of engineprograms' for the
	// engine where it names them.
	Installed bool `json:"installed"`
	// Missing are the programs of engineprograms' that a bot does not
	// find, empty where Installed and for an engine it names none of.
	Missing []string `json:"missing"`
	// Elsewhere reports whether one of Missing is in a folder of the
	// person's own, where no bot reaches it.
	Elsewhere bool `json:"elsewhere"`
	// Advice is how opencode, where Missing, comes to be one a bot
	// finds through the place its official installer puts it in.
	Advice Advice `json:"advice"`
	SignIn SignIn `json:"signIn"`
	// Fetched reports that garam fetches the engine from its maker when
	// the person asks, and that they install none (ADR-0502).
	Fetched bool `json:"fetched"`
	// Unfetchable reports a fetched engine that the place, of an earlier
	// release, cannot fetch.
	Unfetchable bool `json:"unfetchable"`
	// Hosts are the hosts the engine reaches its model at, which a bot
	// on it may reach when it is given none. Empty is an engine whose
	// hosts depend on the provider its owner signs in with.
	Hosts []string `json:"hosts"`
	// Models are the models a bot on the engine may be given, the
	// first the largest, and after them those that need no key. Empty is an engine whose model depends on the
	// account its owner signs in with, which a bot of it leaves to the
	// engine.
	Models []Model `json:"models"`
	// KeylessKnown reports whether opencode itself said which of Models
	// need no key. Where it did not, a model it has may be missing.
	KeylessKnown bool `json:"keylessKnown"`
}

// ErrUnknown is an engine the catalog does not hold.
var ErrUnknown = errorx.NewWithCode(errorx.KindInvalidArgument, "engine.unknown", "garam supports no such engine", nil)

// ErrUnknownModel is a model the engine's catalog entry does not hold.
var ErrUnknownModel = errorx.NewWithCode(errorx.KindInvalidArgument, "engine.unknown_model",
	"the engine does not offer that model", nil)

// HasModel reports whether model is empty, the engine's own, or one of
// the engine's models. An engine of SignInKey also takes any model of
// keyProviders, as which of them a key allows is the key's to say, and
// any of its makers' own, as which of them need no key is the engine's.
func (e Engine) HasModel(model string) bool {
	if model == "" || slices.ContainsFunc(e.Models, func(m Model) bool { return m.ID == model }) {
		return true
	}
	provider, name, _ := strings.Cut(model, "/")
	return e.SignIn.Kind == SignInKey && name != "" && (slices.Contains(keyProviders, provider) || provider == KeylessProvider)
}

// keyProviders are the providers a model key may be of, as the model of
// an engine of SignInKey names them.
var keyProviders = []string{"anthropic", "openai"}

// KeylessProvider is the provider whose free models need no key:
// opencode's makers (bot ADR 0138).
const KeylessProvider = "opencode"

// keylessDefault is the free model opencode always has, listed until
// opencode itself says which there are.
const keylessDefault = KeylessProvider + "/big-pickle"

// free are the models named ids, which need no key.
func free(ids ...string) []Model {
	models := make([]Model, len(ids))
	for i, id := range ids {
		models[i] = Model{ID: id, Name: strings.TrimPrefix(id, KeylessProvider+"/")}
	}
	return models
}

// claudeModels are Anthropic's models, by the names Claude Code takes.
var claudeModels = []Model{
	{ID: "claude-fable-5-2", Name: "Claude Fable 5.2"},
	{ID: "claude-opus-5-6", Name: "Claude Opus 5.6"},
	{ID: "claude-sonnet-5-6", Name: "Claude Sonnet 5.6"},
	{ID: "claude-haiku-5-5", Name: "Claude Haiku 5.5"},
	{ID: "claude-opus-5-5", Name: "Claude Opus 5.5"},
	{ID: "claude-sonnet-5-5", Name: "Claude Sonnet 5.5"},
}

// of is models as an engine names them that puts their provider first.
func of(provider string, models []Model) []Model {
	named := make([]Model, len(models))
	for i, m := range models {
		named[i] = Model{ID: provider + "/" + m.ID, Name: m.Name}
	}
	return named
}

// catalog is every engine, in the order the page lists them.
var catalog = []Engine{
	{
		ID: "claude-code", Name: "Claude Code", Company: "Anthropic", Command: "claude",
		SignIn: SignIn{Kind: SignInPlace},
		Hosts:  []string{"api.anthropic.com"},
		Models: claudeModels,
	},
	{
		ID: "codex", Name: "Codex", Company: "OpenAI", Command: "codex",
		SignIn: SignIn{Kind: SignInCommand, Command: "codex login"},
		// Codex 0.179.0 talks to chatgpt.com on a ChatGPT login, which
		// it renews at auth.openai.com, and to api.openai.com on a key.
		Hosts: []string{"api.openai.com", "auth.openai.com", "chatgpt.com"},
	},
	{
		ID: "opencode", Name: "opencode", Command: "opencode",
		SignIn: SignIn{Kind: SignInKey},
		Hosts:  []string{"api.anthropic.com", "api.openai.com"},
		Models: append(of("anthropic", claudeModels), free(keylessDefault)...),
	},
	{
		ID: "antigravity", Name: "Google Antigravity", Company: "Google", Command: "agy",
		SignIn: SignIn{Kind: SignInCommand, Command: "agy"},
	},
	{
		// pi signs in from inside its own session, by its /login.
		ID: "pi", Name: "pi", Command: "pi",
		SignIn: SignIn{Kind: SignInCommand, Command: "pi"},
	},
}

// Lookup answers the engine id as the catalog holds it, Installed
// unread, or ErrUnknown.
func Lookup(id string) (Engine, error) {
	i := slices.IndexFunc(catalog, func(e Engine) bool { return e.ID == id })
	if i < 0 {
		return Engine{}, errorx.Wrap(ErrUnknown, fmt.Sprintf("engine %q", id))
	}
	return clone(catalog[i]), nil
}

func clone(e Engine) Engine {
	e.Hosts = slices.Clone(e.Hosts)
	if e.Hosts == nil {
		e.Hosts = []string{}
	}
	e.Missing = []string{}
	e.Models = slices.Clone(e.Models)
	if e.Models == nil {
		e.Models = []Model{}
	}
	return e
}
