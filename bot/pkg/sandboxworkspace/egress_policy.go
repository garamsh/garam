package sandboxworkspace

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// egressPolicies is the EgressPolicy (garamsh/sandbox-capabilities, sandbox.garam.sh/v1alpha1): the routes a
// workspace's Pod may use, by name, and the host:port destinations it may CONNECT to through the egress
// gateway, which the sandbox implementation gives the gateway.
var egressPolicies = schema.GroupVersionResource{Group: "sandbox.garam.sh", Version: "v1alpha1", Resource: "egresspolicies"}

// annotationEgressPolicy is the Pod annotation that names the EgressPolicy of the Pod's namespace its
// workspace leaves by (garamsh/sandbox-capabilities).
const annotationEgressPolicy = "sandbox.garam.sh/egress-policy"

// routePlaceholder is what a workspace sends in place of route's credential, which the egress gateway
// replaces with the route's key, in the form garamsh/sandbox-capabilities gives it.
func routePlaceholder(route string) string { return "{sandbox-route:" + route + "}" }

// checkBindings refuses a binding under any placeholder but its route's, as GATE-2 has an implementation
// whose gateway answers a secret at a placeholder of its own do (release 0.17.0): a Sandbox binds the
// cluster's EgressRoutes by name alone, and the gateway puts a route's key in place of that route's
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

// policySpec is the spec of an EgressPolicy: the routes it names and the host:port destinations the
// gateway lets a workspace CONNECT to (GATE-1), the latter absent where there are none.
func policySpec(routes, hosts []string) map[string]any {
	spec := map[string]any{"routes": anySlice(routes)}
	if len(hosts) > 0 {
		spec["hosts"] = anySlice(hosts)
	}

	return spec
}

// putPolicy makes the EgressPolicy of sandbox's name name routes and hosts, owned by the Sandbox so that
// deleting the Sandbox deletes it, and deletes it where both are empty.
func (p *Provider) putPolicy(ctx context.Context, sandbox *unstructured.Unstructured, routes, hosts []string) error {
	name := sandbox.GetName()
	empty := len(routes) == 0 && len(hosts) == 0
	held, err := p.policies().Get(ctx, name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err) && empty:
		return nil
	case apierrors.IsNotFound(err):
		policy := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": egressPolicies.GroupVersion().String(),
			"kind":       "EgressPolicy",
			"spec":       policySpec(routes, hosts),
		}}
		policy.SetName(name)
		policy.SetNamespace(p.cfg.Namespace)
		policy.SetOwnerReferences([]metav1.OwnerReference{{
			APIVersion: sandboxes.GroupVersion().String(), Kind: "Sandbox", Name: name, UID: sandbox.GetUID(),
		}})
		if _, err := p.policies().Create(ctx, policy, metav1.CreateOptions{}); err != nil {
			return fmt.Errorf("create the egress policy of %s: %w", name, err)
		}

		return nil
	case err != nil:
		return fmt.Errorf("get the egress policy of %s: %w", name, err)
	case empty:
		if err := p.policies().Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("delete the egress policy of %s: %w", name, err)
		}

		return nil
	}
	if err := unstructured.SetNestedMap(held.Object, policySpec(routes, hosts), "spec"); err != nil {
		return fmt.Errorf("set the spec of the egress policy of %s: %w", name, err)
	}
	if _, err := p.policies().Update(ctx, held, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("update the egress policy of %s: %w", name, err)
	}

	return nil
}

func anySlice(values []string) []any {
	out := make([]any, 0, len(values))
	for _, v := range values {
		out = append(out, v)
	}

	return out
}
