// Package secret keeps the owner's secrets: each a name, the sites its
// value may go to and the bots given it, its value in the Secret
// Service keyring and nowhere else (ADR-0227, ADR-0036). The bots given
// a secret are the secret.use grants on its identifier. A bot sends a
// request through the hub, which puts the value in and sends it only to
// the secret's sites, so the bot never sees the value; a bot whose code
// must have it is given it as an environment variable, a use the owner
// sees as not protected.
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
	// a database password or an SSH key. It has no site.
	KindOther Kind = "other"
)

// Provider is the provider of a model key.
type Provider string

// The providers of a model key, each with the one host its key goes to.
const (
	ProviderAnthropic Provider = "anthropic"
	ProviderOpenAI    Provider = "openai"
)

// host is the site a provider's key goes to.
func (p Provider) host() string {
	if p == ProviderOpenAI {
		return "api.openai.com"
	}
	return "api.anthropic.com"
}

// Limits are what the owner lets one bot use of a model key. Zero is no
// limit. They are the owner's own, for their own bot, and no plan limit.
type Limits struct {
	RequestsPerMinute int `json:"requestsPerMinute"`
	TokensPerDay      int `json:"tokensPerDay"`
}

// Secret is one of the owner's secrets. It never holds the value.
type Secret struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is what the secret is.
	Kind Kind `json:"kind"`
	// Provider is the provider of a model key, and empty for any other.
	Provider Provider `json:"provider,omitempty"`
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
}

// Use is one bot given a secret.
type Use struct {
	Bot string `json:"bot"`
	// Env is the environment variable the bot's code is given the value
	// as, empty where the bot uses the secret only through the hub.
	Env string `json:"env"`
	// Protected is a use in which the bot never sees the value: one
	// with no Env.
	Protected bool `json:"protected"`
	// Refused is a use whose Env the bot's harness reserves, kept from
	// before the name was reserved: no message reaches the bot until
	// the owner gives it another name or takes the secret back.
	Refused bool `json:"refused"`
	// Usage is, for a model key, what the bot used of each model through
	// it as mvmd's LLM gateway reported it, none where no report came,
	// and nil for a secret of another kind. It is information only and
	// never counted in a plan limit.
	Usage []ModelUsage `json:"usage"`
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
	// ErrSite is a site that is not a host, or *. and a domain, with an
	// optional port, or more sites than MaxSites.
	ErrSite = errorx.NewWithCode(errorx.KindInvalidArgument, "secret.site",
		"a site is a host name or address, or *. and a domain, with :port where it is not 443; at most 64", nil)
	// ErrEnv is an environment variable's name that is not a letter or
	// _ and then letters, digits or _, at most 128, or that the bot's
	// harness reserves (ENV-1 of interface 2).
	ErrEnv = errorx.New(errorx.KindInvalidArgument,
		"an environment variable is named by a letter or _, then letters, digits or _, at most 128, and is not one the harness reserves")
	// ErrEnvRefused is a bot given a secret under a variable its
	// harness reserves, kept from before the name was reserved, which
	// is given no message until the owner renames the variable or takes
	// the secret back. What wraps it names the variable, never a value.
	ErrEnvRefused = errorx.NewWithCode(errorx.KindFailedPrecondition, "secret.env_refused",
		"the bot is given a secret under a variable its harness reserves; rename the variable or take the secret back", nil)
	// ErrNoReserved is a Service built without the harness's reserved
	// names, which it cannot hold a variable to.
	ErrNoReserved = errorx.New(errorx.KindInternal, "the secrets are built without the harness's reserved variable names")
	// ErrKind is a kind that is none of the three, or a model key whose
	// provider is neither Anthropic nor OpenAI.
	ErrKind = errorx.NewWithCode(errorx.KindInvalidArgument, "secret.kind",
		"a secret is a model key of anthropic or openai, an http secret or another", nil)
	// ErrModels is a model key that allows no model or more than
	// MaxModels, or a model name that is empty, longer than
	// MaxModelRunes, or holds other than visible ASCII or a quote or a
	// backslash.
	ErrModels = errorx.NewWithCode(errorx.KindInvalidArgument, "secret.models",
		"a model key allows 1 to 64 models, each named by at most 128 visible ASCII characters with no quote or backslash", nil)
	// ErrLimits is a limit below zero.
	ErrLimits = errorx.NewWithCode(errorx.KindInvalidArgument, "secret.limits", "a limit is zero for none, or above", nil)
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
