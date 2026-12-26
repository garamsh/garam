package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/sync/singleflight"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/bottoken"
)

const (
	// Path is where the receiver takes the gateway's events, on the connector's serving listener.
	Path = "/usage/v1alpha1/events"
	// DefaultAudience is the audience a sender's projected ServiceAccount token names for the receiver.
	DefaultAudience = "garam-connector-usage"

	// The content types of the CloudEvents JSON formats the receiver takes: one event, or a batch.
	contentTypeEvent = "application/cloudevents+json"
	contentTypeBatch = "application/cloudevents-batch+json"

	// The types of the gateway's events (garamsh/sluice ADR 0006), which a report carries as they came.
	typeUsage = connection.UsageTypeLLMUsage
	typeLimit = connection.UsageTypeLLMLimit

	// maxBody bounds one post: the gateway posts at most 100 events, each well under 2 KiB.
	maxBody = 1 << 20
	// maxCredential bounds the bearer token read.
	maxCredential = 16 << 10
	// maxLifetime bounds a sender's token's life, exp - iat: a projected token lives an hour by default.
	maxLifetime = 24 * time.Hour
	// leeway is the clock skew a token's times are read with.
	leeway = 30 * time.Second
	// keysFresh is how long the API server's keys are used before they are read again, and keysRetry how
	// soon after a read a token signed by a key not held reads them again.
	keysFresh = 5 * time.Minute
	keysRetry = 10 * time.Second
)

// Workspace is the Bot a workspace runs, as its labels name it.
type Workspace struct {
	BotNamespace string
	BotName      string
	BotUID       string
}

// Config is what a Receiver is made from.
type Config struct {
	// Senders are the ServiceAccounts, <namespace>/<name>, whose tokens the receiver admits: the
	// gateway's. None admits no one.
	Senders []string
	// Audience is the audience a sender's token names, DefaultAudience when empty.
	Audience string
	// Keys reads the API server's ServiceAccount token issuer and keys.
	Keys bottoken.Keys
	// Workspace answers the Bot the workspace <namespace>/<name> of this release runs, and false for a
	// workspace it does not hold or that is not this release's.
	Workspace func(ctx context.Context, namespace, name string) (Workspace, bool, error)
	// Pods answers the Bot of a workspace named by its Pod's UID, as the gateway names one.
	Pods *Pods
	// Bot answers the declaration identifier and UID of the garam-owned Bot this record applied at
	// namespace/name from a declaration it holds, and false for any other.
	Bot func(namespace, name string) (declarationID, uid string, ok bool)
	// Buffer holds what is taken for the reports.
	Buffer *Buffer
	Log    *slog.Logger
	// Now is time.Now when nil.
	Now func() time.Time
}

// Receiver serves Path.
type Receiver struct {
	cfg     Config
	senders map[string]bool
	reads   singleflight.Group

	mu     sync.Mutex
	issuer bottoken.Issuer
	readAt time.Time
}

