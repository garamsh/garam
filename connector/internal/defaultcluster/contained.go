package defaultcluster

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"k8s.io/apimachinery/pkg/api/resource"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/connector"
	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/report"
	"github.com/garamsh/garam/lib/grn"
)

const (
	// quotaBots and quotaStorage are the ResourceQuota's hard limits:
	// the count of Bot objects, and the storage the cap's machines add
	// up to (ADR-0246 decision 5).
	quotaBots    = "count/bots.bot.garam.sh"
	quotaStorage = "requests.storage"
	kindBot      = "Bot"
)

var (
	// errPods is why a BotPool, and a Bot naming one, are refused: no
	// pod runs a user's code (ADR-0246 decision 4).
	errPods = "a pod does not run a bot on the default cluster; its process runs in a machine"
)

// NamespaceOf answers the namespace of the organization: the rule
// garam's declarations for the organization's default instance carry
// (grn.NamespaceOf), which the platform writes by too.
func NamespaceOf(org string) (string, error) {
	return grn.NamespaceOf(org)
}

// Contained is the Applier of the default cluster: each organization's
// declarations are applied in a namespace of its own, under a quota at
// its plan's cap, and a bot's process is the workspace provider's
// machine, which the manager's controller makes.
type Contained struct {
	cluster Cluster
	limits  connector.Limits
	// noCountCheck turns off the connector's own check of the plan's
	// cap, so that a test shows the quota refuses alone.
	noCountCheck bool

	mu sync.Mutex
	// ensured is the quota each namespace was last made with.
	ensured map[string]string
}

var _ Applier = (*Contained)(nil)

// NewContained answers an applier writing through cluster under
// limits.
func NewContained(cluster Cluster, limits connector.Limits) *Contained {
	return &Contained{cluster: cluster, limits: limits,
		ensured: map[string]string{}}
}

// Apply implements Applier.
func (c *Contained) Apply(ctx context.Context, instance Instance,
	change declaration.Change) (declaration.Outcome, error) {
	outcome := func(result declaration.Result, format string,
		args ...any) (declaration.Outcome, error) {
		return declaration.Outcome{Generation: change.Generation, Result: result,
			Message: fmt.Sprintf(format, args...)}, nil
	}
	namespace, err := NamespaceOf(instance.Org)
	if err != nil {
		return outcome(declaration.Invalid, "%s", err.Error())
	}
	kind, named, name, err := declaration.Admit(change.Object)
	if err != nil {
		return outcome(declaration.Invalid, "%s", err.Error())
	}
	if named != namespace {
		return outcome(declaration.Conflict, "the declaration names the "+
			"namespace %q; this instance's owner applies only in %q",
			named, namespace)
	}
	if reason := c.refusal(kind, change.Object); reason != "" {
		return outcome(declaration.Refused, "%s", reason)
	}
	plan := c.limits.PlanOf(instance.Org)
	// The namespace's annotation holds the owner, an organization or a
	// person, in the one canonical form, whichever the platform wrote.
	organization, err := grn.CanonicalOwner(instance.Org)
	if err != nil {
		return outcome(declaration.Invalid, "%s", err.Error())
	}
	if err := c.ensure(ctx, namespace, organization, plan); err != nil {
		if errors.Is(err, ErrNamespaceHeld) {
			return outcome(declaration.Conflict, "%s", err.Error())
		}
		return declaration.Outcome{}, err
	}
	if kind == kindBot && !c.noCountCheck {
		stored, err := c.cluster.List(ctx, namespace)
		if err != nil {
			return declaration.Outcome{}, err
		}
		if reason := capReached(stored, name, plan.ConcurrentBots); reason != "" {
			return outcome(declaration.Refused, "%s", reason)
		}
	}
	object := change.Object
	if kind == kindBot {
		var reason string
		if object, reason, err = bindModelKey(object, instance.Org); err != nil {
			return outcome(declaration.Invalid, "%s", err.Error())
		}
		if reason != "" {
			return outcome(declaration.Refused, "%s", reason)
		}
	}
	marked, err := declaration.Mark(object, declaration.Marker{
		Record: instance.GRN, ID: change.ID, Generation: change.Generation})
	if err != nil {
		return outcome(declaration.Invalid, "%s", err.Error())
	}
	switch err := c.cluster.Put(ctx, namespace, kind, name, marked); {
	case errors.Is(err, ErrQuota):
		return outcome(declaration.Refused, "the organization's plan admits "+
			"%d concurrent bots and the namespace's quota refuses another",
			plan.ConcurrentBots)
	case err != nil:
		c.forget(namespace)
		return declaration.Outcome{}, err
	}
	return outcome(declaration.Applied, "")
}

