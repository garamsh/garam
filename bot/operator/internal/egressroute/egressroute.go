// Package egressroute reads the cluster's model and API routes, the cluster-scoped EgressRoute
// (sandbox.garam.sh/v1alpha1, specs/sandbox-capabilities), by name and never their key: the connector reports them to
// garam (cluster-connection REP-15) and the agent-sandbox place binds the ones a Bot names (operator
// ADR 0120). It reads them as unstructured objects, by the CRD's field names, so the connector pins no
// module of an implementation's, and never reads a route's secret: it reads only whether a route is backed
// by a connection, which a service route of a Bot must be (bot ADR 0108).
package egressroute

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

// list is the list kind of the EgressRoute.
var list = schema.GroupVersionKind{Group: "sandbox.garam.sh", Version: "v1alpha1", Kind: "EgressRouteList"}

// conditionReady is an EgressRoute's condition the sandbox implementation writes (specs/sandbox-capabilities).
const conditionReady = "Ready"

// ErrUnreadable is a cluster whose routes the connector may not list, or that holds no EgressRoute
// definition: its routes are not known, which is not the same as none.
var ErrUnreadable = errors.New("the cluster's EgressRoutes cannot be listed")

// Placeholder is what a workspace sends in place of the route's credential, which the egress gateway
// replaces with the route's own key, in the form specs/sandbox-capabilities gives it. It is no secret.
func Placeholder(route string) string { return "{sandbox-route:" + route + "}" }

// List reads every route of the cluster from reader, ordered by name, as a report carries it.
func List(ctx context.Context, reader client.Reader) ([]connection.Route, error) {
	items := &unstructured.UnstructuredList{}
	items.SetGroupVersionKind(list)
	err := reader.List(ctx, items)
	switch {
	case apierrors.IsForbidden(err), apierrors.IsNotFound(err), meta.IsNoMatchError(err):
		return nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	case err != nil:
		return nil, fmt.Errorf("list the EgressRoutes: %w", err)
	}
	routes := make([]connection.Route, 0, len(items.Items))
	for i := range items.Items {
		routes = append(routes, routeOf(&items.Items[i]))
	}
	slices.SortFunc(routes, func(a, b connection.Route) int { return cmp.Compare(a.Name, b.Name) })
	return routes, nil
}

// routeOf is item as a report carries it: its name, hosts, model API and Ready condition. A field of
// another shape than the CRD's is read as absent.
func routeOf(item *unstructured.Unstructured) connection.Route {
	hosts, _, _ := unstructured.NestedStringSlice(item.Object, "spec", "hosts")
	if hosts == nil {
		hosts = []string{}
	}
	route := connection.Route{Name: item.GetName(), Hosts: hosts,
		Ready: connection.RouteReady{Status: connection.RouteReadyUnknown}}
	if llm, found, _ := unstructured.NestedMap(item.Object, "spec", "llm"); found {
		provider, _, _ := unstructured.NestedString(llm, "provider")
		models, _, _ := unstructured.NestedStringSlice(llm, "allowedModels")
		if models == nil {
			models = []string{}
		}
		route.LLM = &connection.RouteLLM{Provider: provider, AllowedModels: models}
	}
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
		route.Ready = connection.RouteReady{Status: status, Reason: reason, Message: message}
		break
	}
	return route
}

// ConnectionRoutes reads the names of the cluster's routes from reader that are backed by a connection
// of the cluster's token broker, which are no model routes: the routes whose token the broker obtains
// for the bot the workspace acts for, so one route serves every bot with its own token. A route that
// holds a Secret instead carries one key for every bot, and is not one of them. A route that is not
// Ready is named too: its binding is kept through a brief NotReady, so the workload is not replaced.
func ConnectionRoutes(ctx context.Context, reader client.Reader) ([]string, error) {
	items := &unstructured.UnstructuredList{}
	items.SetGroupVersionKind(list)
	err := reader.List(ctx, items)
	switch {
	case apierrors.IsForbidden(err), apierrors.IsNotFound(err), meta.IsNoMatchError(err):
		return nil, fmt.Errorf("%w: %w", ErrUnreadable, err)
	case err != nil:
		return nil, fmt.Errorf("list the EgressRoutes: %w", err)
	}
	var names []string
	for i := range items.Items {
		item := &items.Items[i]
		backing, _, _ := unstructured.NestedString(item.Object, "spec", "connection")
		_, model, _ := unstructured.NestedMap(item.Object, "spec", "llm")
		if backing != "" && !model {
			names = append(names, item.GetName())
		}
	}
	slices.Sort(names)
	return names, nil
}
