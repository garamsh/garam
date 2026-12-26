package kube_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	kubefake "k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/garamsh/garam/bot/operator/internal/keypins"
	"github.com/garamsh/garam/bot/operator/internal/keypins/kube"
)

const (
	namespace = "default"
	key       = "bot-token"
	// secretName is the Secret of the tests that need no API server.
	secretName = "pins"
)

// The writes' versions are the API server's to check, so the Stores are tested against envtest's.
var clientset *kubernetes.Clientset

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	env := &envtest.Environment{}
	if entries, _ := os.ReadDir(filepath.Join("..", "..", "..", "bin", "k8s")); len(entries) > 0 {
		env.BinaryAssetsDirectory = filepath.Join("..", "..", "..", "bin", "k8s", entries[0].Name())
	}
	cfg, err := env.Start()
	if err != nil {
		fmt.Fprintln(os.Stderr, "start envtest:", err)
		return 1
	}
	defer func() { _ = env.Stop() }()
	cfg.QPS, cfg.Burst = 50, 100
	if clientset, err = kubernetes.NewForConfig(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

var made atomic.Int32

// emptySecret makes a Secret as the chart does, and answers its name.
func emptySecret(t *testing.T) string {
	t.Helper()
	name := fmt.Sprintf("pins-%d", made.Add(1))
	_, err := clientset.CoreV1().Secrets(namespace).Create(t.Context(), &corev1.Secret{Name: name}, metav1.CreateOptions{})
	require.NoError(t, err)
	return name
}

func at(second int64) func() time.Time {
	return func() time.Time { return time.Unix(second, 0) }
}

// pin keeps key for subject where none is pinned, and answers the key pinned.
func pin(ctx context.Context, store keypins.Store, subject, thumbprint string) (string, error) {
	var pinned string
	err := store.Change(ctx, func(entry *keypins.Entry) (bool, error) {
		held, ok := entry.Pins[subject]
		if !ok {
			held = keypins.Pin{Key: thumbprint}
			entry.Pins[subject] = held
		}
		pinned = held.Key
		return !ok, nil
	})
	return pinned, err
}

func TestStores_KeepAnEntryAcrossAProcessAndBeginItOnce(t *testing.T) {
	name := emptySecret(t)
	first := kube.NewStores(clientset, namespace, []string{name}, key)[0]
	begun, err := keypins.Open(t.Context(), first, at(1_800_000_000))
	require.NoError(t, err)
	assert.Equal(t, int64(1_800_000_030), begun.Since.Unix(), "past what a clock ahead of this one gives a credential issued before")
	assert.Empty(t, begun.Pins)
	kept := keypins.Pin{Key: "thumbprint", Until: time.Unix(1_800_000_600, 0).UTC(),
		Container: keypins.Container{ID: "containerd://one", Started: time.Unix(1_799_999_999, 0).UTC(), Restarts: 1}}
	require.NoError(t, first.Change(t.Context(), func(entry *keypins.Entry) (bool, error) {
		entry.Pins["subject"] = kept
		return true, nil
	}))

	again, err := keypins.Open(t.Context(), kube.NewStores(clientset, namespace, []string{name}, key)[0], at(1_800_000_300))
	require.NoError(t, err)
	assert.Equal(t, int64(1_800_000_030), again.Since.Unix(), "a restart begins nothing again")
	assert.Equal(t, map[string]keypins.Pin{"subject": kept}, again.Pins)

	other, err := keypins.Open(t.Context(), kube.NewStores(clientset, namespace, []string{name}, "workspace-access")[0], at(1_800_000_300))
	require.NoError(t, err)
	assert.Empty(t, other.Pins, "another interface's entry")
}

// Another number of parts gives a Bot another part, whose entry never held its pin, so each begins again.
func TestStores_BeginAgainWhereTheyAreDividedAnotherWay(t *testing.T) {
	names := []string{emptySecret(t), emptySecret(t)}
	one := kube.NewStores(clientset, namespace, names[:1], key)[0]
	_, err := keypins.Open(t.Context(), one, at(1_800_000_000))
	require.NoError(t, err)
	_, err = pin(t.Context(), one, "subject", "thumbprint")
	require.NoError(t, err)

	halves := kube.NewStores(clientset, namespace, names, key)
	divided, err := keypins.Open(t.Context(), halves[0], at(1_800_000_300))
	require.NoError(t, err)
	assert.Equal(t, int64(1_800_000_330), divided.Since.Unix())
	assert.Empty(t, divided.Pins)
	back, err := keypins.Open(t.Context(), one, at(1_800_000_600))
	require.NoError(t, err)
	assert.Equal(t, int64(1_800_000_630), back.Since.Unix())
}

// The Bots that call at once after a restart are pinned in a few writes, and each is answered.
func TestStores_PinManyBotsAtOnceInFewWrites(t *testing.T) {
	const bots = 200
	name := emptySecret(t)
	store := kube.NewStores(clientset, namespace, []string{name}, key)[0]
	begun, err := keypins.Open(t.Context(), store, time.Now)
	require.NoError(t, err)
	require.False(t, begun.Since.IsZero())
	watched, err := clientset.CoreV1().Secrets(namespace).Watch(t.Context(), metav1.ListOptions{
		FieldSelector: "metadata.name=" + name})
	require.NoError(t, err)
	var writes atomic.Int32
	go func() {
		for range watched.ResultChan() {
			writes.Add(1)
		}
	}()
	defer watched.Stop()

	var calls sync.WaitGroup
	failed := make([]error, bots)
	for n := range bots {
		calls.Go(func() { _, failed[n] = pin(t.Context(), store, fmt.Sprintf("bot-%d", n), "thumbprint") })
	}
	calls.Wait()

	require.NoError(t, errors.Join(failed...))
	kept, err := keypins.Open(t.Context(), store, time.Now)
	require.NoError(t, err)
	assert.Len(t, kept.Pins, bots)
	assert.Less(t, writes.Load(), int32(bots/4), "the writes")
}

// Two processes that pin one subject at once agree on one key.
func TestStores_TwoProcessesPinOneKey(t *testing.T) {
	name := emptySecret(t)
	stores := []keypins.Store{
		kube.NewStores(clientset, namespace, []string{name}, key)[0],
		kube.NewStores(clientset, namespace, []string{name}, key)[0],
	}
	_, err := keypins.Open(t.Context(), stores[0], time.Now)
	require.NoError(t, err)
	for n := range 20 {
		subject := fmt.Sprintf("subject-%d", n)
		pinned, failed := make([]string, 2), make([]error, 2)
		var calls sync.WaitGroup
		for i, store := range stores {
			calls.Go(func() { pinned[i], failed[i] = pin(t.Context(), store, subject, fmt.Sprintf("key-%d", i)) })
		}
		calls.Wait()
		require.NoError(t, errors.Join(failed...))
		assert.Equal(t, pinned[0], pinned[1], subject)
	}
}

func TestStores_AnswerUnavailableWhereNothingIsReadOrWritten(t *testing.T) {
	_, err := keypins.Open(t.Context(), kube.NewStores(clientset, namespace, []string{"absent"}, key)[0], time.Now)
	require.ErrorIs(t, err, keypins.ErrUnavailable, "no Secret")

	for name, held := range map[string]string{"not JSON": "{", "no since": `{"part":"1/1","pins":{"subject":{"key":"k"}}}`} {
		secret := &corev1.Secret{Name: secretName, Namespace: namespace, Data: map[string][]byte{key: []byte(held)}}
		_, err := keypins.Open(t.Context(), kube.NewStores(kubefake.NewClientset(secret), namespace, []string{secretName}, key)[0], time.Now)
		require.ErrorIs(t, err, keypins.ErrUnavailable, name)
	}

	var tries int
	refusing := kubefake.NewClientset(&corev1.Secret{Name: secretName, Namespace: namespace})
	refusing.PrependReactor("update", "secrets", func(clienttesting.Action) (bool, runtime.Object, error) {
		tries++
		return true, nil, apierrors.NewConflict(corev1.Resource("secrets"), secretName, errors.New("written"))
	})
	_, err = keypins.Open(t.Context(), kube.NewStores(refusing, namespace, []string{secretName}, key)[0], time.Now)
	require.ErrorIs(t, err, keypins.ErrUnavailable, "another process writes first each time")
	assert.Equal(t, 8, tries, "the tries end")
}

// held is a Store over a fake Secret whose first read, once armed, waits for release, so the changes made
// meanwhile wait together.
func held(t *testing.T) (store keypins.Store, fake *kubefake.Clientset, release func()) {
	t.Helper()
	fake = kubefake.NewClientset(&corev1.Secret{Name: secretName, Namespace: namespace})
	store = kube.NewStores(fake, namespace, []string{secretName}, key)[0]
	_, err := keypins.Open(t.Context(), store, time.Now)
	require.NoError(t, err)
	released := make(chan struct{})
	fake.PrependReactor("get", "secrets", func(clienttesting.Action) (bool, runtime.Object, error) {
		<-released
		return false, nil, nil
	})
	return store, fake, func() { close(released) }
}

// pinAll has each subject pinned at once, and answers what each was, once all wait or ended.
func pinAll(t *testing.T, store keypins.Store, subjects int) (failed []error, wait func()) {
	t.Helper()
	failed = make([]error, subjects)
	var calls sync.WaitGroup
	for n := range subjects {
		calls.Go(func() { _, failed[n] = pin(t.Context(), store, fmt.Sprintf("subject-%d", n), "thumbprint") })
	}
	synctest.Wait()
	return failed, calls.Wait
}

// A write made for many changes that fails keeps none of them, so none is answered as kept.
func TestStores_AFailedWriteIsUnavailableToEveryChangeInIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store, fake, release := held(t)
		var writes int
		fake.PrependReactor("update", "secrets", func(clienttesting.Action) (bool, runtime.Object, error) {
			writes++
			return true, nil, apierrors.NewInternalError(errors.New("not written"))
		})

		failed, wait := pinAll(t, store, 20)
		release()
		wait()

		for n, err := range failed {
			assert.ErrorIs(t, err, keypins.ErrUnavailable, "change %d", n)
		}
		assert.LessOrEqual(t, writes, 2, "control: the changes shared their writes")
	})
}

// A call that ends takes its own change alone with it, though the others wait on the work it began.
func TestStores_ACallThatEndsLeavesTheOthersKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store, _, release := held(t)
		ctx, cancel := context.WithCancel(t.Context())
		first := make(chan error, 1)
		go func() {
			_, err := pin(ctx, store, "first", "thumbprint")
			first <- err
		}()
		synctest.Wait()
		failed, wait := pinAll(t, store, 5)

		cancel()
		err := <-first
		require.ErrorIs(t, err, keypins.ErrUnavailable)
		require.ErrorIs(t, err, context.Canceled)
		release()
		wait()

		require.NoError(t, errors.Join(failed...))
		kept, err := keypins.Open(t.Context(), store, time.Now)
		require.NoError(t, err)
		for n := range failed {
			assert.Contains(t, kept.Pins, fmt.Sprintf("subject-%d", n))
		}
	})
}
