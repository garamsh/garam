package place

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/lib/grn"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// unknown is how an open enumeration's value this client does not
// know is read (VER-5).
const unknown = "unknown"

// Fault is what is wrong with a Bot that needs the person.
type Fault string

// The faults. NoFault is a Bot that is paused or needs nothing.
const (
	NoFault      Fault = ""
	Unresponsive Fault = "unresponsive"
	FailedStart  Fault = "failed"
)

// ReasonBotInvalid is the Available reason of a Bot whose object is not
// valid, one of the two a FailedStart is read from.
const ReasonBotInvalid = "BotInvalid"

// faultOf reads a Bot's fault. A pause the person set outranks it.
func faultOf(stopped bool, available *Availability) Fault {
	if stopped || available == nil || available.Status == "True" {
		return NoFault
	}
	switch available.Reason {
	case "Unresponsive":
		return Unresponsive
	case "Failed", ReasonBotInvalid:
		return FailedStart
	}
	return NoFault
}

// Held is what the place says of an object it holds (OBJ-1).
type Held struct {
	// Owner is cluster for the place's own object, and otherwise the
	// controller binding that writes it.
	Owner string `json:"owner"`
	// Origin is api, file or unknown. A file's object is read-only.
	Origin v1alpha1.Origin `json:"origin"`
	// Revision is what a Replace names.
	Revision string `json:"revision"`
}

// heldOf reads an entry's Held, with an origin it does not know read as
// unknown (VER-5).
func heldOf(e v1alpha1.Entry) Held {
	origin := e.Origin
	switch origin {
	case v1alpha1.OriginAPI, v1alpha1.OriginFile:
	default:
		origin = unknown
	}
	return Held{Owner: e.Owner, Origin: origin, Revision: e.Revision}
}

// WorkspaceClass is one WorkspaceClass of the place.
type WorkspaceClass struct {
	Name string `json:"name"`
	Held
	Spec v1alpha1.WorkspaceClassSpec `json:"spec"`
}

// Bot is one Bot of the place, as far as a list shows it.
type Bot struct {
	Name string `json:"name"`
	Held
	Role string `json:"role"`
	// Harness is the engine the Bot declares, and Model its model, empty
	// where the engine chooses.
	Harness string `json:"harness"`
	Model   string `json:"model"`
	Stopped bool   `json:"stopped"`
	// Stopping says a stop after the current task is pending.
	Stopping bool `json:"stopping"`
	// Activity is the Bot's task in hand and its finished ones.
	Activity v1alpha1.Activity `json:"activity"`
	// Available is the daemon's Available condition (DMN-2), nil where
	// the entry carries none.
	Available *Availability `json:"available,omitempty"`
	// Fault is read from Stopped and Available.
	Fault Fault `json:"fault"`
	// KeySpent says the Bot has no tokens of its model key left for the
	// day, which the hub knows and the daemon does not.
	KeySpent bool `json:"keySpent,omitempty"`
	// Garam names the garam declaration a Bot garam applied comes from,
	// nil for the place's own Bot.
	Garam *GaramBot `json:"garam,omitempty"`
	// Identity is the daemon's for the Bot (OBJ-12), empty where it
	// gives none.
	Identity string `json:"-"`
}

// GaramBot names a Bot's declaration at garam: the organization and
// the declaration's identifier, which garam's bot routes take.
type GaramBot struct {
	Org string `json:"org"`
	ID  string `json:"id"`
}

// garamBotOf reads the garam declaration an object's ownership
// marker names: a Bot of garam's controller binding, whose source is
// the bot's GRN at garam, grn:<org>/iam/bot/<declaration id>. It is nil
// where another controller or the place owns the Bot, or the marker
// does not read.
func garamBotOf(meta *metav1.ObjectMeta) *GaramBot {
	management, err := declared.ManagementOf(meta)
	if err != nil || management.Controller() != garamBinding {
		return nil
	}
	source, ok := management.Source()
	if !ok {
		return nil
	}
	bot, err := grn.Parse(source.Record)
	if err != nil || bot.Service != "iam" || bot.ServiceType != "bot" || bot.Ancestors != "" {
		return nil
	}
	return &GaramBot{Org: bot.Organization, ID: bot.Identifier}
}

