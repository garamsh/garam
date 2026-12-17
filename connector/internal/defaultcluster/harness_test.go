package defaultcluster_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/defaultcluster"
	defaultfile "github.com/garamsh/garam/connector/internal/defaultcluster/file"
	"github.com/garamsh/garam/connector/internal/identity"
	identityfile "github.com/garamsh/garam/connector/internal/identity/file"
	"github.com/garamsh/garam/connector/internal/report"
)

const (
	orgA, instanceA = "grn:a", "grn:a/iam/instance/1"
	orgB, instanceB = "grn:b", "grn:b/iam/instance/2"
)

var (
	keysOnce sync.Once
	keyPool  []*rsa.PrivateKey
)

// keys answers keys made once for every test, since a key is slow.
func keys(t *testing.T) []*rsa.PrivateKey {
	t.Helper()
	keysOnce.Do(func() {
		for range 4 {
			key, err := rsa.GenerateKey(rand.Reader, 2048)
			require.NoError(t, err)
			keyPool = append(keyPool, key)
		}
	})
	return keyPool
}

// garam is a fake of garam's cluster-connection API for many instances.
type garam struct {
	mu         sync.Mutex
	changes    map[string][]declaration.Change // by instance
	expired    map[string]bool
	revoked    map[string]bool
	refused    map[string]bool
	polled     map[string][]string // the cursors each instance was asked after
	reported   map[string][]report.Report
	keysSeen   map[string]string // instance to its key's modulus
	registered map[string]int
	rotated    map[string]int
	wake       chan struct{}
}

func newGaram() *garam {
	return &garam{changes: map[string][]declaration.Change{},
		expired: map[string]bool{}, revoked: map[string]bool{},
		refused: map[string]bool{}, polled: map[string][]string{},
		reported: map[string][]report.Report{},
		keysSeen: map[string]string{}, registered: map[string]int{},
		rotated: map[string]int{}, wake: make(chan struct{}, 64)}
}

// place adds a declaration to the instance.
func (g *garam) place(instance, id string, generation int64) {
	g.mu.Lock()
	g.changes[instance] = append(g.changes[instance], declaration.Change{
		Op: declaration.OpApply, ID: id, Generation: generation,
		Object: json.RawMessage(`{"kind":"Bot"}`)})
	g.mu.Unlock()
	g.signal()
}

func (g *garam) signal() {
	select {
	case g.wake <- struct{}{}:
	default:
	}
}

func (g *garam) Register(_ context.Context, token identity.RegistrationToken,
	key *rsa.PublicKey) (identity.Record, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	instance := strings.TrimPrefix(string(token), "token:")
	if g.refused[instance] {
		return identity.Record{}, identity.ErrRefused
	}
	g.keysSeen[instance] = key.N.String()
	g.registered[instance]++
	return identity.Record{GRN: instance, ClientID: instance,
		TokenURL: "https://garam.test/token"}, nil
}

func (g *garam) Exchange(_ context.Context,
	signer identity.Signer) (identity.Token, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.revoked[signer.Record.ClientID] {
		return identity.Token{}, identity.ErrClientRevoked
	}
	return identity.Token{Value: "access:" + signer.Record.ClientID,
		Lifetime: time.Hour}, nil
}

func (g *garam) Rotate(_ context.Context, rotation identity.Rotation) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.rotated[rotation.Record.GRN]++
	return nil
}

func (g *garam) count(counts map[string]int, instance string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return counts[instance]
}

func (g *garam) Declarations(ctx context.Context, bearer, after string,
	wait time.Duration) (declaration.Page, error) {
	instance := strings.TrimPrefix(bearer, "access:")
	g.mu.Lock()
	g.polled[instance] = append(g.polled[instance], after)
	if g.expired[instance] && after != "" {
		delete(g.expired, instance)
		g.mu.Unlock()
		return declaration.Page{}, declaration.ErrCursorExpired
	}
	position, _ := strconv.Atoi(strings.TrimPrefix(after, "c"))
	all := g.changes[instance]
	g.mu.Unlock()
	if position >= len(all) {
		select {
		case <-g.wake:
		case <-ctx.Done():
			return declaration.Page{}, ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
		g.mu.Lock()
		all = g.changes[instance]
		g.mu.Unlock()
	}
	position = min(position, len(all))
	return declaration.Page{Cursor: "c" + strconv.Itoa(len(all)),
		Changes: append([]declaration.Change(nil), all[position:]...)}, nil
}

func (g *garam) Report(_ context.Context, bearer string, encoded []byte) error {
	var got report.Report
	if err := json.Unmarshal(encoded, &got); err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	instance := strings.TrimPrefix(bearer, "access:")
	g.reported[instance] = append(g.reported[instance], got)
	return nil
}

// lastReport answers the instance's latest report, if any.
func (g *garam) lastReport(instance string) (report.Report, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	all := g.reported[instance]
	if len(all) == 0 {
		return report.Report{}, false
	}
	return all[len(all)-1], true
}

func (g *garam) cursors(instance string) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.polled[instance]...)
}

