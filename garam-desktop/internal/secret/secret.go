// Package secret keeps the owner's secrets: each a name, the sites its
// value may go to and the bots given it, its value in this PC's Secret
// Service keyring and nowhere else (ADR-0227, ADR-0324, ADR-0036). The
// bots given a secret are the secret.use grants on its identifier. A
// bot holds a stand-in and never the value: the PC's egress gateway, or
// the hub sending a request for the bot, puts the value in and sends it
// only to the secret's sites. No route gives a bot the value, as an
// environment variable or otherwise (ADR-0324).
package secret

import (
	"log/slog"

	"github.com/garamsh/garam/lib/errorx"
)

// Placeholder is what a bot writes in a request where the hub puts the
// secret's value.
const Placeholder = "{{secret}}"

// Limits of a secret and of a request through the hub.
const (
	// MaxNameRunes bounds a secret's name.
	MaxNameRunes = 200
	// MaxValueBytes bounds a secret's value.
	MaxValueBytes = 16 << 10
	// MaxSites bounds a secret's sites.
	MaxSites = 64
	// MaxModels bounds the models a model key allows, which name at
	// least one: mvmd's LLM gateway takes a key for named models alone
	// (mvmd ADR 0111 item 1).
	MaxModels = 64
	// MaxModelRunes bounds a model's name, which is visible ASCII with
	// no quote or backslash, as the LLM gateway reads one.
	MaxModelRunes = 128
	// MaxBodyBytes bounds a request's body and the part of an answer's
	// body a bot is given, which is carried once within the 1 MiB
	// interface 12 carries, as a document's content is.
	MaxBodyBytes = 128 << 10
)

// Kind is what a secret is, which decides the route a bot's use of it
// takes where the bot runs in a microVM (ADR-0247).
type Kind string

// The kinds of a secret.
const (
	// KindModel is a model provider's API key, which an mvmd bot uses
	// through the LLM gateway and so never holds.
	KindModel Kind = "model"
	// KindHTTP is a value put in a request to its sites, which an mvmd
	// bot sends through the egress gateway. It is the kind of a secret
	// added without one.
	KindHTTP Kind = "http"
	// KindOther is a value that is not sent in an HTTP request, such as
	// a database password or an SSH key, kept from before ADR-0324. It
	// has no site, and no route reaches a bot with it: no secret of it
	// is added, and none is given (ErrNoRoute).
	KindOther Kind = "other"
)

// Provider is the provider of a model key.
type Provider string

// The providers of a model key, each of whose keys goes to one host.
const (
	ProviderAnthropic Provider = "anthropic"
	ProviderOpenAI    Provider = "openai"
	// ProviderFoundry, ProviderBedrock and ProviderVertex are the cloud
	// the owner runs Claude Code on, whose key is no one's to add: it
	// is in the owner's settings of Claude Code or made of their
	// sign-in to the cloud, and UseCloud has the bots run on it (bot
	// ADR 0137).
	ProviderFoundry Provider = "foundry"
	ProviderBedrock Provider = "bedrock"
	ProviderVertex  Provider = "vertex"
)

// host is the site a provider's key goes to. A cloud's is the owner's
// own (CloudSettings.host).
func (p Provider) host() string {
	if p == ProviderOpenAI {
		return "api.openai.com"
	}
	return "api.anthropic.com"
}

// API is the provider whose model API p speaks, by which an engine
// takes a key: a cloud's is Anthropic's, as it is an engine of theirs
// that runs on it.
func (p Provider) API() Provider {
	if p.cloud() {
		return ProviderAnthropic
	}
	return p
}

// basePath is the path on p's host below which its model API is, empty
// for one at the root.
func (p Provider) basePath() string {
	if p == ProviderFoundry {
		return "/anthropic"
	}
	return ""
}

// Limits are what the owner lets one bot use of a model key. Zero is no
// limit. They are the owner's own, for their own bot, and no plan limit.
type Limits struct {
	// TokensPerDay are the tokens in and out, of every model together,
	// on a day by UTC (ADR-0444).
	TokensPerDay int `json:"tokensPerDay"`
}

