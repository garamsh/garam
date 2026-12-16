package main

import (
	"context"
	"crypto/ecdsa"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	"github.com/garamsh/garam/bot/pkg/naruworkspace"
	"github.com/garamsh/garam/bot/pkg/naruworkspace/secret"
)

// The release namespace and the connector's Deployment the tests name.
const (
	namespace  = "garam-system"
	deployment = "garam-connector"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// completeMvmd is a whole mvmd configuration, its root a PEM file.
func completeMvmd(t *testing.T) mvmdOptions {
	t.Helper()
	root := filepath.Join(t.TempDir(), "mvmd-root.pem")
	cert := selfSigned(t)
	encoded := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]})
	require.NoError(t, os.WriteFile(root, encoded, 0o600))
	return mvmdOptions{
		url:           "https://orch.example:7600",
		rootFile:      root,
		tokenFile:     filepath.Join(t.TempDir(), "token"),
		callerSecret:  "garam-connector-mvmd-caller",
		proxyAddress:  "proxy.example:443",
		rootDiskBytes: 1 << 30,
		deployment:    deployment,
	}
}

func TestMvmdProvider_IsOffWithoutAnyOption(t *testing.T) {
	provider, err := mvmdProvider(mvmdOptions{}, fake.NewClientset(), namespace, quiet())
	require.NoError(t, err)
	assert.Nil(t, provider)
}

func TestMvmdProvider_RefusesAnIncompleteConfiguration(t *testing.T) {
	complete := completeMvmd(t)
	provider, err := mvmdProvider(complete, fake.NewClientset(), namespace, quiet())
	require.NoError(t, err, "control: the whole configuration builds the provider")
	require.NotNil(t, provider)

	for name, breakIt := range map[string]func(*mvmdOptions){
		"no URL":             func(o *mvmdOptions) { o.url = "" },
		"no root file":       func(o *mvmdOptions) { o.rootFile = "" },
		"a root of no PEM":   func(o *mvmdOptions) { o.rootFile = o.tokenFile },
		"no token file":      func(o *mvmdOptions) { o.tokenFile = "" },
		"no caller Secret":   func(o *mvmdOptions) { o.callerSecret = "" },
		"no proxy address":   func(o *mvmdOptions) { o.proxyAddress = "" },
		"no root disk":       func(o *mvmdOptions) { o.rootDiskBytes = 0 },
		"no Deployment":      func(o *mvmdOptions) { o.deployment = "" },
		"an http URL":        func(o *mvmdOptions) { o.url = "http://orch.example:7600" },
		"no proxy root file": func(o *mvmdOptions) { o.proxyRootFile = filepath.Join(t.TempDir(), "absent.pem") },
	} {
		t.Run(name, func(t *testing.T) {
			o := complete
			breakIt(&o)
			provider, err := mvmdProvider(o, fake.NewClientset(), namespace, quiet())
			require.Error(t, err)
			assert.Nil(t, provider)
		})
	}
}

func TestDeploymentEvents_RaisesAWarningOnTheConnectorsDeployment(t *testing.T) {
	kube := fake.NewClientset()
	events := deploymentEvents{kube: kube, namespace: namespace, deployment: deployment, log: quiet()}
	events.warn("the Machine API caller certificate renews no more")

	list, err := kube.CoreV1().Events(namespace).List(t.Context(), metav1.ListOptions{})
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	event := list.Items[0]
	assert.Equal(t, corev1.EventTypeWarning, event.Type)
	assert.Equal(t, mvmdWarningReason, event.Reason)
	assert.Equal(t, "the Machine API caller certificate renews no more", event.Message)
	want := corev1.ObjectReference{APIVersion: "apps/v1", Kind: "Deployment", Namespace: namespace, Name: deployment}
	assert.Equal(t, want, event.InvolvedObject)
}

func TestMvmdProvider_ReportsBoundedReadOnlyWhereThePlaceStatesIt(t *testing.T) {
	o := completeMvmd(t)
	off, err := mvmdProvider(o, fake.NewClientset(), namespace, quiet())
	require.NoError(t, err)
	caps, err := off.Capabilities(t.Context())
	require.NoError(t, err)
	assert.False(t, caps.BoundedRead, "the default: the naru host's read follows links")

	o.boundedRead = true
	on, err := mvmdProvider(o, fake.NewClientset(), namespace, quiet())
	require.NoError(t, err)
	caps, err = on.Capabilities(t.Context())
	require.NoError(t, err)
	assert.True(t, caps.BoundedRead)
}

// warnings counts the warnings logged to it, and keeps the error the last one names.
type warnings struct {
	n    atomic.Int64
	last atomic.Value
}

