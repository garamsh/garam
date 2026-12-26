package workspaceaccess

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/keypins"
)

// A dropped pin changes no answer, since a new Pod is a new instance anyway, so the
// pins are read here, inside the package (conformance.md §PIN-1).

const (
	team = "game-team"
	// testOrigin is the origin the tests' services are reached at.
	testOrigin      = "https://garam.invalid"
	livingContainer = "c-living"
	livingPod       = "living"
	livingUID       = "pod-living"
)

type pods map[string]Pod

func (p pods) Pod(_ context.Context, _, name string) (Pod, bool, error) {
	pod, ok := p[name]
	return pod, ok, nil
}

type noKeys struct{}

func (noKeys) Keys(context.Context) (Issuer, error) { return Issuer{Keys: jose.JSONWebKeySet{}}, nil }

type noBots struct{}

func (noBots) Served(context.Context, string) (bool, error)     { return true, nil }
func (noBots) UID(context.Context, Bot) (string, bool, error)   { return "", false, nil }
func (noBots) Bot(context.Context, Bot) (Declared, bool, error) { return Declared{}, false, nil }
func (noBots) Class(context.Context, string, string) (Class, bool, error) {
	return Class{}, false, nil
}

// pinsService is a Service over held, its key pins kept in store.
func pinsService(t *testing.T, held Pods, store keypins.Store, change ...func(*Config)) *service {
	t.Helper()
	cfg := Config{
		Release: sweepRelease, Namespaces: []string{team}, Origins: []string{testOrigin}, Pins: keypins.Stores{store},
		Keys: noKeys{}, Pods: held, Bots: noBots{}, LiveBots: noBots{},
	}
	for _, c := range change {
		c(&cfg)
	}
	built, err := NewService(cfg)
	require.NoError(t, err)
	s, ok := built.(*service)
	require.True(t, ok)
	return s
}

// podOf is the Pod name of the Bot mira, by its UID.
func podOf(name, uid string) pinnedPod {
	return pinnedPod{bot: Bot{Namespace: team, Name: miraName}, name: name, uid: uid}
}

var (
	living = podOf(livingPod, livingUID)
	ended  = podOf("ended", "pod-ended")
)

// pinTo pins key to pod in the container named and requires it served.
func pinTo(t *testing.T, s *service, pod pinnedPod, key string) {
	t.Helper()
	served, err := s.pins.take(t.Context(), pod, keypins.Container{ID: livingContainer}, key)
	require.NoError(t, err)
	require.True(t, served)
}

// subjects are the pins store keeps.
func subjects(t *testing.T, store keypins.Store) []string {
	t.Helper()
	kept, err := keypins.Open(t.Context(), store, time.Now)
	require.NoError(t, err)
	return slices.Sorted(maps.Keys(kept.Pins))
}

func TestRecheckPins_DropsThePinOfAPodThatIsGoneAndKeepsALivingOnes(t *testing.T) {
	store := keypins.NewMemory(time.Now())
	held := pods{
		livingPod: {UID: livingUID, Container: livingContainer},
		"remade":  {UID: "pod-remade-new", Container: "c-remade"},
	}
	s := pinsService(t, held, store)
	for _, pod := range []pinnedPod{living, ended, podOf("remade", "pod-remade-old")} {
		pinTo(t, s, pod, "key-"+pod.name)
	}

	// A connector that starts over the same store drops them too.
	again := pinsService(t, held, store)
	again.recheckPins(context.Background())

	assert.Equal(t, []pinnedPod{living}, again.pins.pods())
	assert.Equal(t, []string{living.subject()}, subjects(t, store))
}

// podReads is Pods whose answer a test sets.
type podReads struct {
	pods
	err error
	// absent is how many reads from now find no Pod, as ones made before the Pod was.
	absent int
	// made counts the reads.
	made int
}

func (p *podReads) Pod(ctx context.Context, namespace, name string) (Pod, bool, error) {
	p.made++
	if p.err != nil {
		return Pod{}, false, p.err
	}
	if p.absent > 0 {
		p.absent--
		return Pod{}, false, nil
	}
	return p.pods.Pod(ctx, namespace, name)
}

func TestRecheckPins_KeepsThePinWhereThePodIsNotReadOrWasReadBeforeIt(t *testing.T) {
	store := keypins.NewMemory(time.Now())
	reads := &podReads{pods: pods{livingPod: {UID: livingUID}}, absent: 1}
	s := pinsService(t, reads, store, func(cfg *Config) { cfg.BindingFresh = maxBindingFresh })
	// The Pod is read before it is made, and that read is still fresh when it is pinned.
	_, exists, err := s.bindings.pod(t.Context(), living.key(), false)
	require.NoError(t, err)
	require.False(t, exists)
	pinTo(t, s, living, "key-living")

	s.recheckPins(context.Background())
	assert.Equal(t, []string{living.subject()}, subjects(t, store), "an earlier read drops nothing")

	reads.err = errors.New("the API server does not answer")
	pinTo(t, s, ended, "key-ended")
	s.recheckPins(context.Background())
	assert.Len(t, subjects(t, store), 2, "a read that failed drops nothing")

	reads.err = nil
	s.recheckPins(context.Background())
	assert.Equal(t, []string{living.subject()}, subjects(t, store), "control: a Pod that is gone")
}

