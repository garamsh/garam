package sandboxworkspace

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/util/retry"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// egressPolicies is the EgressPolicy (specs/sandbox-capabilities, sandbox.garam.sh/v1alpha1): what a
// workspace's Pod may reach through the egress gateway, which the sandbox implementation gives the gateway:
// the model providers it uses, by name, the destinations it reaches, whether it reaches the internet, and
// the app connections it uses. Naming a provider opens the gateway's LLM listener for it, and never the
// provider's host, so no provider's host is added to the destinations.
var egressPolicies = schema.GroupVersionResource{Group: "sandbox.garam.sh", Version: "v1alpha1", Resource: "egresspolicies"}

// annotationEgressPolicy is the Pod annotation that names the EgressPolicy of the Pod's namespace its
// workspace leaves by (specs/sandbox-capabilities).
const annotationEgressPolicy = "sandbox.garam.sh/egress-policy"

// routePlaceholder is what a workspace sends in place of route's credential, which the egress gateway
// replaces with the route's key, in the form specs/sandbox-capabilities gives it.
func routePlaceholder(route string) string { return "{sandbox-route:" + route + "}" }

// checkBindings refuses a binding under any placeholder but its route's, as GATE-2 has an implementation
// whose gateway answers a secret at a placeholder of its own do (release 0.17.0): a Sandbox binds the
// cluster's ModelProviders by name alone, and the gateway puts a provider's key in place of that route's
// placeholder and of nothing else.
func checkBindings(spec v1alpha1.Spec) error {
	for _, b := range spec.SecretBindings {
		if b.Placeholder != routePlaceholder(b.Secret) {
			return fmt.Errorf("%w: a binding of %s (GATE-2) names a placeholder other than the route's own",
				v1alpha1.ErrInvalid, b.Secret)
		}
	}

	return nil
}

// boundRoutes are the routes spec's bindings bind, in their order.
func boundRoutes(spec v1alpha1.Spec) []string {
	routes := make([]string, 0, len(spec.SecretBindings))
	for _, b := range spec.SecretBindings {
		routes = append(routes, b.Secret)
	}

	return routes
}

func (p *Provider) policies() dynamic.ResourceInterface {
	return p.dynamic.Resource(egressPolicies).Namespace(p.cfg.Namespace)
}

// Internet is what SetEgress makes of whether a workspace reaches every public address beside the hosts
// its policy names. The zero value is off.
type Internet int

const (
	// InternetOff has the workspace reach the hosts its policy names alone.
	InternetOff Internet = iota
	// InternetOn has it reach every public address besides. It is the caller's to give only where the
	// cluster announces the capability internet-egress.
	InternetOn
	// InternetHeld leaves what the policy holds, for a caller that does not know now.
	InternetHeld
)

// Connection is an app connection a workspace may use: the gateway puts the token its broker obtains in
// place of the connection's placeholder, on a request to one of Hosts below PathPrefix.
type Connection struct {
	Name  string
	Hosts []string
	// PathPrefix narrows the token to the requests whose path it holds. Empty, every path.
	PathPrefix string
}

// Placeholder is what a workspace sends in place of the connection's token. It is no secret.
func (c Connection) Placeholder() string { return routePlaceholder(c.Name) }

// Egress is what a workspace may reach beside its spec's routes and gateway hosts. It is no part of the
// spec, so a change of it writes the workspace's EgressPolicy and leaves its workload running.
type Egress struct {
	// Hosts are the destinations it may reach, each a DNS name with ":<port>" for a port other than 443.
	Hosts []string
	// Internet is whether it reaches every public address besides.
	Internet Internet
	// Connections are the app connections it may use, each of its own name.
	Connections []Connection
}

// ErrNoEgressPolicies is a cluster that holds no EgressPolicy definition, so that a workspace's egress is
// not written.
var ErrNoEgressPolicies = errors.New("the cluster holds no EgressPolicy definition")

// The fields of an EgressPolicy's spec.
const (
	fieldRoutes      = "routes"
	fieldHosts       = "hosts"
	fieldInternet    = "internet"
	fieldConnections = "connections"
)

// maxHost bounds a host of an EgressPolicy, and hostPattern is its form (specs/sandbox-capabilities).
const maxHost = 261

var hostPattern = regexp.MustCompile(
	`^(\*\.)?[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?(\.[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?)*(:[1-9][0-9]{0,4})?$`)

