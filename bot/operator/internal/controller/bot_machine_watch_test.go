package controller

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/rest"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/cache/informertest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllertest"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

// watchedKinds is a cache that records each kind an informer is asked for, and answers every one
// synced at once.
type watchedKinds struct {
	*informertest.FakeInformers
	mu    sync.Mutex
	kinds []string
}

func (w *watchedKinds) GetInformer(_ context.Context, obj client.Object, _ ...cache.InformerGetOption,
) (cache.Informer, error) {
	gvk, _, err := w.Scheme.ObjectKinds(obj)
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.kinds = append(w.kinds, gvk[0].Kind)
	// Each watch gets an informer of its own: the fake's handlers are not safe to add from two at once.
	return controllertest.NewFakeInformer(controllertest.Synced), nil
}

func (w *watchedKinds) seen() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Sorted(slices.Values(slices.Compact(slices.Sorted(slices.Values(w.kinds)))))
}

// startedWatches starts r on a manager over a cache that records what it watches, and answers the kinds
// it asked an informer for once every source of the controller has started.
func startedWatches(t *testing.T, r *BotReconciler, want int) []string {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, botv1.AddToScheme(scheme))
	require.NoError(t, coordinationv1.AddToScheme(scheme))
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, appsv1.AddToScheme(scheme))
	mapper := meta.NewDefaultRESTMapper(nil)
	for _, gvk := range []schema.GroupVersionKind{
		botv1.GroupVersion.WithKind("Bot"), coordinationv1.SchemeGroupVersion.WithKind("Lease"),
		corev1.SchemeGroupVersion.WithKind("Pod"), corev1.SchemeGroupVersion.WithKind("ConfigMap"),
		corev1.SchemeGroupVersion.WithKind("ServiceAccount"), appsv1.SchemeGroupVersion.WithKind("StatefulSet"),
	} {
		mapper.Add(gvk, meta.RESTScopeNamespace)
	}
	recorded := &watchedKinds{FakeInformers: &informertest.FakeInformers{Scheme: scheme}}
	mgr, err := ctrl.NewManager(&rest.Config{Host: "https://127.0.0.1:1"}, ctrl.Options{
		Scheme:     scheme,
		Metrics:    metricsserver.Options{BindAddress: "0"},
		Controller: config.Controller{SkipNameValidation: ptr.To(true)},
		NewCache:   func(*rest.Config, cache.Options) (cache.Cache, error) { return recorded, nil },
		MapperProvider: func(*rest.Config, *http.Client) (meta.RESTMapper, error) {
			return mapper, nil
		},
	})
	require.NoError(t, err)
	r.Client, r.Scheme = mgr.GetClient(), scheme
	require.NoError(t, r.SetupWithManager(mgr))
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- mgr.Start(ctx) }()
	require.Eventually(t, func() bool { return len(recorded.seen()) >= want }, 10*time.Second, 10*time.Millisecond)
	// Every source asks for its informer before the controller starts; a moment more lets one that
	// should not be there show itself.
	time.Sleep(200 * time.Millisecond)
	cancel()
	require.NoError(t, <-done)
	return recorded.seen()
}

// In machine mode the manager watches the Bots and their namespaces' claims alone, so a ClusterRole that
// names those two is all it needs to host the Bots of a namespace made after it started (ADR-0312).
func TestSetupWithManager_InMachineModeWatchesTheBotsAndTheClaimsAlone(t *testing.T) {
	c := newMachineCluster(t, 6, true)

	assert.Equal(t, []string{"Bot", "Lease"}, startedWatches(t, c.r, 2))
}

// Where a Bot runs as a Pod the manager also watches what it builds for it.
func TestSetupWithManager_WhereBotsRunAsPodsWatchesWhatItBuildsToo(t *testing.T) {
	r := &BotReconciler{Release: "garam-system/garam", TrustNamespace: "garam-system",
		TrustConfigMap: "garam-connector-trust"}

	assert.Equal(t, []string{"Bot", "ConfigMap", "Lease", "Pod", "ServiceAccount", "StatefulSet"},
		startedWatches(t, r, 6))
}