// The connector may hold no right in a namespace it no longer watches, which may be watched again.
func TestRecheckPins_NeitherReadsNorDropsAPodOfANamespaceNotWatched(t *testing.T) {
	store := keypins.NewMemory(time.Now())
	reads := &podReads{pods: pods{}}
	s := pinsService(t, reads, store)
	elsewhere := pinnedPod{bot: Bot{Namespace: "left-team", Name: miraName}, name: livingPod, uid: livingUID}
	pinTo(t, s, elsewhere, "key-elsewhere")

	s.recheckPins(context.Background())
	assert.Zero(t, reads.made)
	assert.Equal(t, []string{elsewhere.subject()}, subjects(t, store))

	pinTo(t, s, ended, "key-ended")
	s.recheckPins(context.Background())
	assert.Equal(t, []string{elsewhere.subject()}, subjects(t, store), "control: a gone Pod of a watched one is dropped")
}

// failingStore is a Store that fails while err is set.
type failingStore struct {
	keypins.Store
	err error
}

func (f *failingStore) Change(ctx context.Context, change func(*keypins.Entry) (bool, error)) error {
	if f.err != nil {
		return f.err
	}
	return f.Store.Change(ctx, change)
}

func TestPins_TakesNoKeyItCannotKeep(t *testing.T) {
	store := &failingStore{Store: keypins.NewMemory(time.Now()), err: keypins.ErrUnavailable}
	s := pinsService(t, pods{}, store)

	_, err := s.pins.begun(t.Context(), living.bot)
	require.ErrorIs(t, err, keypins.ErrUnavailable, "pins that are not read begin at no time")
	store.err = nil
	_, err = s.pins.begun(t.Context(), living.bot)
	require.NoError(t, err)
	store.err = keypins.ErrUnavailable
	_, err = s.pins.take(t.Context(), living, keypins.Container{}, "key")
	require.ErrorIs(t, err, keypins.ErrUnavailable)
	store.err = nil
	assert.Empty(t, subjects(t, store))
	pinTo(t, s, living, "another-key")
}

// A key is pinned in the Pod's latest container. One read late, or under the ID of an earlier container,
// takes no pin.
func TestPins_ALaterContainersKeyAloneTakesThePin(t *testing.T) {
	first := keypins.Container{ID: "c-1", Started: time.Unix(1_800_000_000, 0).UTC()}
	second := keypins.Container{ID: "c-2", Started: first.Started.Add(time.Minute), Restarts: 1}
	store := keypins.NewMemory(time.Now())
	take := func(in keypins.Container, key string) bool {
		// Each is a connector just started, which holds what the store does.
		served, err := pinsService(t, pods{}, store).pins.take(t.Context(), living, in, key)
		require.NoError(t, err)
		return served
	}
	require.True(t, take(first, "key-1"))
	assert.False(t, take(first, "key-2"), "the same container")
	assert.False(t, take(keypins.Container{}, "key-2"), "no container known")
	assert.True(t, take(second, "key-2"), "the container after it")
	assert.False(t, take(first, "key-1"), "the earlier container, read late")
	assert.False(t, take(first, "key-3"), "another key by the earlier container's ID")
	assert.True(t, take(first, "key-2"), "the pinned key, its container read late")
	assert.False(t, take(second, "key-3"))
}

// Pins that began again hold none of the earlier ones, so nothing of them is served from memory.
func TestPins_ReadsAgainAStoreThatBeganAgain(t *testing.T) {
	store := &failingStore{Store: keypins.NewMemory(time.Unix(1_800_000_000, 0))}
	s := pinsService(t, pods{}, store)
	pinTo(t, s, living, "key-living")

	store.Store = keypins.NewMemory(time.Unix(1_800_000_600, 0))
	_, err := s.pins.take(t.Context(), ended, keypins.Container{}, "key-ended")
	require.ErrorIs(t, err, keypins.ErrUnavailable)

	since, err := s.pins.begun(t.Context(), living.bot)
	require.NoError(t, err)
	assert.Equal(t, int64(1_800_000_600), since.Unix())
	assert.Empty(t, s.pins.pods())
}

func TestRun_DropsAGonePodsPin(t *testing.T) {
	s := pinsService(t, pods{livingPod: {UID: livingUID, Container: livingContainer}}, keypins.NewMemory(time.Now()),
		func(cfg *Config) { cfg.Recheck, cfg.BindingFresh = 10*time.Millisecond, time.Nanosecond })
	pinTo(t, s, living, "key-living")
	pinTo(t, s, ended, "key-ended")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = s.Run(ctx)
	}()
	defer func() {
		cancel()
		<-done
	}()

	assert.Eventually(t, func() bool {
		return assert.ObjectsAreEqual([]pinnedPod{living}, s.pins.pods())
	}, 2*time.Second, 10*time.Millisecond)
}
