// Package kube is the declaration domain's Objects over a Kubernetes API server: reads from a cache of
// the watched namespaces alone, a pass's claims read live, and writes under one field manager.
package kube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	coordinationv1 "k8s.io/api/coordination/v1"
	nodev1 "k8s.io/api/node/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/sets"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	toolscache "k8s.io/client-go/tools/cache"
	"k8s.io/client-go/util/csaupgrade"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/modelprovider"
)

// FieldManager is the one field manager every write is made under (ADR 0089 decision 2).
const FieldManager = "garam-connector"

// Objects is declaration.Objects over the API server cfg reaches.
type Objects struct {
	cache  cache.Cache
	client client.Client
	// direct reads from the API server: the claims a pass decides from, and the declared kinds'
	// definitions, by name and metadata alone, which are cluster-scoped and so in no cache of the watched
	// namespaces.
	direct  client.Reader
	changed chan struct{}
	// namespaces are the watched namespaces, the only ones written to.
	namespaces map[string]bool
}

// definitionNames are the CustomResourceDefinitions of the declared kinds, by kind: interface 1's plural
// of each in its group.
var definitionNames = map[string]string{
	"Bot":       "bots.bot.garam.sh",
	"Workspace": "workspaces.bot.garam.sh",
}

// ErrNotWatched is a write to a namespace the Objects do not watch, which is never sent.
var ErrNotWatched = errors.New("the namespace is not watched")

var _ declaration.Objects = (*Objects)(nil)

// New returns Objects whose cache holds the declared kinds and the claims of namespaces alone. Start
// runs the cache.
func New(cfg *rest.Config, namespaces []string) (*Objects, error) {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("register the Kubernetes kinds: %w", err)
	}
	if err := botv1.AddToScheme(scheme); err != nil {
		return nil, fmt.Errorf("register the declared kinds: %w", err)
	}
	restricted := make(map[string]cache.Config, len(namespaces))
	watched := make(map[string]bool, len(namespaces))
	for _, namespace := range namespaces {
		restricted[namespace] = cache.Config{}
		watched[namespace] = true
	}
	objects, err := cache.New(cfg, cache.Options{
		Scheme:            scheme,
		DefaultNamespaces: restricted,
		ByObject: map[client.Object]cache.ByObject{
			// Only the claim of each namespace, never its other Leases.
			&coordinationv1.Lease{}: {Field: fields.OneTermEqualSelector("metadata.name", declaration.ClaimName)},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("build the cache of the watched namespaces: %w", err)
	}
	c, err := client.New(cfg, client.Options{Scheme: scheme, Cache: &client.CacheOptions{Reader: objects, Unstructured: true}})
	if err != nil {
		return nil, fmt.Errorf("build the Kubernetes client: %w", err)
	}
	direct, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("build the Kubernetes client of the live reads: %w", err)
	}
	return &Objects{cache: objects, client: c, direct: direct, changed: make(chan struct{}, 1), namespaces: watched}, nil
}

// Start watches the declared kinds and the claims, signals Changed on each change, and runs the cache
// until ctx ends.
func (o *Objects) Start(ctx context.Context) error {
	handler := toolscache.ResourceEventHandlerFuncs{
		AddFunc:    func(any) { o.signal() },
		UpdateFunc: func(any, any) { o.signal() },
		DeleteFunc: func(any) { o.signal() },
	}
	watched := make([]client.Object, 0, 1+len(declaration.Kinds))
	watched = append(watched, &coordinationv1.Lease{})
	for _, kind := range declaration.Kinds {
		watched = append(watched, newObject(kind))
	}
	for _, object := range watched {
		informer, err := o.cache.GetInformer(ctx, object)
		if err != nil {
			return fmt.Errorf("watch %T: %w", object, err)
		}
		if _, err := informer.AddEventHandler(handler); err != nil {
			return fmt.Errorf("watch %T: %w", object, err)
		}
	}
	return o.cache.Start(ctx)
}

// WaitForCacheSync waits until the cache Start runs holds the watched namespaces, and answers false
// where ctx ended first. Nothing is read before it.
func (o *Objects) WaitForCacheSync(ctx context.Context) bool {
	return o.cache.WaitForCacheSync(ctx)
}

// Reader reads the declared kinds and the claims from the cache Start runs, never from the API server.
func (o *Objects) Reader() client.Reader { return o.client }

func (o *Objects) signal() {
	select {
	case o.changed <- struct{}{}:
	default:
	}
}

func (o *Objects) Changed() <-chan struct{} { return o.changed }