// NamesHost says whether an EgressPolicy can name host. The API server refuses a policy whole for one host
// it cannot, so a caller leaves such a host out.
func NamesHost(host string) bool { return len(host) <= maxHost && hostPattern.MatchString(host) }

// CloseInternet takes the internet off the workspace's EgressPolicy and changes nothing else of it. It reads
// the policy alone, so nothing else that fails keeps a workspace open.
func (p *Provider) CloseInternet(ctx context.Context, name v1alpha1.Name) error {
	return retry.OnError(retry.DefaultRetry, apierrors.IsConflict, func() error {
		held, err := p.policies().Get(ctx, string(name), metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("get the egress policy of %s: %w", name, err)
		}
		closed := held.DeepCopy()
		unstructured.RemoveNestedField(closed.Object, "spec", fieldInternet)

		return p.writePolicy(ctx, held, closed, false)
	})
}

// SetEgress has the workspace's EgressPolicy name egress beside the routes and the gateway hosts of the
// workspace's spec, and writes nothing where it already does. A route of a connection's name is taken off,
// since a name that is both has nothing put in. The running workload is left as it is: the gateway reads the
// policy again.
func (p *Provider) SetEgress(ctx context.Context, name v1alpha1.Name, egress Egress) error {
	sandbox, spec, err := p.record(ctx, name)
	if err != nil {
		return err
	}

	return p.editPolicy(ctx, sandbox, func(policy map[string]any) {
		setList(policy, fieldHosts, union(spec.GatewayHosts, egress.Hosts))
		switch egress.Internet {
		case InternetHeld:
		case InternetOn:
			policy[fieldInternet] = true
		default:
			delete(policy, fieldInternet)
		}
		connections := make([]any, 0, len(egress.Connections))
		for _, c := range egress.Connections {
			connection := map[string]any{"name": c.Name, fieldHosts: anySlice(c.Hosts)}
			if c.PathPrefix != "" {
				connection["pathPrefix"] = c.PathPrefix
			}
			connections = append(connections, connection)
		}
		if len(connections) == 0 {
			delete(policy, fieldConnections)
			return
		}
		policy[fieldConnections] = connections
		routes, _, _ := unstructured.NestedStringSlice(policy, fieldRoutes)
		setList(policy, fieldRoutes, slices.DeleteFunc(routes, func(route string) bool {
			return slices.ContainsFunc(egress.Connections, func(c Connection) bool { return c.Name == route })
		}))
	})
}

// Connections reads the app connections the workspace's EgressPolicy names, and none where it has no
// policy.
func (p *Provider) Connections(ctx context.Context, name v1alpha1.Name) ([]Connection, error) {
	held, err := p.policies().Get(ctx, string(name), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get the egress policy of %s: %w", name, err)
	}
	items, _, err := unstructured.NestedSlice(held.Object, "spec", fieldConnections)
	if err != nil {
		return nil, fmt.Errorf("read the connections of the egress policy of %s: %w", name, err)
	}
	connections := make([]Connection, 0, len(items))
	for _, item := range items {
		c, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("the egress policy of %s holds a connection that is no object", name)
		}
		var connection Connection
		connection.Name, _, _ = unstructured.NestedString(c, "name")
		connection.Hosts, _, _ = unstructured.NestedStringSlice(c, fieldHosts)
		connection.PathPrefix, _, _ = unstructured.NestedString(c, "pathPrefix")
		connections = append(connections, connection)
	}

	return connections, nil
}

// putPolicy has the EgressPolicy of sandbox's workspace name the routes and the gateway hosts of spec in
// place of held's, the spec it was last written for, and keeps what SetEgress wrote.
func (p *Provider) putPolicy(ctx context.Context, sandbox *unstructured.Unstructured, held, spec v1alpha1.Spec) error {
	return p.editPolicy(ctx, sandbox, func(policy map[string]any) {
		policy[fieldRoutes] = anySlice(boundRoutes(spec))
		current, _, _ := unstructured.NestedStringSlice(policy, fieldHosts)
		current = slices.DeleteFunc(current, func(host string) bool { return slices.Contains(held.GatewayHosts, host) })
		setList(policy, fieldHosts, union(spec.GatewayHosts, current))
	})
}