// NewReceiver returns a Receiver under cfg.
func NewReceiver(cfg Config) *Receiver {
	if cfg.Audience == "" {
		cfg.Audience = DefaultAudience
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	senders := map[string]bool{}
	for _, s := range cfg.Senders {
		senders[s] = true
	}
	return &Receiver{cfg: cfg, senders: senders}
}

// ServeHTTP takes one post of events: 401 for a sender it does not admit, 415 for a body in no JSON
// format of CloudEvents, 400 for one that does not read, and 202 once the events it could name a Bot for
// are held. An event of a type it does not know, or of a workspace it cannot name a Bot for, is dropped
// and counted in the log by why; the sender is not asked to send it again.
func (r *Receiver) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	sender, err := r.sender(req.Context(), req.Header.Get("Authorization"))
	if err != nil {
		r.cfg.Log.Warn("usage events refused: the sender is not admitted", "error", err)
		http.Error(w, "the sender is not admitted", http.StatusUnauthorized)
		return
	}
	events, err := readEvents(req)
	var unsupported *unsupportedError
	switch {
	case errors.As(err, &unsupported):
		http.Error(w, err.Error(), http.StatusUnsupportedMediaType)
		return
	case err != nil:
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	held, skipped, unread := r.name(req.Context(), events)
	r.cfg.Buffer.Hold(held)
	if skipped != (dropCounts{}) {
		r.cfg.Log.Info("usage events dropped", "sender", sender,
			"unknownType", skipped.unknownType, "unreadable", skipped.unreadable,
			"unknownWorkspace", skipped.unknownWorkspace, "undeclaredBot", skipped.undeclaredBot)
	}
	// The gateway posts the whole batch again after a 503, and the Buffer leaves out what it took.
	if unread != nil {
		r.cfg.Log.Warn("a usage event's workspace was not read", "sender", sender, "error", unread)
		http.Error(w, "a workspace was not read", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// cloudEvent is the members of a CloudEvent in the JSON format the receiver reads.
type cloudEvent struct {
	SpecVersion string          `json:"specversion"`
	ID          string          `json:"id"`
	Source      string          `json:"source"`
	Type        string          `json:"type"`
	Subject     string          `json:"subject"`
	Time        time.Time       `json:"time"`
	Data        json.RawMessage `json:"data"`
}

// gatewayData is the data of a gateway event: its LLMUsage or LLMLimit record (sluice egressapi).
type gatewayData struct {
	Workspace string `json:"workspace"`
	Secret    struct {
		Name string `json:"name"`
	} `json:"secret"`
	Model        string     `json:"model"`
	Requests     int64      `json:"requests"`
	InputTokens  int64      `json:"inputTokens"`
	OutputTokens int64      `json:"outputTokens"`
	Refused      int64      `json:"refused"`
	Limit        string     `json:"limit"`
	RetryAfter   *time.Time `json:"retryAfter"`
}

type unsupportedError struct{ contentType string }

func (e *unsupportedError) Error() string {
	return fmt.Sprintf("%q is not a JSON format of CloudEvents", e.contentType)
}

// readEvents reads a post's body as one event or a batch of the CloudEvents JSON formats.
func readEvents(req *http.Request) ([]cloudEvent, error) {
	contentType, _, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err != nil || (contentType != contentTypeEvent && contentType != contentTypeBatch) {
		return nil, &unsupportedError{req.Header.Get("Content-Type")}
	}
	body, err := io.ReadAll(http.MaxBytesReader(nil, req.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("read the events: %w", err)
	}
	var events []cloudEvent
	if contentType == contentTypeBatch {
		err = json.Unmarshal(body, &events)
	} else {
		var one cloudEvent
		err = json.Unmarshal(body, &one)
		events = []cloudEvent{one}
	}
	if err != nil {
		return nil, errors.New("the body is not CloudEvents in the JSON format")
	}
	for _, e := range events {
		if e.SpecVersion != "1.0" || e.ID == "" || e.Source == "" || e.Type == "" {
			return nil, errors.New("an event misses specversion 1.0, id, source or type")
		}
	}
	return events, nil
}

// dropCounts are the events of one post left out, by why.
type dropCounts struct {
	// unknownType are of a type the receiver does not know.
	unknownType int
	// unreadable lack a member of their record, or hold one garam would refuse.
	unreadable int
	// unknownWorkspace name no workspace of this release the connector can read or remembers.
	unknownWorkspace int
	// undeclaredBot run a Bot this record did not apply from a garam declaration it holds.
	undeclaredBot int
}

// name answers the events of a known type whose workspace runs a garam-owned Bot of this record, as a
// report carries them, how many it left out, and why a workspace was not read, where one was not.
func (r *Receiver) name(ctx context.Context, events []cloudEvent) ([]connection.UsageEvent, dropCounts, error) {
	out := make([]connection.UsageEvent, 0, len(events))
	var dropped dropCounts
	var (
		mark   uint64
		unread error
	)
	if r.cfg.Pods != nil {
		mark = r.cfg.Pods.mark()
	}
	for _, e := range events {
		item, ok, err := r.item(ctx, e, mark, &dropped)
		if err != nil {
			unread = err
		}
		if ok {
			out = append(out, item)
		}
	}
	return out, dropped, unread
}

// item is e as a report carries it, and false where it is left out: counted in dropped, or answered as an
// error where its workspace was not read.
func (r *Receiver) item(
	ctx context.Context, e cloudEvent, mark uint64, dropped *dropCounts,
) (connection.UsageEvent, bool, error) {
	if e.Type != typeUsage && e.Type != typeLimit {
		dropped.unknownType++
		return connection.UsageEvent{}, false, nil
	}
	var d gatewayData
	if json.Unmarshal(e.Data, &d) != nil || d.Model == "" || d.Secret.Name == "" || e.Time.IsZero() {
		dropped.unreadable++
		return connection.UsageEvent{}, false, nil
	}
	workspace := d.Workspace
	if workspace == "" {
		workspace = e.Subject
	}
	w, ok, err := r.workspaceOf(ctx, workspace, mark)
	if err != nil {
		return connection.UsageEvent{}, false, err
	}
	if !ok {
		dropped.unknownWorkspace++
		return connection.UsageEvent{}, false, nil
	}
	declarationID, uid, ok := r.cfg.Bot(w.BotNamespace, w.BotName)
	if !ok || uid != w.BotUID {
		dropped.undeclaredBot++
		return connection.UsageEvent{}, false, nil
	}
	data := connection.UsageData{DeclarationID: declarationID, Route: d.Secret.Name, Model: d.Model}
	if e.Type == typeUsage {
		data.Requests, data.InputTokens, data.OutputTokens, data.Refused = d.Requests, d.InputTokens, d.OutputTokens, d.Refused
	} else {
		data.Limit, data.RetryAfter = d.Limit, d.RetryAfter
	}
	item := connection.UsageEvent{ID: e.ID, Source: e.Source, Type: e.Type, Time: e.Time.UTC(), Data: data}
	// What garam would refuse is not held: a report carrying it would be refused whole (REP-14).
	if _, err := connection.CheckUsage([]connection.UsageEvent{item}); err != nil {
		dropped.unreadable++
		return connection.UsageEvent{}, false, nil
	}
	return item, true, nil
}

// workspaceOf answers the Bot the workspace runs, which the gateway names by its Pod's UID and may name
// <namespace>/<name>, where the workspace is this release's.
func (r *Receiver) workspaceOf(ctx context.Context, workspace string, mark uint64) (Workspace, bool, error) {
	namespace, name, named := strings.Cut(workspace, "/")
	switch {
	case !named && workspace != "" && r.cfg.Pods != nil:
		return r.cfg.Pods.lookup(ctx, workspace, mark)
	case named && namespace != "" && name != "" && !strings.Contains(name, "/"):
		return r.cfg.Workspace(ctx, namespace, name)
	}
	return Workspace{}, false, nil
}

// serviceAccountPrefix begins the sub of every ServiceAccount token.
const serviceAccountPrefix = "system:serviceaccount:"

// sender verifies the bearer token, a ServiceAccount token the API server signed for the receiver's
// audience, and answers the ServiceAccount it names, <namespace>/<name>, where Senders admits it.
func (r *Receiver) sender(ctx context.Context, header string) (string, error) {
	raw, bearer := strings.CutPrefix(header, "Bearer ")
	if !bearer || raw == "" || len(raw) > maxCredential {
		return "", errors.New("no bearer token")
	}
	token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256, jose.ES256})
	if err != nil || len(token.Headers) != 1 {
		return "", errors.New("not a signed JWT of one signature")
	}
	issuer, err := r.issuerFor(ctx, token.Headers[0].KeyID)
	if err != nil {
		return "", err
	}
	var claims jwt.Claims
	if err := token.Claims(issuer.Keys, &claims); err != nil {
		return "", errors.New("its signature does not verify")
	}
	now := r.cfg.Now()
	expected := jwt.Expected{Issuer: issuer.URL, AnyAudience: jwt.Audience{r.cfg.Audience}, Time: now}
	if err := claims.ValidateWithLeeway(expected, leeway); err != nil {
		return "", err
	}
	switch {
	case len(claims.Audience) != 1:
		return "", errors.New("it names more than one audience")
	case claims.Expiry == nil || claims.IssuedAt == nil:
		return "", errors.New("it carries no exp or no iat")
	case claims.Expiry.Time().Sub(claims.IssuedAt.Time()) > maxLifetime:
		return "", fmt.Errorf("it lives longer than %v", maxLifetime)
	}
	rest, ok := strings.CutPrefix(claims.Subject, serviceAccountPrefix)
	namespace, name, found := strings.Cut(rest, ":")
	if !ok || !found || namespace == "" || name == "" || strings.Contains(name, ":") {
		return "", errors.New("its sub names no ServiceAccount")
	}
	account := namespace + "/" + name
	if !r.senders[account] {
		return "", fmt.Errorf("the ServiceAccount %s is not a sender", account)
	}
	return account, nil
}

// issuerFor answers the issuer, read again where kid names no key held and the last read is old enough.
func (r *Receiver) issuerFor(ctx context.Context, kid string) (bottoken.Issuer, error) {
	r.mu.Lock()
	issuer, readAt := r.issuer, r.readAt
	r.mu.Unlock()
	now := r.cfg.Now()
	stale := now.Sub(readAt) > keysFresh
	unknown := len(issuer.Keys.Key(kid)) == 0 && now.Sub(readAt) > keysRetry
	if issuer.URL != "" && !stale && !unknown {
		return issuer, nil
	}
	read, err, _ := r.reads.Do("keys", func() (any, error) {
		read, err := r.cfg.Keys.Keys(ctx)
		if err != nil {
			return bottoken.Issuer{}, err
		}
		r.mu.Lock()
		r.issuer, r.readAt = read, r.cfg.Now()
		r.mu.Unlock()
		return read, nil
	})
	if err != nil {
		if issuer.URL != "" {
			return issuer, nil
		}
		return bottoken.Issuer{}, fmt.Errorf("read the API server's keys: %w", err)
	}
	return read.(bottoken.Issuer), nil
}

// Senders reads --usage-senders: each <namespace>/<name> once, without blanks, refusing another form.
func Senders(flagValue string) ([]string, error) {
	var out []string
	for s := range strings.SplitSeq(flagValue, ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		namespace, name, found := strings.Cut(s, "/")
		if !found || namespace == "" || name == "" || strings.Contains(name, "/") {
			return nil, fmt.Errorf("%q is not a ServiceAccount <namespace>/<name>", s)
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out, nil
}