// DefinitionReleases reads each declared kind's CustomResourceDefinition by name. One the connector may
// not read, which it may where its chart grants it (ADR 0115), or the cluster does not hold, is left out.
func (o *Objects) DefinitionReleases(ctx context.Context) (map[string]string, error) {
	releases := make(map[string]string, len(declaration.Kinds))
	for _, kind := range declaration.Kinds {
		definition := &metav1.PartialObjectMetadata{}
		definition.SetGroupVersionKind(apiextensionsv1.SchemeGroupVersion.WithKind("CustomResourceDefinition"))
		name := definitionNames[kind]
		err := o.direct.Get(ctx, client.ObjectKey{Name: name}, definition)
		switch {
		case apierrors.IsForbidden(err), apierrors.IsNotFound(err):
			continue
		case err != nil:
			return nil, fmt.Errorf("read the definition %s: %w", name, err)
		}
		releases[kind] = definition.GetAnnotations()[botv1.AnnotationSpecRelease]
	}
	return releases, nil
}

// trustPolicy is the cluster-scoped TrustPolicy (specs/sandbox-capabilities), which the connector reads and writes as an
// unstructured object, by its CRD's field names, so the connector pins no module of an implementation's.
var trustPolicy = schema.GroupVersionKind{Group: "sandbox.garam.sh", Version: "v1alpha1", Kind: "TrustPolicy"}

// trustPolicyName is the name of a cluster's one TrustPolicy (specs/sandbox-capabilities).
const trustPolicyName = "default"

// TrustPolicy reads the cluster's TrustPolicy named default, by name and from the API server: it is
// cluster-scoped, and the cache holds the watched namespaces alone.
func (o *Objects) TrustPolicy(ctx context.Context) (connection.TrustPolicySpec, bool, error) {
	policy := &unstructured.Unstructured{}
	policy.SetGroupVersionKind(trustPolicy)
	err := o.direct.Get(ctx, client.ObjectKey{Name: trustPolicyName}, policy)
	switch {
	case apierrors.IsNotFound(err):
		return connection.TrustPolicySpec{}, false, nil
	case err != nil:
		return connection.TrustPolicySpec{}, false, fmt.Errorf("read the TrustPolicy %s: %w", trustPolicyName, err)
	}
	spec, err := trustPolicySpec(policy)
	return spec, err == nil, err
}

// WriteTrustPolicy makes the cluster's TrustPolicy named default hold spec, as the whole of its spec: a
// create where the cluster holds none, and otherwise an update carrying the resourceVersion read, so a
// write that lost a race is tried again by the next pass.
func (o *Objects) WriteTrustPolicy(ctx context.Context, spec connection.TrustPolicySpec) error {
	content, err := trustPolicyContent(spec)
	if err != nil {
		return err
	}
	policy := &unstructured.Unstructured{}
	policy.SetGroupVersionKind(trustPolicy)
	err = o.direct.Get(ctx, client.ObjectKey{Name: trustPolicyName}, policy)
	switch {
	case apierrors.IsNotFound(err):
		created := &unstructured.Unstructured{Object: map[string]any{"spec": content}}
		created.SetGroupVersionKind(trustPolicy)
		created.SetName(trustPolicyName)
		if err := o.client.Create(ctx, created, client.FieldOwner(FieldManager)); err != nil {
			return fmt.Errorf("create the TrustPolicy %s: %w", trustPolicyName, err)
		}
		return nil
	case err != nil:
		return fmt.Errorf("read the TrustPolicy %s: %w", trustPolicyName, err)
	}
	policy.Object["spec"] = content
	if err := o.client.Update(ctx, policy, client.FieldOwner(FieldManager)); err != nil {
		return fmt.Errorf("update the TrustPolicy %s: %w", trustPolicyName, err)
	}
	return nil
}

// Routes reads the cluster's ModelProviders from the API server: they are cluster-scoped, and the cache
// holds the watched namespaces alone (REP-15).
func (o *Objects) Routes(ctx context.Context) ([]connection.Route, error) {
	return modelprovider.List(ctx, o.direct)
}

// Capabilities reads the RuntimeClass named class from the API server, which is cluster-scoped, and the
// capabilities its annotation announces (REP-16): only the valid entries, each once, in the order
// announced. A class that announces none answers an empty list.
func (o *Objects) Capabilities(ctx context.Context, class string) ([]string, error) {
	var runtimeClass nodev1.RuntimeClass
	if err := o.direct.Get(ctx, client.ObjectKey{Name: class}, &runtimeClass); err != nil {
		return nil, fmt.Errorf("read the RuntimeClass %s: %w", class, err)
	}
	return connection.CapabilityEntries(connection.ParseCapabilities(runtimeClass.GetAnnotations()[connection.AnnotationCapabilities])), nil
}

// trustPolicySpec reads a TrustPolicy's spec as the protocol carries it; a member the protocol does not
// name is left out.
func trustPolicySpec(policy *unstructured.Unstructured) (connection.TrustPolicySpec, error) {
	var spec connection.TrustPolicySpec
	encoded, err := json.Marshal(policy.Object["spec"])
	if err == nil {
		err = json.Unmarshal(encoded, &spec)
	}
	if err != nil {
		return connection.TrustPolicySpec{}, fmt.Errorf("read the TrustPolicy %s's spec: %w", trustPolicyName, err)
	}
	return spec, nil
}