// editPolicy applies edit to the spec of the EgressPolicy of sandbox's name, which the Sandbox owns so
// that deleting it deletes the policy, and deletes the policy where the spec then names nothing. edit is
// applied again to what another writer wrote between the read and the write. A policy another Sandbox
// owned is edited from an empty spec, so nothing it was given reaches this one.
func (p *Provider) editPolicy(ctx context.Context, sandbox *unstructured.Unstructured, edit func(spec map[string]any)) error {
	name := sandbox.GetName()
	again := func(err error) bool { return apierrors.IsConflict(err) || apierrors.IsAlreadyExists(err) }

	return retry.OnError(retry.DefaultRetry, again, func() error {
		policy, err := p.policies().Get(ctx, name, metav1.GetOptions{})
		absent := apierrors.IsNotFound(err)
		if err != nil && !absent {
			return fmt.Errorf("get the egress policy of %s: %w", name, err)
		}
		if absent {
			policy = &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": egressPolicies.GroupVersion().String(), "kind": "EgressPolicy",
			}}
			policy.SetName(name)
			policy.SetNamespace(p.cfg.Namespace)
		}
		before := policy.DeepCopy()
		spec := map[string]any{}
		if ownedBy(policy, sandbox) {
			if held, ok, _ := unstructured.NestedMap(policy.Object, "spec"); ok {
				spec = held
			}
		} else {
			policy.SetOwnerReferences([]metav1.OwnerReference{{
				APIVersion: sandboxes.GroupVersion().String(), Kind: "Sandbox", Name: name, UID: sandbox.GetUID(),
			}})
		}
		edit(spec)
		policy.Object["spec"] = spec

		return p.writePolicy(ctx, before, policy, absent)
	})
}

// writePolicy makes the cluster hold policy, which it held as before or, where absent, did not hold.
func (p *Provider) writePolicy(ctx context.Context, before, policy *unstructured.Unstructured, absent bool) error {
	name := policy.GetName()
	empty := namesNothing(policy)
	switch {
	case absent && empty:
		return nil
	case absent:
		_, err := p.policies().Create(ctx, policy, metav1.CreateOptions{})
		if apierrors.IsNotFound(err) {
			return fmt.Errorf("%w: create the egress policy of %s: %w", ErrNoEgressPolicies, name, err)
		}
		if err != nil {
			return fmt.Errorf("create the egress policy of %s: %w", name, err)
		}
	case empty:
		// What another writer wrote since the read is not deleted with it.
		version := before.GetResourceVersion()
		err := p.policies().Delete(ctx, name, metav1.DeleteOptions{
			Preconditions: &metav1.Preconditions{ResourceVersion: &version},
		})
		if err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("delete the egress policy of %s: %w", name, err)
		}
	case !equality.Semantic.DeepEqual(before.Object, policy.Object):
		if _, err := p.policies().Update(ctx, policy, metav1.UpdateOptions{}); err != nil {
			return fmt.Errorf("update the egress policy of %s: %w", name, err)
		}
	}

	return nil
}

// ownedBy says whether policy names sandbox, and no Sandbox of its name that came before, as its owner.
func ownedBy(policy, sandbox *unstructured.Unstructured) bool {
	return slices.ContainsFunc(policy.GetOwnerReferences(), func(o metav1.OwnerReference) bool {
		return o.Kind == "Sandbox" && o.UID == sandbox.GetUID()
	})
}

// namesNothing says whether policy opens nothing: no route, no host, no connection and no internet.
func namesNothing(policy *unstructured.Unstructured) bool {
	for _, field := range []string{fieldRoutes, fieldHosts, fieldConnections} {
		if held, _, _ := unstructured.NestedSlice(policy.Object, "spec", field); len(held) > 0 {
			return false
		}
	}
	internet, _, _ := unstructured.NestedBool(policy.Object, "spec", fieldInternet)

	return !internet
}

// setList sets spec's field to values, or takes it off where there are none.
func setList(spec map[string]any, field string, values []string) {
	if len(values) == 0 {
		delete(spec, field)
		return
	}
	spec[field] = anySlice(values)
}

// union is a and then the values of b it does not hold, each once.
func union(a, b []string) []string {
	out := make([]string, 0, len(a)+len(b))
	for _, v := range slices.Concat(a, b) {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}

	return out
}

func anySlice(values []string) []any {
	out := make([]any, 0, len(values))
	for _, v := range values {
		out = append(out, v)
	}

	return out
}