// operator is a fake of the routes #2712 built.
type operator struct {
	mu        sync.Mutex
	instances []defaultcluster.Instance
	asked     []string
	pageSize  int
}

func (o *operator) set(instances ...defaultcluster.Instance) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.instances = instances
}

func (o *operator) Instances(_ context.Context, bearer, after string,
	limit int) (defaultcluster.InstancePage, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if bearer != "operator" {
		return defaultcluster.InstancePage{}, identity.ErrUnauthorized
	}
	o.asked = append(o.asked, after)
	size := min(limit, max(o.pageSize, 1))
	var page defaultcluster.InstancePage
	for _, instance := range o.instances {
		if instance.GRN <= after {
			continue
		}
		if len(page.Instances) == size {
			page.Next = page.Instances[size-1].GRN
			break
		}
		page.Instances = append(page.Instances, instance)
	}
	return page, nil
}

func (o *operator) RegistrationToken(_ context.Context, bearer string,
	instance defaultcluster.Instance) (identity.RegistrationToken, error) {
	if bearer != "operator" {
		return "", identity.ErrUnauthorized
	}
	return identity.RegistrationToken("token:" + instance.GRN), nil
}

type operatorToken struct{}

func (operatorToken) Token(context.Context) (string, error) { return "operator", nil }
func (operatorToken) Invalidate(string)                     {}

// applied records what the applier was asked.
type applied struct {
	NotApplied
	mu      sync.Mutex
	applied []string
	deleted []string
	// release is the definitions' release Observe answers (REP-12).
	release string
}

func (a *applied) Observe(context.Context, defaultcluster.Instance) (defaultcluster.Observation, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return defaultcluster.Observation{DefinitionsRelease: a.release}, nil
}

func (a *applied) Apply(ctx context.Context, instance defaultcluster.Instance,
	change declaration.Change) (declaration.Outcome, error) {
	a.mu.Lock()
	a.applied = append(a.applied, instance.GRN+"/"+change.ID)
	a.mu.Unlock()
	return a.NotApplied.Apply(ctx, instance, change)
}

func (a *applied) Delete(ctx context.Context, instance defaultcluster.Instance,
	id string) error {
	a.mu.Lock()
	a.deleted = append(a.deleted, instance.GRN+"/"+id)
	a.mu.Unlock()
	return a.NotApplied.Delete(ctx, instance, id)
}

func (a *applied) deletions() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.deleted...)
}

// world is one connector's surroundings.
type world struct {
	t       *testing.T
	garam   *garam
	op      *operator
	applier *applied
	dir     string
	next    atomic.Int64
	// skew is how far the connector's clock is ahead of the real one.
	skew time.Duration
	// saves counts what the connector wrote to its state.
	saves atomic.Int64
}

// counting counts the saves a Store is asked for.
type counting struct {
	defaultcluster.Store
	saves *atomic.Int64
}

func (c counting) Save(ctx context.Context, state defaultcluster.State) error {
	c.saves.Add(1)
	return c.Store.Save(ctx, state)
}

func newWorld(t *testing.T) *world {
	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o700))
	return &world{t: t, garam: newGaram(), op: &operator{},
		applier: &applied{NotApplied: NotApplied{
			Reason: "the applier is not built"}}, dir: dir}
}

// start runs a connector over the world's state directory, as one run of
// the binary does, and answers a function that stops it.
func (w *world) start() (stop func()) {
	w.t.Helper()
	files, err := identityfile.Open(w.dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(w.t, err)
	pool := keys(w.t)
	generate := func() (*rsa.PrivateKey, error) {
		return pool[int(w.next.Add(1)-1)%len(pool)], nil
	}
	service, err := defaultcluster.NewService(w.t.Context(), defaultcluster.Config{
		Store: counting{Store: defaultfile.New(files), saves: &w.saves}, Operator: w.op, Token: operatorToken{},
		Garam: w.garam, Applier: w.applier, Version: "test",
		Log:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sleep:       quickly,
		Now:         func() time.Time { return time.Now().Add(w.skew) },
		GenerateKey: generate})
	require.NoError(w.t, err)
	ctx, cancel := context.WithCancel(w.t.Context())
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx) }()
	var once sync.Once
	return func() {
		once.Do(func() {
			cancel()
			require.ErrorIs(w.t, <-done, context.Canceled)
			require.NoError(w.t, files.Close())
		})
	}
}

// quickly waits a moment for a short wait and for ctx to end for the
// long one, which is the pause between two listings.
func quickly(ctx context.Context, d time.Duration) error {
	if d < time.Minute {
		d = time.Millisecond
	} else {
		d = time.Hour
	}
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func eventually(t *testing.T, condition func() bool, what string) {
	t.Helper()
	require.Eventually(t, condition, 10*time.Second, 5*time.Millisecond, what)
}