// trustPolicyContent is spec as an unstructured object's spec.
func trustPolicyContent(spec connection.TrustPolicySpec) (map[string]any, error) {
	encoded, err := json.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("encode the trusted signers: %w", err)
	}
	var content map[string]any
	if err := json.Unmarshal(encoded, &content); err != nil {
		return nil, fmt.Errorf("encode the trusted signers: %w", err)
	}
	return content, nil
}

// Claim reads namespace's claim from the API server. A pass acts on what a declaration names, and a
// declaration can arrive before the cache has seen its namespace's claim removed (CLAIM-2).
func (o *Objects) Claim(ctx context.Context, namespace string) (string, bool, error) {
	if !o.namespaces[namespace] {
		return "", false, fmt.Errorf("read the claim of %s: %w", namespace, ErrNotWatched)
	}
	return claimOf(ctx, o.direct, namespace)
}

// CachedClaims reads each watched namespace's claim from the cache Start runs, for a caller that reads it
// on every request.
func (o *Objects) CachedClaims() CachedClaims { return CachedClaims{reader: o.client} }

// CachedClaims is the claims as the cache holds them, which follows the API server.
type CachedClaims struct{ reader client.Reader }

// Claim reads namespace's claim from the cache.
func (c CachedClaims) Claim(ctx context.Context, namespace string) (string, bool, error) {
	return claimOf(ctx, c.reader, namespace)
}

func claimOf(ctx context.Context, reader client.Reader, namespace string) (string, bool, error) {
	var claim coordinationv1.Lease
	err := reader.Get(ctx, client.ObjectKey{Namespace: namespace, Name: declaration.ClaimName}, &claim)
	switch {
	case apierrors.IsNotFound(err):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("read the claim of %s: %w", namespace, err)
	case claim.Spec.HolderIdentity == nil:
		return "", true, nil
	}
	return *claim.Spec.HolderIdentity, true, nil
}

func (o *Objects) List(ctx context.Context, namespace string) ([]declaration.Held, error) {
	var out []declaration.Held
	for _, kind := range declaration.Kinds {
		list := &unstructured.UnstructuredList{}
		list.SetAPIVersion(declaration.APIVersion)
		list.SetKind(kind + "List")
		if err := o.client.List(ctx, list, client.InNamespace(namespace)); err != nil {
			return nil, fmt.Errorf("list %s in %s: %w", kind, namespace, err)
		}
		for i := range list.Items {
			out = append(out, held(&list.Items[i]))
		}
	}
	return out, nil
}

// Create creates object. The fields it sets are under the field manager's update entry until the
// first Apply over the object hands them to its apply entry.
func (o *Objects) Create(ctx context.Context, object *unstructured.Unstructured) error {
	if err := o.watched(object.GetNamespace()); err != nil {
		return err
	}
	err := o.client.Create(ctx, object, client.FieldOwner(FieldManager), client.FieldValidation("Strict"))
	if apierrors.IsAlreadyExists(err) {
		return declaration.ErrNameTaken
	}
	if err != nil {
		return fmt.Errorf("create %s %s/%s: %w", object.GetKind(), object.GetNamespace(), object.GetName(), err)
	}
	return nil
}

// Apply makes the object held the declaration's again, on the condition that it is still the one held.
// A hand edit is reverted whatever it did: object's spec replaces the held one whole, removing a field
// another manager added as well as one it changed. A server-side apply then forces every field object
// sets, the declared labels and annotations among them, back to the declaration's (ADR 0089 decision 2).
func (o *Objects) Apply(ctx context.Context, object *unstructured.Unstructured, over declaration.Held) error {
	if err := o.watched(over.Ref.Namespace); err != nil {
		return err
	}
	live, err := o.live(ctx, over)
	if err != nil {
		return err
	}
	// A Create left the fields it set under an update entry, where an apply that drops one would leave
	// it in place.
	if err := o.upgrade(ctx, live); err != nil {
		return err
	}
	if err := o.replace(ctx, live, object); err != nil {
		return err
	}
	object.SetResourceVersion(live.GetResourceVersion())
	err = o.client.Apply(ctx, client.ApplyConfigurationFromUnstructured(object),
		client.FieldOwner(FieldManager), client.ForceOwnership)
	if apierrors.IsConflict(err) || apierrors.IsNotFound(err) {
		return declaration.ErrChanged
	}
	if err != nil {
		return fmt.Errorf("apply %s: %w", over.Ref, err)
	}
	return nil
}