// garamBinding is the controller binding garam's connector names in
// interface 1's bot.garam.sh/managed-by.
const garamBinding = "garam"

// Availability says whether a Bot can take a message, and why not.
// Reason is open (VER-2): a reader that does not know it uses Status.
type Availability struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
	// Since is when Status last changed.
	Since time.Time `json:"since"`
	// Message is the daemon's words for the reason, such as "auth
	// exhausted, resumes 15:04" (ACCT-1), empty where it gives none.
	Message string `json:"message,omitempty"`
}

// View is what a watch holds of the place: the place as it was read
// last and its objects, by "<kind>/<name>".
type View struct {
	mu      sync.Mutex
	place   v1alpha1.Place
	objects map[string]v1alpha1.Entry
}

// Place is the place as the watch read it last.
func (v *View) Place() v1alpha1.Place {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.place
}

// Objects are the objects the watch holds, by "<kind>/<name>".
func (v *View) Objects() map[string]v1alpha1.Entry {
	v.mu.Lock()
	defer v.mu.Unlock()
	objects := make(map[string]v1alpha1.Entry, len(v.objects))
	for k, e := range v.objects {
		objects[k] = e
	}
	return objects
}

// Bots are the place's Bots, by name.
func (v *View) Bots() []Bot {
	return botsOf(v.Objects())
}

func botsOf(objects map[string]v1alpha1.Entry) []Bot {
	bots := []Bot{}
	for _, e := range objects {
		if _, side := sideOf(e); side {
			continue
		}
		if bot, ok := botOf(e); ok {
			bots = append(bots, bot)
		}
	}
	sort.Slice(bots, func(i, j int) bool { return bots[i].Name < bots[j].Name })
	return bots
}

// botOf reads an entry as a Bot, and says whether it is one.
func botOf(e v1alpha1.Entry) (Bot, bool) {
	var object struct {
		Kind     string            `json:"kind"`
		Metadata metav1.ObjectMeta `json:"metadata"`
		Spec     struct {
			Persona struct {
				Role string `json:"role"`
			} `json:"persona"`
			Agent struct {
				Harness string `json:"harness"`
				Model   string `json:"model"`
			} `json:"agent"`
		} `json:"spec"`
		Status struct {
			Conditions []struct {
				Type               string    `json:"type"`
				Status             string    `json:"status"`
				Reason             string    `json:"reason"`
				Message            string    `json:"message"`
				LastTransitionTime time.Time `json:"lastTransitionTime"`
			} `json:"conditions"`
		} `json:"status"`
	}
	if json.Unmarshal(e.Object, &object) != nil || object.Kind != v1alpha1.KindBot || object.Metadata.Name == "" {
		return Bot{}, false
	}
	var available *Availability
	for _, c := range object.Status.Conditions {
		if c.Type == v1alpha1.ConditionAvailable {
			available = &Availability{Status: c.Status, Reason: c.Reason, Since: c.LastTransitionTime, Message: c.Message}
		}
	}
	return Bot{
		Name:      object.Metadata.Name,
		Held:      heldOf(e),
		Role:      object.Spec.Persona.Role,
		Harness:   object.Spec.Agent.Harness,
		Model:     object.Spec.Agent.Model,
		Stopped:   e.Stopped,
		Stopping:  e.Stopping,
		Activity:  activityOf(e.Activity),
		Available: available,
		Fault:     faultOf(e.Stopped, available),
		Garam:     garamBotOf(&object.Metadata),
		Identity:  e.Identity,
	}, true
}