func (w *warnings) Enabled(context.Context, slog.Level) bool { return true }
func (w *warnings) Handle(_ context.Context, r slog.Record) error {
	if r.Level != slog.LevelWarn {
		return nil
	}
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == "error" {
			w.last.Store(a.Value.String())
		}
		return true
	})
	w.n.Add(1)
	return nil
}
func (w *warnings) WithAttrs([]slog.Attr) slog.Handler { return w }
func (w *warnings) WithGroup(string) slog.Handler      { return w }

// running runs r until the test ends, and answers what Run returned, once it has.
func running(t *testing.T, r *reachedProvider) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	t.Cleanup(cancel)
	return cancel, done
}

// requireUnreached requires Create and Get of r to answer UnreachedError, naming the connector's reason
// and nothing of orch's address or failure.
func requireUnreached(t *testing.T, r *reachedProvider) {
	t.Helper()
	_, _, err := r.Create(t.Context(), "main", workspace.Spec{})
	unreached, ok := errors.AsType[workspaceaccess.UnreachedError](err)
	require.True(t, ok, "Create = %v, want UnreachedError", err)
	assert.Equal(t, unreachedReason, unreached.Reason)
	assert.Positive(t, unreached.Wait)
	_, err = r.Get(t.Context(), "main")
	_, ok = errors.AsType[workspaceaccess.UnreachedError](err)
	require.True(t, ok, "Get = %v, want UnreachedError", err)
}

func TestReachedProvider_AnswersUnreachedUntilEstablishedAndThenIsTheProviders(t *testing.T) {
	var mu sync.Mutex
	failures := 2
	followed := make(chan struct{})
	r := &reachedProvider{
		Provider: workspacefake.New(workspace.Capabilities{}),
		establish: func(context.Context) error {
			mu.Lock()
			defer mu.Unlock()
			if failures > 0 {
				failures--
				return errors.New("dial tcp 10.0.0.65:7600: connection refused")
			}
			return nil
		},
		follow: func(ctx context.Context) error {
			close(followed)
			<-ctx.Done()
			return ctx.Err()
		},
		first: time.Millisecond, last: 4 * time.Millisecond, log: quiet(),
	}
	r.wait.Store(int64(r.first))

	requireUnreached(t, r)
	_, done := running(t, r)
	select {
	case <-followed:
	case err := <-done:
		t.Fatalf("Run = %v before it followed the provider", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the provider was never established")
	}
	// Once established, each call is the provider's own: the fake refuses an empty spec, and holds no
	// workspace of the name.
	_, _, err := r.Create(t.Context(), "main", workspace.Spec{})
	assert.ErrorIs(t, err, workspace.ErrInvalid, "Create is the provider's")
	_, err = r.Get(t.Context(), "main")
	assert.ErrorIs(t, err, workspace.ErrNotFound, "Get is the provider's")
}

// TestReachedProvider_RunsWithOrchOutOfReach runs the mvmd Machine provider the connector builds, holding
// a caller certificate as a connector that registered before does, against an address nothing listens
// on and a listener that drops every connection: each try reads orch's Machines and fails, Run keeps
// trying rather than ending, which would end the connector and every provider with it, and the
// workspaces are answered unreached (#2981).
func TestReachedProvider_RunsWithOrchOutOfReach(t *testing.T) {
	dropping, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = dropping.Close() })
	go func() {
		for {
			conn, err := dropping.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	addresses := map[string]string{"nothing listens": freeAddress(t), "dropping listener": dropping.Addr().String()}
	for name, address := range addresses {
		t.Run(name, func(t *testing.T) {
			o := completeMvmd(t)
			o.url = "https://" + address
			kube := fake.NewClientset(&corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: o.callerSecret, Namespace: namespace},
			})
			store := secret.New(kube, namespace, o.callerSecret)
			_, err := store.Load(t.Context())
			require.ErrorIs(t, err, naruworkspace.ErrNoCredential)
			caller := selfSigned(t)
			require.NoError(t, store.Save(t.Context(), naruworkspace.Credential{
				Key: caller.PrivateKey.(*ecdsa.PrivateKey), Certificate: caller.Certificate[0],
			}))
			machines, err := mvmdProvider(o, kube, namespace, quiet())
			require.NoError(t, err)
			logged := &warnings{}
			r := reaching(machines, time.Millisecond, 4*time.Millisecond, slog.New(logged))

			cancel, done := running(t, r)
			require.Eventually(t, func() bool { return logged.n.Load() >= 2 }, 30*time.Second, time.Millisecond,
				"Run tries to establish the provider again")
			assert.Contains(t, logged.last.Load(), "list the Machines", "each try reaches for orch")
			select {
			case err := <-done:
				t.Fatalf("Run = %v with orch out of reach, want it running", err)
			default:
			}
			requireUnreached(t, r)
			cancel()
			assert.ErrorIs(t, <-done, context.Canceled)
		})
	}
}
