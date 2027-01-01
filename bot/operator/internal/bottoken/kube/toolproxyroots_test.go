package kube_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/garamsh/garam/bot/operator/internal/bottoken/kube"
)

// published is the tool proxy's roots as the test sets them, and how often they were read.
type published struct {
	mu    sync.Mutex
	roots string
	err   error
	reads int
}

func (p *published) set(roots string, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.roots, p.err = roots, err
}

func (p *published) read(context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reads++
	return p.roots, p.err
}

func (p *published) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.reads
}

func TestCopyRoots_FollowsTheToolProxysRootsAndKeepsThemWhereNoneAreRead(t *testing.T) {
	const namespace, name, brokerKey = "gateway", "release-token-broker", "ca.crt"
	client := fake.NewClientset(&corev1.ConfigMap{
		Namespace: namespace, Name: name,
		Data: map[string]string{brokerKey: "the broker's"},
	})
	data := func() map[string]string {
		held, err := client.CoreV1().ConfigMaps(namespace).Get(t.Context(), name, metav1.GetOptions{})
		require.NoError(t, err)
		return held.Data
	}
	source := &published{roots: "first"}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	stores := kube.GatewayTrust{Namespaces: []string{namespace}, Name: name}.ToolProxyStores(client)
	go func() {
		done <- kube.CopyRoots(ctx, source.read, stores, time.Millisecond, slog.New(slog.DiscardHandler))
	}()
	holds := func(roots string) {
		require.Eventually(t, func() bool { return data()[kube.ToolProxyRootsKey] == roots }, 5*time.Second,
			time.Millisecond)
		assert.Equal(t, "the broker's", data()[brokerKey])
	}

	holds("first")
	source.set("second", nil)
	holds("second")

	for _, unread := range []func(){
		func() { source.set("", nil) },
		func() { source.set("third", errors.New("unreachable")) },
	} {
		unread()
		after := source.count() + 3
		require.Eventually(t, func() bool { return source.count() >= after }, 5*time.Second, time.Millisecond)
		holds("second")
	}

	cancel()
	require.NoError(t, <-done)
}