// activityOf is a copy of a Bot's activity, with an outcome or an item's
// state it does not know read as unknown (VER-5), and no finished task as
// an empty list. No item, as a daemon before release 0.19.0 answers, is
// none (ACT-9).
func activityOf(a *v1alpha1.Activity) v1alpha1.Activity {
	activity := v1alpha1.Activity{Finished: []v1alpha1.FinishedTask{}}
	if a == nil {
		return activity
	}
	activity.Current = a.Current
	for _, task := range a.Finished {
		task.Outcome = outcomeOf(task.Outcome)
		activity.Finished = append(activity.Finished, task)
	}
	for _, item := range a.Items {
		if item.State != v1alpha1.ItemRunning {
			item.State = outcomeOf(item.State)
		}
		item.Steps = slices.Clone(item.Steps)
		activity.Items = append(activity.Items, item)
	}
	return activity
}

// outcomeOf is outcome where the daemon's release names it, and unknown
// otherwise (ACT-4, VER-5).
func outcomeOf(outcome string) string {
	switch outcome {
	case v1alpha1.OutcomeDone, v1alpha1.OutcomeFailed, v1alpha1.OutcomeCancelled:
		return outcome
	}
	return unknown
}

// Bots reads the place's Bots once, after discovery.
func (c *Client) Bots(ctx context.Context) ([]Bot, error) {
	objects, err := c.list(ctx, v1alpha1.KindBot)
	if err != nil {
		return nil, err
	}
	return botsOf(objects), nil
}

// ChatBot is a side Bot that holds a further chat of the owner's Bot Of.
type ChatBot struct {
	Of    string `json:"of"`
	State Bot    `json:"state"`
}

// BotsAndChats reads the place once, as Bots does, and with them the side
// Bots that hold further chats, by name.
func (c *Client) BotsAndChats(ctx context.Context) ([]Bot, map[string]ChatBot, error) {
	objects, err := c.list(ctx, v1alpha1.KindBot)
	if err != nil {
		return nil, nil, err
	}
	chats := map[string]ChatBot{}
	for _, e := range objects {
		if side, ok := sideOf(e); ok && side.Kind == SideChat {
			if bot, ok := botOf(e); ok {
				chats[bot.Name] = ChatBot{Of: side.Of, State: bot}
			}
		}
	}
	return botsOf(objects), chats, nil
}

// WorkspaceClasses reads the place's WorkspaceClasses once, after
// discovery, by name.
func (c *Client) WorkspaceClasses(ctx context.Context) ([]WorkspaceClass, error) {
	objects, err := c.list(ctx, v1alpha1.KindWorkspaceClass)
	if err != nil {
		return nil, err
	}
	classes := []WorkspaceClass{}
	for _, e := range objects {
		var class v1alpha1.WorkspaceClass
		if json.Unmarshal(e.Object, &class) != nil || class.Kind != v1alpha1.KindWorkspaceClass {
			continue
		}
		classes = append(classes, WorkspaceClass{Name: class.Name, Held: heldOf(e), Spec: class.Spec})
	}
	sort.Slice(classes, func(i, j int) bool { return classes[i].Name < classes[j].Name })
	return classes, nil
}

