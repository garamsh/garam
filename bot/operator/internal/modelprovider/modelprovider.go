// Package modelprovider reads the cluster's model APIs, the cluster-scoped ModelProvider
// (sandbox.garam.sh/v1alpha1, specs/sandbox-capabilities), by name and never their key: the connector reports
// them to garam as its routes (cluster-connection REP-15) and the agent-sandbox place binds the ones a Bot
// names (operator ADR 0120). It reads them as unstructured objects, by the CRD's field names, so the
// connector pins no module of an implementation's, and never reads where a provider's key is kept.
package modelprovider

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

// list is the list kind of the ModelProvider.
var list = schema.GroupVersionKind{Group: "sandbox.garam.sh", Version: "v1alpha1", Kind: "ModelProviderList"}

// conditionReady is a ModelProvider's condition the sandbox implementation writes (specs/sandbox-capabilities).
const conditionReady = "Ready"

// ErrUnreadable is a cluster whose model providers the connector may not list, or that holds no
// ModelProvider definition: they are not known, which is not the same as none.
var ErrUnreadable = errors.New("the cluster's ModelProviders cannot be listed")

// Placeholder is what a workspace sends in place of the provider's key, which the egress gateway's LLM
// listener replaces with the key itself, in the form specs/sandbox-capabilities gives it. It is no secret.
func Placeholder(provider string) string { return "{sandbox-route:" + provider + "}" }

// List reads every model provider of the cluster from reader, ordered by name, as a report carries it.
func List(ctx context.Context, reader client.Reader) ([]connection.Route, error) {
	items := &unstructured.UnstructuredList{}
	items.SetGroupVersionKind(list)
	err := reader.List(ctx, items)
	switch {
	case apierrors.IsForbidden(err), apierrors.IsNotFound(err), meta.IsNoMatchError(err):
		return nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	case err != nil:
		return nil, fmt.Errorf("list the ModelProviders: %w", err)
	}
	routes := make([]connection.Route, 0, len(items.Items))
	for i := range items.Items {
		routes = append(routes, routeOf(&items.Items[i]))
	}
	slices.SortFunc(routes, func(a, b connection.Route) int { return cmp.Compare(a.Name, b.Name) })
	return routes, nil
}

// routeOf is item as a report carries it: its name, its one host, its model API and its Ready condition.
// A field of another shape than the CRD's is read as absent.
func routeOf(item *unstructured.Unstructured) connection.Route {
	hosts := []string{}
	if host, _, _ := unstructured.NestedString(item.Object, "spec", "host"); host != "" {
		hosts = append(hosts, host)
	}
	provider, _, _ := unstructured.NestedString(item.Object, "spec", "provider")
	models, _, _ := unstructured.NestedStringSlice(item.Object, "spec", "allowedModels")
	if models == nil {
		models = []string{}
	}
	return connection.Route{
		Name: item.GetName(), Hosts: hosts,
		LLM:   &connection.RouteLLM{Provider: provider, AllowedModels: models},
		Ready: readyOf(item),
	}
}

// readyOf is item's Ready condition, Unknown where nothing wrote it yet.
func readyOf(item *unstructured.Unstructured) connection.RouteReady {
	conditions, _, _ := unstructured.NestedSlice(item.Object, "status", "conditions")
	for _, c := range conditions {
		condition, ok := c.(map[string]any)
		if !ok || condition["type"] != conditionReady {
			continue
		}
		status, _ := condition["status"].(string)
		if status != string(metav1.ConditionTrue) && status != string(metav1.ConditionFalse) {
			break
		}
		reason, _ := condition["reason"].(string)
		message, _ := condition["message"].(string)
		return connection.RouteReady{Status: status, Reason: reason, Message: message}
	}
	return connection.RouteReady{Status: connection.RouteReadyUnknown}
}