// Secret is one of the owner's secrets. It never holds the value.
type Secret struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is what the secret is.
	Kind Kind `json:"kind"`
	// Provider is the provider of a model key, and empty for any other.
	Provider Provider `json:"provider,omitempty"`
	// Account names what of the owner's a cloud's key is of where its
	// site does not: the project of Vertex AI, the AWS profile a key of
	// Bedrock is made of, and empty for any other.
	Account string `json:"-"`
	// AllowedModels are the models a model key may be used for, 1 to
	// MaxModels of them, and none for a secret of another kind.
	AllowedModels []string `json:"allowedModels"`
	// Limits are the model key's own limits.
	Limits Limits `json:"limits"`
	// Sites are where the hub sends the value: a host, or *. and a
	// domain for its subdomains, each with :port where it is not 443. A
	// model key's is its provider's host, and a secret of another kind
	// has none.
	Sites []string `json:"sites"`
	// Uses are the bots given the secret, in identifier order.
	Uses []Use `json:"uses"`
	// Unread is a model key with a limit of a day whose use could not be
	// read, so that the limit may not hold now.
	Unread bool `json:"unread"`
}

// Use is one bot given a secret, which it holds a stand-in of and never
// the value (ADR-0324).
type Use struct {
	Bot string `json:"bot"`
	// Usage is, for a model key, what the bot used of each model through
	// it as the egress gateway reported it, none where no report came,
	// and nil for a secret of another kind. It is information only and
	// never counted in a plan limit.
	Usage []ModelUsage `json:"usage"`
	// Spent says that the bot used up the tokens it may use of the key
	// today, so its requests get no key until the day is over.
	Spent bool `json:"spent"`
	// ForWorkers is the switch "Give to workers too" (ADR-0505 decision
	// 15): whether the bot may pick the secret for a worker of its own.
	// It is nil for a secret that has no such switch, as a model key,
	// which a worker runs on by the bot's own link.
	ForWorkers *bool `json:"forWorkers,omitempty"`
}

// NewSecret is what the owner gives to add a secret. Value goes only to
// the keyring.
type NewSecret struct {
	Name string `json:"name"`
	// Kind is what the secret is; none is KindHTTP.
	Kind          Kind     `json:"kind"`
	Provider      Provider `json:"provider,omitempty"`
	AllowedModels []string `json:"allowedModels"`
	Limits        Limits   `json:"limits"`
	Value         string   `json:"value"`
	Sites         []string `json:"sites"`
}

// Change is what the owner changes of a secret. An empty Value keeps
// the value the keyring holds. A secret's kind and provider stay as
// they were.
type Change struct {
	Name          string   `json:"name"`
	AllowedModels []string `json:"allowedModels"`
	Limits        Limits   `json:"limits"`
	Value         string   `json:"value"`
	Sites         []string `json:"sites"`
}

// Value is a secret's value as the keyring answers it. It prints as
// [secret], so an error or a log formatted from it holds none.
type Value string

// String implements fmt.Stringer.
func (Value) String() string { return "[secret]" }

// GoString implements fmt.GoStringer.
func (Value) GoString() string { return "[secret]" }

// LogValue implements slog.LogValuer.
func (Value) LogValue() slog.Value { return slog.StringValue("[secret]") }

// Request is a request a bot sends with a secret through the hub. The
// hub puts the value where the URL, a header or the body holds
// Placeholder.
type Request struct {
	Secret string `json:"secret"`
	// Method is GET where it is empty.
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

// Response is what a site answered a Request, the value cut out of it
// wherever the site echoed it.
type Response struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	// Body is the answer's body, base64 where Encoding says so.
	Body string `json:"body"`
	// Encoding is base64 for a body that is not UTF-8 text, and empty
	// otherwise.
	Encoding string `json:"encoding,omitempty"`
	// Truncated is a body longer than MaxBodyBytes, of which Body is
	// the start.
	Truncated bool `json:"truncated,omitempty"`
}