func (o *Objects) Delete(ctx context.Context, held declaration.Held) error {
	if err := o.watched(held.Ref.Namespace); err != nil {
		return err
	}
	object := newObject(held.Ref.Kind)
	object.SetNamespace(held.Ref.Namespace)
	object.SetName(held.Ref.Name)
	uid, version := types.UID(held.UID), held.ResourceVersion
	err := o.client.Delete(ctx, object, client.Preconditions{UID: &uid, ResourceVersion: &version})
	switch {
	case apierrors.IsNotFound(err):
		return nil
	case apierrors.IsConflict(err):
		return declaration.ErrChanged
	case err != nil:
		return fmt.Errorf("delete %s: %w", held.Ref, err)
	}
	return nil
}

// watched refuses a write outside the watched namespaces, whatever decided it.
func (o *Objects) watched(namespace string) error {
	if !o.namespaces[namespace] {
		return fmt.Errorf("write to %s: %w", namespace, ErrNotWatched)
	}
	return nil
}

// replace sets live's spec to object's whole, by one JSON patch under live's resourceVersion, so a field
// another manager added is removed as well as one it changed. A patch that changes nothing writes nothing.
// One with a field the cluster's definition does not know is refused, as a create is: dropped in silence, it
// could be the one that limits a Bot.
func (o *Objects) replace(ctx context.Context, live, object *unstructured.Unstructured) error {
	patch, err := json.Marshal([]map[string]any{
		{"op": "replace", "path": "/metadata/resourceVersion", "value": live.GetResourceVersion()},
		{"op": "add", "path": "/spec", "value": object.Object["spec"]},
	})
	if err != nil {
		return fmt.Errorf("encode the patch of %s/%s: %w", live.GetNamespace(), live.GetName(), err)
	}
	err = o.client.Patch(ctx, live, client.RawPatch(types.JSONPatchType, patch), client.FieldOwner(FieldManager), client.FieldValidation("Strict"))
	if apierrors.IsConflict(err) || apierrors.IsNotFound(err) {
		return declaration.ErrChanged
	}
	if err != nil {
		return fmt.Errorf("replace the spec of %s/%s: %w", live.GetNamespace(), live.GetName(), err)
	}
	return nil
}

// live is held as the cache has it now, and ErrChanged where that is another object or version.
func (o *Objects) live(ctx context.Context, held declaration.Held) (*unstructured.Unstructured, error) {
	live := newObject(held.Ref.Kind)
	err := o.client.Get(ctx, client.ObjectKey{Namespace: held.Ref.Namespace, Name: held.Ref.Name}, live)
	switch {
	case apierrors.IsNotFound(err):
		return nil, declaration.ErrChanged
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", held.Ref, err)
	case string(live.GetUID()) != held.UID || live.GetResourceVersion() != held.ResourceVersion:
		return nil, declaration.ErrChanged
	}
	return live, nil
}

// upgrade moves the fields the field manager set by create or update to its apply entry. It changes
// nothing where there are none, and is refused where the object changed since it was read.
func (o *Objects) upgrade(ctx context.Context, object *unstructured.Unstructured) error {
	patch, err := csaupgrade.UpgradeManagedFieldsPatch(object, sets.New(FieldManager), FieldManager)
	if err != nil {
		return fmt.Errorf("prepare the managed fields of %s/%s: %w", object.GetNamespace(), object.GetName(), err)
	}
	if patch == nil {
		return nil
	}
	err = o.client.Patch(ctx, object, client.RawPatch(types.JSONPatchType, patch))
	if apierrors.IsConflict(err) || apierrors.IsNotFound(err) {
		// The patch carries the resourceVersion read, so another write came first.
		return declaration.ErrChanged
	}
	if err != nil {
		return fmt.Errorf("hand the managed fields of %s/%s to %s's apply: %w",
			object.GetNamespace(), object.GetName(), FieldManager, err)
	}
	return nil
}

func held(object *unstructured.Unstructured) declaration.Held {
	h := declaration.Held{
		Ref:             declaration.Ref{Kind: object.GetKind(), Namespace: object.GetNamespace(), Name: object.GetName()},
		UID:             string(object.GetUID()),
		ResourceVersion: object.GetResourceVersion(),
		Generation:      object.GetGeneration(),
		Spec:            copied(object.Object["spec"]),
		Status:          copied(object.Object["status"]),
	}
	h.Marker, h.MarkerErr = declaration.MarkerOf(object)
	return h
}

// copied is a copy of a member of an object the cache holds, which the cache's own copy never shares.
func copied(member any) map[string]any {
	content, ok := member.(map[string]any)
	if !ok {
		return nil
	}
	return runtime.DeepCopyJSON(content)
}

func newObject(kind string) *unstructured.Unstructured {
	object := &unstructured.Unstructured{}
	object.SetAPIVersion(declaration.APIVersion)
	object.SetKind(kind)
	return object
}