// list reads the place's objects of kind, by "<kind>/<name>".
func (c *Client) list(ctx context.Context, kind string) (map[string]v1alpha1.Entry, error) {
	if err := c.Check(ctx); err != nil {
		return nil, err
	}
	path := v1alpha1.Prefix + "/objects/" + kind
	a, err := send(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if a.status != http.StatusOK {
		return nil, a.failure(http.MethodGet, path)
	}
	var list v1alpha1.List[v1alpha1.Entry]
	if err := json.Unmarshal(a.body, &list); err != nil {
		return nil, err
	}
	objects := make(map[string]v1alpha1.Entry, len(list.Items))
	for _, e := range list.Items {
		if key, ok := keyOf(e); ok {
			objects[key] = e
		}
	}
	return objects, nil
}

// Watch reads the place and follows its changes until ctx ends. It
// returns at once, before it has read anything.
func (c *Client) Watch(ctx context.Context) *View {
	v := &View{objects: map[string]v1alpha1.Entry{}}
	go c.follow(ctx, v)
	return v
}

// follow reads discovery, then the state, then changes from the
// state's cursor (WATCH-1, WATCH-4).
func (c *Client) follow(ctx context.Context, v *View) {
	backoff := firstBackoff
	// wait is the wait after a failure (T-9): a Retry-After where the
	// daemon gave one with 429 or 503, otherwise the backoff, doubling.
	wait := func(a answer) error {
		if a.retryAfter > 0 && (a.status == http.StatusTooManyRequests || a.status == http.StatusServiceUnavailable) {
			return c.sleep(ctx, a.retryAfter)
		}
		d := backoff
		backoff = min(2*backoff, lastBackoff)
		return c.sleep(ctx, d)
	}
	discovered, cursor := false, ""
	for ctx.Err() == nil {
		if !discovered {
			if err := c.Check(ctx); err != nil {
				if wait(answer{}) != nil {
					return
				}
				continue
			}
			discovered = true
		}
		if cursor == "" {
			a, err := send(ctx, http.MethodGet, v1alpha1.Prefix+"/state", nil)
			var state v1alpha1.State
			if err != nil || a.status != http.StatusOK || json.Unmarshal(a.body, &state) != nil {
				if wait(a) != nil {
					return
				}
				continue
			}
			v.reset(state)
			cursor, backoff = state.Cursor, firstBackoff
			continue
		}
		a, err := send(ctx, http.MethodGet, v1alpha1.Prefix+"/changes", url.Values{"after": {cursor}})
		var changes v1alpha1.Changes
		switch {
		case err == nil && a.status == http.StatusGone:
			// CLI-3: the expired cursor is never sent again.
			cursor = ""
		case err == nil && a.status == http.StatusOK && json.Unmarshal(a.body, &changes) == nil:
			// CLI-4: the next request goes at once.
			v.apply(changes.Changes)
			cursor, backoff = changes.Cursor, firstBackoff
		default:
			if wait(a) != nil {
				return
			}
		}
	}
}

// reset replaces the view with state.
func (v *View) reset(state v1alpha1.State) {
	objects := make(map[string]v1alpha1.Entry, len(state.Objects))
	for _, e := range state.Objects {
		if key, ok := keyOf(e); ok {
			objects[key] = normaliseEntry(e)
		}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.place, v.objects = normalise(state.Place), objects
}

// apply applies changes and skips a type it does not hold (CLI-2).
func (v *View) apply(changes []v1alpha1.Change) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, change := range changes {
		switch change.Type {
		case v1alpha1.ChangePlace:
			var p v1alpha1.Place
			if !change.Deleted && json.Unmarshal(change.Value, &p) == nil {
				v.place = normalise(p)
			}
		case v1alpha1.ChangeObject:
			var e v1alpha1.Entry
			switch {
			case change.Deleted:
				delete(v.objects, change.Key)
			case json.Unmarshal(change.Value, &e) == nil:
				v.objects[change.Key] = normaliseEntry(e)
			}
		}
	}
}

// keyOf is an entry's key, "<kind>/<name>".
func keyOf(e v1alpha1.Entry) (string, bool) {
	var object struct {
		Kind     string `json:"kind"`
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
	}
	if json.Unmarshal(e.Object, &object) != nil || object.Kind == "" || object.Metadata.Name == "" {
		return "", false
	}
	return object.Kind + "/" + object.Metadata.Name, true
}

// normalise reads an enumeration's value it does not know as unknown
// rather than as a value it does (VER-5).
func normalise(p v1alpha1.Place) v1alpha1.Place {
	switch p.Kind {
	case v1alpha1.PlacePC:
	default:
		p.Kind = unknown
	}
	switch p.Host.State {
	case v1alpha1.HostStarting, v1alpha1.HostRunning, v1alpha1.HostStopped, v1alpha1.HostFailed:
	default:
		p.Host.State = unknown
	}
	return p
}

// normaliseEntry reads an open enumeration's unknown value as unknown
// rather than as a value it does (VER-5).
func normaliseEntry(e v1alpha1.Entry) v1alpha1.Entry {
	switch e.AuthKind {
	case "", v1alpha1.AuthKindSubscription, v1alpha1.AuthKindAPIKey:
	default:
		e.AuthKind = unknown
	}
	return e
}