var (
	// ErrNoName is a secret without a name, or one longer than
	// MaxNameRunes.
	ErrNoName = errorx.NewWithCode(errorx.KindInvalidArgument, "secret.name_required", "a secret needs a name of at most 200 characters", nil)
	// ErrNoValue is a secret added without a value, or with one longer
	// than MaxValueBytes.
	ErrNoValue = errorx.NewWithCode(errorx.KindInvalidArgument, "secret.value_required", "a secret needs a value of at most 16 KiB", nil)
	// ErrOAuthToken is a model key whose value is an OAuth token of a
	// sign-in and not an API key.
	ErrOAuthToken = errorx.NewWithCode(errorx.KindInvalidArgument, "secret.oauth_token",
		"a model key is an API key, not an OAuth token", nil)
	// ErrSite is a site that is not a host, or *. and a domain, with an
	// optional port, or more sites than MaxSites.
	ErrSite = errorx.NewWithCode(errorx.KindInvalidArgument, "secret.site",
		"a site is a host name or address, or *. and a domain, with :port where it is not 443; at most 64", nil)
	// ErrKind is a kind that is none of the three, or a model key whose
	// provider is neither Anthropic nor OpenAI.
	ErrKind = errorx.NewWithCode(errorx.KindInvalidArgument, "secret.kind",
		"a secret is a model key of anthropic or openai, or an http secret", nil)
	// ErrNoRoute is a secret of KindOther added, given to a bot or sent
	// with: a bot holds only a stand-in that the egress gateway or the
	// hub puts the value in for, which takes an HTTP secret's sites or a
	// model key's provider, and no other route reaches a bot (ADR-0324).
	ErrNoRoute = errorx.NewWithCode(errorx.KindFailedPrecondition, "secret.no_route",
		"a secret of kind other reaches no bot: add it as an http secret with its sites, or as a model key", nil)
	// ErrModels is a model key that allows no model or more than
	// MaxModels, or a model name that is empty, longer than
	// MaxModelRunes, or holds other than visible ASCII or a quote or a
	// backslash.
	ErrModels = errorx.NewWithCode(errorx.KindInvalidArgument, "secret.models",
		"a model key allows 1 to 64 models, each named by at most 128 visible ASCII characters with no quote or backslash", nil)
	// ErrLimits is a limit below zero.
	ErrLimits = errorx.NewWithCode(errorx.KindInvalidArgument, "secret.limits", "a limit is zero for none, or above", nil)
	// ErrNoSwitch is the switch "Give to workers too" set for a secret
	// that has none: only an HTTP secret is picked for a worker.
	ErrNoSwitch = errorx.New(errorx.KindFailedPrecondition, "only an http secret has a switch for workers")
	// ErrNotFound is a secret the hub does not hold.
	ErrNotFound = errorx.NewWithCode(errorx.KindNotFound, "secret.not_found", "no such secret", nil)
	// ErrTaken is an identifier another secret holds.
	ErrTaken = errorx.NewWithCode(errorx.KindAlreadyExists, "secret.taken", "the identifier is taken", nil)

	// ErrNoKeyring is a computer where no Secret Service keyring
	// answers, which keeps no secret.
	ErrNoKeyring = errorx.NewWithCode(errorx.KindUnavailable, "secret.no_keyring",
		"no Secret Service keyring answers on this computer, and a secret is kept only with one", nil)
	// ErrKeyringLocked is a keyring that stayed locked.
	ErrKeyringLocked = errorx.NewWithCode(errorx.KindUnavailable, "secret.keyring_locked", "the Secret Service keyring is locked", nil)
	// ErrKeyring is a keyring that refused to keep, read or delete a
	// value.
	ErrKeyring = errorx.NewWithCode(errorx.KindUnavailable, "secret.keyring_refused", "the Secret Service keyring refused", nil)
	// ErrUnreadable is a value that is kept and cannot be opened.
	ErrUnreadable = errorx.NewWithCode(errorx.KindFailedPrecondition, "secret.unreadable",
		"the value kept on this computer cannot be read", nil)
	// ErrValueGone is a secret whose value the keyring no longer holds.
	ErrValueGone = errorx.New(errorx.KindFailedPrecondition,
		"the keyring no longer holds the secret's value; the owner sets it again")

	// ErrURL is a request's URL that is not an https URL with a host and
	// no user or fragment, or holds Placeholder in its host.
	ErrURL = errorx.New(errorx.KindInvalidArgument,
		"the URL is not an https URL with a host and no user or fragment")
	// ErrNotASite is a request to a host that is none of the secret's
	// sites.
	ErrNotASite = errorx.New(errorx.KindPermissionDenied, "the URL's host is none of the secret's sites")
	// ErrMethod is a method that is none of GET, HEAD, POST, PUT, PATCH
	// and DELETE.
	ErrMethod = errorx.New(errorx.KindInvalidArgument, "the method is none of GET, HEAD, POST, PUT, PATCH and DELETE")
	// ErrNoPlaceholder is a request that holds Placeholder nowhere, so
	// no value would go in it.
	ErrNoPlaceholder = errorx.New(errorx.KindInvalidArgument,
		"the request holds "+Placeholder+" nowhere: write it in the URL, a header or the body where the value goes")
	// ErrBody is a request's body longer than MaxBodyBytes.
	ErrBody = errorx.New(errorx.KindInvalidArgument, "the body is longer than 128 KiB")
	// ErrTimeout is a site that did not answer in time.
	ErrTimeout = errorx.New(errorx.KindDeadlineExceeded, "the site did not answer in time")
	// ErrUnreachable is a request the hub could not send or whose answer
	// it could not read.
	ErrUnreachable = errorx.New(errorx.KindUnavailable, "the site could not be reached")
)