// refusal says why the connector will not carry the declaration out on
// this cluster, or answers empty.
func (c *Contained) refusal(kind string, object json.RawMessage) string {
	var parsed struct {
		Spec struct {
			Pool     string `json:"pool"`
			Provider string `json:"provider"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(object, &parsed); err != nil {
		return ""
	}
	switch {
	case kind == "BotPool", kind == kindBot && parsed.Spec.Pool != "":
		return errPods
	case kind == "WorkspaceClass" && parsed.Spec.Provider != c.limits.WorkspaceProvider:
		return fmt.Sprintf("the workspace provider %q cannot host a bot's "+
			"process here; only %q does", parsed.Spec.Provider,
			c.limits.WorkspaceProvider)
	}
	return ""
}

// capReached says the plan's cap is reached where the namespace holds
// that many Bots and name is not one of them.
func capReached(stored []Stored, name string, limit int64) string {
	var count int64
	for _, object := range stored {
		if object.Kind != kindBot {
			continue
		}
		if object.Name == name {
			return ""
		}
		count++
	}
	if count >= limit {
		return fmt.Sprintf("the organization's plan admits %d concurrent "+
			"bots and the namespace holds %d", limit, count)
	}
	return ""
}

// ensure makes the organization's namespace and its quota, once for
// each plan the organization holds.
func (c *Contained) ensure(ctx context.Context, namespace, org string,
	plan connector.Plan) error {
	bots := *resource.NewQuantity(plan.ConcurrentBots, resource.DecimalSI)
	hard := map[string]resource.Quantity{quotaBots: bots}
	storage := *resource.NewQuantity(plan.Disk.Value()*plan.ConcurrentBots,
		resource.BinarySI)
	hard[quotaStorage] = storage
	key := org + "|" + bots.String() + "|" + storage.String()
	c.mu.Lock()
	done := c.ensured[namespace] == key
	c.mu.Unlock()
	if done {
		return nil
	}
	if err := c.cluster.EnsureNamespace(ctx, namespace, org); err != nil {
		return err
	}
	if err := c.cluster.EnsureQuota(ctx, namespace, hard); err != nil {
		return err
	}
	c.mu.Lock()
	c.ensured[namespace] = key
	c.mu.Unlock()
	return nil
}

// forget makes the next Apply make the namespace and its quota again,
// since a write that failed may have found them gone.
func (c *Contained) forget(namespace string) {
	c.mu.Lock()
	delete(c.ensured, namespace)
	c.mu.Unlock()
}

// Delete implements Applier: it deletes the objects the declaration id
// made in the instance's namespace.
func (c *Contained) Delete(ctx context.Context, instance Instance, id string) error {
	namespace, err := NamespaceOf(instance.Org)
	if err != nil {
		return nil
	}
	stored, err := c.cluster.List(ctx, namespace)
	if err != nil {
		return err
	}
	for _, object := range stored {
		if object.DeclarationID != id || object.Cluster != instance.GRN {
			continue
		}
		if err := c.cluster.Delete(ctx, namespace, object.Kind, object.Name); err != nil {
			return err
		}
	}
	return nil
}

// Observe implements Applier: the organization's namespace and the
// objects of it that this instance applied.
func (c *Contained) Observe(ctx context.Context, instance Instance) (Observation, error) {
	namespace, err := NamespaceOf(instance.Org)
	if err != nil {
		return Observation{}, nil
	}
	stored, err := c.cluster.List(ctx, namespace)
	if err != nil {
		return Observation{}, err
	}
	objects := []report.ReportedObject{}
	for _, object := range stored {
		if object.Cluster != instance.GRN {
			continue
		}
		orphaned := false
		objects = append(objects, report.ReportedObject{
			APIVersion: object.APIVersion, Kind: object.Kind,
			Namespace: namespace, Name: object.Name, UID: object.UID,
			Owner: string(declared.OwnerGaram), Generation: object.Generation,
			Cluster: object.Cluster, DeclarationID: object.DeclarationID,
			Orphaned: &orphaned, Status: nonEmpty(object.Status)})
	}
	return Observation{Namespaces: []string{namespace}, Objects: objects}, nil
}

// nonEmpty answers status, or an empty object where it has none.
func nonEmpty(status json.RawMessage) json.RawMessage {
	if len(strings.TrimSpace(string(status))) == 0 {
		return json.RawMessage(`{}`)
	}
	return status
}
