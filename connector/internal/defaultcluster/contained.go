package defaultcluster

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"

	"github.com/garamsh/garam/connector"
	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/report"
	"github.com/garamsh/garam/lib/grn"
)

const kindBot = "Bot"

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
// declarations are applied in a namespace of its own, and a bot's
// process is the workspace provider's machine, which the manager's
// controller makes. No plan caps an organization's bots or sizes their
// machines (ADR-0326).
type Contained struct {
	cluster Cluster
	limits  connector.Limits
	// release is the connector chart's release each namespace is
	// claimed for, so that its manager hosts the namespace's bots once
	// the namespace is made, with no restart (ADR-0313).
	release string

	mu sync.Mutex
	// ensured is the owner each namespace was last made for.
	ensured map[string]string
}

var _ Applier = (*Contained)(nil)

// NewContained answers an applier writing through cluster under
// limits, claiming each namespace it makes for release.
func NewContained(cluster Cluster, limits connector.Limits, release string) *Contained {
	return &Contained{cluster: cluster, limits: limits, release: release,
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
	// The namespace's annotation holds the organization in the one
	// canonical form, whichever the platform wrote.
	organization, err := grn.CanonicalOrganization(instance.Org)
	if err != nil {
		return outcome(declaration.Invalid, "%s", err.Error())
	}
	if err := c.ensure(ctx, namespace, organization); err != nil {
		if errors.Is(err, ErrNamespaceHeld) {
			return outcome(declaration.Conflict, "%s", err.Error())
		}
		return declaration.Outcome{}, err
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
	if err := c.cluster.Put(ctx, namespace, kind, name, marked); err != nil {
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

// ensure makes the organization's namespace and its claim for the
// manager's release, once.
func (c *Contained) ensure(ctx context.Context, namespace, org string) error {
	c.mu.Lock()
	done := c.ensured[namespace] == org
	c.mu.Unlock()
	if done {
		return nil
	}
	if err := c.cluster.EnsureNamespace(ctx, namespace, org); err != nil {
		return err
	}
	if err := c.cluster.EnsureClaim(ctx, namespace, c.release); err != nil {
		return err
	}
	c.mu.Lock()
	c.ensured[namespace] = org
	c.mu.Unlock()
	return nil
}

// forget makes the next Apply make the namespace and its claim again,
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
			Owner: declaration.Controller, Generation: object.Generation,
			Cluster: object.Cluster, DeclarationID: object.DeclarationID,
			Orphaned: &orphaned, Status: nonEmpty(object.Status)})
	}
	return Observation{Namespaces: []string{namespace}, Objects: objects,
		DefinitionsRelease: c.definitionsRelease(ctx)}, nil
}

// declaredKinds are interface 1's kinds a declaration may be of (DECL-7),
// whose definitions' releases REP-12 reports the lowest of.
var declaredKinds = []string{"Bot", "Workspace", "WorkspaceClass", "BotPool"}

// definitionsRelease is the release REP-12 reports, empty where the
// definitions could not all be read: the cluster's release is then
// unknown to garam, and the report goes on without it.
func (c *Contained) definitionsRelease(ctx context.Context) string {
	releases, err := c.cluster.DefinitionReleases(ctx)
	if err != nil {
		return ""
	}
	// A kind left out reads as the empty string, which is no release.
	carried := make([]string, 0, len(declaredKinds))
	for _, kind := range declaredKinds {
		carried = append(carried, releases[kind])
	}
	lowest, _ := connection.DefinitionsRelease(carried)
	return lowest
}

// nonEmpty answers status, or an empty object where it has none.
func nonEmpty(status json.RawMessage) json.RawMessage {
	if len(strings.TrimSpace(string(status))) == 0 {
		return json.RawMessage(`{}`)
	}
	return status
}
