package remote_test

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/garam-desktop/internal/remote/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// ring is a keyring in memory.
type ring struct {
	mu     sync.Mutex
	values map[string]remote.Secret
	// read are the references that were read, in order.
	read []string
	// refuse is what each call answers, nil for none.
	refuse error
	// lose has it say that it kept a value that it did not, and mix that
	// it kept another.
	lose, mix bool
	// absent and locked are what Available and Unlock answer.
	absent, locked error
	// room is how many more values it keeps, no limit where it is nil.
	room *int
}

func (r *ring) refused() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.refuse
}

func (r *ring) Available(context.Context) error { return errors.Join(r.absent, r.refused()) }
func (r *ring) Unlock(context.Context) error    { return errors.Join(r.locked, r.refused()) }

func (r *ring) Get(_ context.Context, ref string) (remote.Secret, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.refuse != nil {
		return "", r.refuse
	}
	r.read = append(r.read, ref)
	value, ok := r.values[ref]
	if !ok {
		return "", remote.ErrKeyGone
	}
	return value, nil
}

func (r *ring) Set(_ context.Context, ref string, value remote.Secret) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.refuse != nil {
		return r.refuse
	}
	if r.room != nil {
		if *r.room == 0 {
			return remote.ErrKeyring
		}
		*r.room--
	}
	if r.mix {
		value += "A"
	}
	if !r.lose {
		r.values[ref] = value
	}
	return nil
}

func (r *ring) Delete(_ context.Context, ref string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.refuse != nil {
		return r.refuse
	}
	delete(r.values, ref)
	return nil
}

// refs are the last parts of the references it holds.
func (r *ring) refs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var refs []string
	for ref := range r.values {
		refs = append(refs, strings.SplitN(ref, "/", 3)[2])
	}
	slices.Sort(refs)
	return refs
}

func (r *ring) refuseWith(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refuse = err
}

// person confirms what they are asked, unless refuse is set.
type person struct {
	mu     sync.Mutex
	asked  []remote.Act
	refuse error
	// during runs while they are asked.
	during func()
}

func (p *person) Confirm(_ context.Context, act remote.Act) error {
	p.mu.Lock()
	during, refuse := p.during, p.refuse
	p.asked = append(p.asked, act)
	p.mu.Unlock()
	if during != nil {
		during()
	}
	return refuse
}

func (p *person) last() remote.Act {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.asked[len(p.asked)-1]
}

// pc is one PC with the app on it.
type pc struct {
	remote.Service
	name   string
	db     *sql.DB
	ring   *ring
	person *person
	hub    *hub
	notes  *notes
	// changed is what the screen does as what is held of another PC changes.
	changed func()
	// serves is another hub in its place.
	serves remote.Hub
	relay  sessionOf
	log    *bytes.Buffer
	stop   func()
	// ahead is how far the PC's clock is from the test's.
	ahead atomic.Int64
	// who is signed in, the account where nil.
	who atomic.Pointer[string]
}

// newPC is a PC of the account's owner, with the app running.
func newPC(t *testing.T, g *garam, name string) *pc {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := store.Open(context.Background(), path)
	require.NoError(t, err)
	p := &pc{
		name: name, db: db, ring: &ring{values: map[string]remote.Secret{}}, person: &person{}, hub: newHub(), notes: &notes{},
		relay: g.as("session of " + name), log: &bytes.Buffer{},
	}
	p.start()
	return p
}

// start starts the app on what the PC holds.
func (p *pc) start() {
	served := p.serves
	if served == nil {
		served = p.hub
	}
	p.Service = remote.NewService(remote.Config{
		Repository: sqlite.New(p.db), Keyring: p.ring, Relay: p.relay, Confirmer: p.person, Hub: served, Notices: p.notes,
		Person: func() (string, error) {
			if who := p.who.Load(); who != nil {
				return *who, nil
			}
			return account, nil
		},
		Now:     func() time.Time { return time.Now().Add(time.Duration(p.ahead.Load())) },
		Changed: p.changed,
		// A test that lasts weeks looks thousands of times else.
		LookEvery: time.Hour,
		Log:       slog.New(slog.NewTextHandler(&locked{to: p.log}, nil)),
	})
	ctx, cancel := context.WithCancel(context.Background())
	var running sync.WaitGroup
	running.Go(func() { p.Run(ctx) })
	p.stop = func() { cancel(); running.Wait() }
}

type locked struct {
	mu sync.Mutex
	to *bytes.Buffer
}

func (l *locked) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.to.Write(b)
}

// restart ends the app and starts it again.
func (p *pc) restart() {
	p.stop()
	p.start()
	synctest.Wait()
}

func (p *pc) close() {
	p.stop()
	// An approval of the app before a restart is over by then.
	later(3 * time.Minute)
	_ = p.db.Close()
}

func (p *pc) status(t *testing.T) remote.Status {
	t.Helper()
	status, err := p.Status(context.Background())
	require.NoError(t, err)
	return status
}

// self is the PC's own ID.
func (p *pc) self(t *testing.T) format.Hash {
	t.Helper()
	for _, one := range p.status(t).Devices {
		if one.Self {
			return one.ID
		}
	}
	t.Fatal("the PC follows no list")
	return format.Hash{}
}

func (p *pc) names(t *testing.T) []string {
	t.Helper()
	var names []string
	for _, one := range p.status(t).Devices {
		names = append(names, one.Name)
	}
	return names
}

func (p *pc) turnOn(t *testing.T) {
	t.Helper()
	require.NoError(t, p.TurnOn(t.Context(), remote.Begin{Name: p.name, Role: format.RoleBoth}))
	synctest.Wait()
	require.True(t, p.status(t).Connected)
}

// approve has a take b into its list by two numbers.
func approve(t *testing.T, a, b *pc) {
	t.Helper()
	_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
	require.NoError(t, err)
	_, err = b.Join(t.Context(), b.name, format.RoleBoth)
	require.NoError(t, err)
	later(5 * time.Second)
	require.Equal(t, remote.StepNumber, b.Approval().Step)
	listed, err := a.TypeNumber(t.Context(), approvalID(a), b.Approval().Show)
	require.NoError(t, err)
	_, err = b.TypeNumber(t.Context(), approvalID(b), listed.Show)
	require.NoError(t, err)
	_, err = b.ConfirmApproval(t.Context(), approvalID(b))
	require.NoError(t, err)
	_, err = a.ConfirmApproval(t.Context(), approvalID(a))
	require.NoError(t, err)
	later(2 * time.Second)
	require.Equal(t, remote.StepDone, b.Approval().Step, "%v", b.Approval().Err)
	require.Equal(t, remote.StepDone, a.Approval().Step)
}

func later(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

// other is a device of another kind, whose keys the test holds.
type other struct {
	format.Device
	identity, approval *ecdsa.PrivateKey
	receiving          *ecdh.PrivateKey
	// first is the key of suite 1, of a host.
	first *ecdh.PrivateKey
}

// private answers the device's private key of a suite.
func (o *other) private(_, suite int64) *ecdh.PrivateKey {
	if suite == format.SuiteChaCha {
		return o.first
	}
	return o.receiving
}

func newOther(t *testing.T, kind format.Kind, name string) other {
	t.Helper()
	return newOtherAs(t, kind, name, format.RoleViewer)
}

func newOtherAs(t *testing.T, kind format.Kind, name string, role format.Role) other {
	t.Helper()
	suites := []int64{format.SuiteAES}
	if role.Hosts() {
		suites = []int64{format.SuiteChaCha, format.SuiteAES}
	}
	key := func() (*ecdsa.PrivateKey, []byte) {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		point, err := k.PublicKey.Bytes()
		require.NoError(t, err)
		return k, point
	}
	identity, identityPoint := key()
	approval, approvalPoint := key()
	o := other{identity: identity, approval: approval, Device: format.Device{
		IdentityKey: identityPoint, Kind: kind, Name: name, Role: role, Suites: suites,
	}}
	if kind != format.KindBrowser {
		o.ApprovalKey = &format.ApprovalKey{Alg: format.AlgorithmP256, Key: approvalPoint}
	}
	// receiving is the key of suite 2, which every device here that
	// opens anything has; a host has one of suite 1 too.
	var err error
	o.receiving, err = ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	keys := []format.ReceivingKey{{Key: o.receiving.PublicKey().Bytes(), Number: 1, Suites: suites}}
	if role.Hosts() {
		o.first, err = ecdh.X25519().GenerateKey(rand.Reader)
		require.NoError(t, err)
		keys = []format.ReceivingKey{
			{Key: o.first.PublicKey().Bytes(), Number: 1, Suites: []int64{format.SuiteChaCha}},
			{Key: o.receiving.PublicKey().Bytes(), Number: 2, Suites: []int64{format.SuiteAES}},
		}
	}
	o.KeyDocument, err = format.KeyDocument{
		Account: account, At: time.Now().UnixMilli(), Device: o.ID(), Sequence: 1, Keys: keys,
	}.Sign(o.identity)
	require.NoError(t, err)
	return o
}

func (o other) document(t *testing.T, sequence int64) format.Signed {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	signed, err := format.KeyDocument{
		Account: account, At: time.Now().UnixMilli(), Device: o.ID(), Sequence: sequence,
		Keys: []format.ReceivingKey{{Key: key.PublicKey().Bytes(), Number: sequence, Suites: []int64{format.SuiteAES}}},
	}.Sign(o.identity)
	require.NoError(t, err)
	return signed
}

// add has a take a device that is no PC, whose side the test plays.
func (o other) add(t *testing.T, a *pc) {
	t.Helper()
	o.tryAdd(t, a, nil)
}

// tryAdd is add whose last step answers want.
func (o other) tryAdd(t *testing.T, a *pc, want error) {
	t.Helper()
	_, err := a.Approve(t.Context(), o.Kind, format.WayNumbers)
	require.NoError(t, err)
	carried, err := a.relay.OpenApproval(t.Context())
	require.NoError(t, err)
	commitment, next, err := format.AsNew{Account: account, Device: o.Device, Identity: o.identity}.BeginNumbers(carried.ID, time.Now(), &format.Tries{})
	require.NoError(t, err)
	require.NoError(t, a.relay.GiveHash(t.Context(), carried.ID, remote.PartCommitment, commitment))
	later(2 * time.Second)
	carried, err = a.relay.OpenApproval(t.Context())
	require.NoError(t, err)
	own, first, _, err := next.Offer(*carried.ListedOffer, time.Now())
	require.NoError(t, err)
	require.NoError(t, a.relay.GiveOffer(t.Context(), carried.ID, remote.PartNewOffer, own))
	later(2 * time.Second)
	_, err = a.TypeNumber(t.Context(), approvalID(a), first)
	require.NoError(t, err)
	_, err = a.ConfirmApproval(t.Context(), approvalID(a))
	require.ErrorIs(t, err, want)
	synctest.Wait()
}

// leave has garam give out that the browser signed out.
func (o other) leave(t *testing.T, g *garam) {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	entries := g.list.Entries()
	signed, err := format.Leaving{
		Account: account, Device: o.ID(), Entry: format.PurposeListEntry.Hash(entries[len(entries)-1].Document),
	}.Sign(o.identity)
	require.NoError(t, err)
	g.leavings[o.ID()] = signed
	g.tell(remote.Event{Leaving: &signed})
}

// around runs a test with one PC whose clock is the bubble's.
func around(t *testing.T, test func(t *testing.T, g *garam, a *pc)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		g := newGaram()
		a := newPC(t, g, "Studio")
		defer a.close()
		synctest.Wait()
		test(t, g, a)
	})
}

// around2 is around with a second PC that a approved.
func around2(t *testing.T, test func(t *testing.T, g *garam, a, b *pc)) {
	t.Helper()
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		b := newPC(t, g, "Laptop")
		defer b.close()
		approve(t, a, b)
		test(t, g, a, b)
	})
}

// refsOf are the keyring's names of the keys of a PC that holds the
// receiving keys of these rotations, of which each makes two.
func refsOf(rotations ...int) []string {
	refs := []string{"approval", "identity"}
	for _, n := range rotations {
		refs = append(refs, fmt.Sprintf("receiving-p256/%d", 2*n))
	}
	for _, n := range rotations {
		refs = append(refs, fmt.Sprintf("receiving/%d", 2*n-1))
	}
	return refs
}

func TestRun_AsksNothingAndMakesNoKeyWhileOff(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		later(48 * time.Hour)
		a.restart()
		a.Wake()
		synctest.Wait()
		assert.Zero(t, g.count())
		assert.Empty(t, a.ring.refs())
		assert.Equal(t, remote.Status{}, a.status(t))

		a.turnOn(t)
		assert.NotZero(t, g.count(), "control")
		assert.Equal(t, refsOf(1), a.ring.refs(), "control")
	})
}

func TestTurnOff_EndsTheConnectionAndAsksNothing(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		require.Equal(t, 1, g.connected())
		require.NoError(t, a.TurnOff(t.Context()))
		synctest.Wait()
		assert.False(t, a.status(t).Connected)
		assert.Zero(t, g.connected())
		asked := g.count()
		later(48 * time.Hour)
		a.restart()
		assert.Equal(t, asked, g.count())
		assert.ErrorIs(t, a.Remove(t.Context(), a.self(t)), remote.ErrOff)
		_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		assert.ErrorIs(t, err, remote.ErrOff)
		assert.Equal(t, asked, g.count())

		self := a.self(t)
		a.turnOn(t)
		assert.Equal(t, self, a.self(t), "it is the same device")
		assert.Equal(t, 1, g.counted("begin"))
		assert.Equal(t, remote.Act{Kind: remote.ActTurnOn}, a.person.last())
	})
}

func TestTurnOn_NeedsTheKeyringAndThePerson(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		begin := remote.Begin{Name: "Studio", Role: format.RoleHost}
		a.ring.absent = remote.ErrNoKeyring
		assert.ErrorIs(t, a.TurnOn(t.Context(), begin), remote.ErrNoKeyring)
		a.ring.absent, a.ring.locked = nil, remote.ErrKeyringLocked
		assert.ErrorIs(t, a.TurnOn(t.Context(), begin), remote.ErrKeyringLocked)
		assert.Empty(t, a.person.asked)
		a.ring.locked = nil
		a.person.refuse = errorx.New(errorx.KindPermissionDenied, "no")
		assert.ErrorIs(t, a.TurnOn(t.Context(), begin), a.person.refuse)
		assert.Zero(t, g.count())
		assert.Empty(t, a.ring.refs())
		assert.False(t, a.status(t).On)

		a.person.refuse = nil
		for _, wrong := range []remote.Begin{{Name: "", Role: format.RoleHost}, {Name: "a\u200bb", Role: format.RoleHost}, {Name: "Studio", Role: "owner"}} {
			assert.True(t, errorx.IsKind(a.TurnOn(t.Context(), wrong), errorx.KindInvalidArgument))
		}
		a.turnOn(t)
	})
}

func TestTurnOn_KeyringThatLosesAKeyIsNoneToBeginWith(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.ring.lose = true
		assert.ErrorIs(t, a.TurnOn(t.Context(), remote.Begin{Name: "Studio", Role: format.RoleHost}), remote.ErrKeyGone)
		a.ring.lose, a.ring.mix = false, true
		assert.ErrorIs(t, a.TurnOn(t.Context(), remote.Begin{Name: "Studio", Role: format.RoleHost}), remote.ErrKeyring)
		a.ring.mix, a.ring.room = false, new(2)
		assert.ErrorIs(t, a.TurnOn(t.Context(), remote.Begin{Name: "Studio", Role: format.RoleHost}), remote.ErrKeyring)
		assert.Empty(t, a.ring.refs(), "the keys it did keep are deleted at once")
		assert.Zero(t, g.counted("begin"), "garam is told of no key that is not kept")
		assert.False(t, a.status(t).On)
	})
}

// A first entry whose answer was lost may have been taken: the PC then
// goes on with those keys, and begins nothing twice.
func TestTurnOn_TakesUpAListWhoseAnswerWasLost(t *testing.T) {
	for name, restarted := range map[string]bool{"in the same run": false, "after a restart": true} {
		t.Run(name, func(t *testing.T) {
			around(t, func(t *testing.T, g *garam, a *pc) {
				lost := errorx.New(errorx.KindUnavailable, "lost")
				g.set(func() { g.after["begin"] = func() error { return lost } })
				require.ErrorIs(t, a.TurnOn(t.Context(), remote.Begin{Name: "Studio", Role: format.RoleHost}), lost)
				assert.False(t, a.status(t).On, "it acts by no entry before it knows that garam took it")
				if restarted {
					a.restart()
				}
				a.turnOn(t)
				assert.Equal(t, 1, g.counted("begin"))
				assert.Equal(t, g.list.Devices()[0], a.self(t))
				assert.Len(t, a.ring.refs(), 4)
			})
		})
	}
}

func TestTurnOn_AFirstEntryThatWasRefusedLeavesNothing(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		g.set(func() { g.answer["begin"] = func() error { return remote.ErrSignInAgain } })
		require.ErrorIs(t, a.TurnOn(t.Context(), remote.Begin{Name: "Studio", Role: format.RoleHost}), remote.ErrSignInAgain)
		assert.Empty(t, a.ring.refs())
		assert.False(t, a.status(t).On)
	})
}

func TestTurnOn_AnAccountWithAListIsJoinedOrBegunAnew(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		first := g.list.ID()
		b := newPC(t, g, "Laptop")
		defer b.close()
		require.ErrorIs(t, b.TurnOn(t.Context(), remote.Begin{Name: "Laptop", Role: format.RoleHost}), remote.ErrHasList)
		assert.Empty(t, b.ring.refs())

		require.NoError(t, b.TurnOn(t.Context(), remote.Begin{Name: "Laptop", Role: format.RoleHost, Anew: true}))
		synctest.Wait()
		assert.True(t, b.status(t).Connected)
		assert.NotEqual(t, first, g.list.ID())
		assert.Equal(t, remote.Act{Kind: remote.ActAnew}, b.person.last(), "it follows none itself")
		require.NoError(t, b.TurnOn(t.Context(), remote.Begin{Name: "Laptop", Role: format.RoleHost, Anew: true}))
		synctest.Wait()
		act := b.person.last()
		assert.Equal(t, remote.ActAnew, act.Kind)
		require.Len(t, act.Leaves, 1)
		assert.Equal(t, "Laptop", act.Leaves[0].Name)

		// The one that follows the old list says so, and does nothing.
		g.drop()
		later(time.Minute)
		assert.ErrorIs(t, a.status(t).Problem, remote.ErrOtherList)
		assert.True(t, a.status(t).On)
		assert.Equal(t, []string{"Studio"}, a.names(t))
	})
}

func TestApproval_ByNumbersBetweenTwoPCs(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		assert.Equal(t, []string{"Studio", "Laptop"}, a.names(t))
		assert.Equal(t, []string{"Studio", "Laptop"}, b.names(t))
		assert.True(t, a.status(t).Connected)
		assert.True(t, b.status(t).Connected)
		assert.Equal(t, remote.ActJoin, b.person.last().Kind)
		act := a.person.last()
		assert.Equal(t, remote.ActAdd, act.Kind)
		require.Len(t, act.Devices, 1)
		assert.Equal(t, "Laptop", act.Devices[0].Name)
		assert.Equal(t, "Studio", b.Approval().Other.Name)
		g.set(func() { assert.Equal(t, format.KindPC, g.adds, "garam is told what kind is being added") })

		_, err := b.Join(t.Context(), "Laptop", format.RoleBoth)
		assert.ErrorIs(t, err, remote.ErrBegun)
	})
}

// The one PC shows the code, and a phone that is in the list scans it.
func TestApproval_ByACodeThatThisPCShows(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		phone := newOther(t, format.KindPhone, "Phone")
		phone.add(t, a)
		b := newPC(t, g, "Laptop")
		defer b.close()

		scan := format.AsListed{List: g.list, Device: phone.Device, Identity: phone.identity, Adds: format.KindPC}.BeginScan(time.Now())
		require.NoError(t, b.relay.BeginApproval(t.Context(), scan.ApprovalID(), format.KindPC, format.WayQR))
		shown, err := b.Join(t.Context(), "Laptop", format.RoleHost)
		require.NoError(t, err)
		later(2 * time.Second)
		scanned, err := scan.Scan(shown.Code, time.Now())
		require.NoError(t, err)
		carried, err := b.relay.OpenApproval(t.Context())
		require.NoError(t, err)
		own, proof, newcomer, err := scanned.Offer(*carried.NewOffer, time.Now())
		require.NoError(t, err)
		require.NoError(t, b.relay.GiveOffer(t.Context(), carried.ID, remote.PartListedOffer, own))
		later(2 * time.Second)
		assert.Equal(t, remote.StepOther, b.Approval().Step, "an offer without its proof is not enough")
		require.NoError(t, b.relay.GiveHash(t.Context(), carried.ID, remote.PartProof, proof))
		later(2 * time.Second)
		require.Equal(t, remote.StepConfirm, b.Approval().Step)
		assert.Equal(t, "Phone", b.Approval().Other.Name)
		_, err = b.ConfirmApproval(t.Context(), approvalID(b))
		require.NoError(t, err)
		later(5 * time.Second)
		assert.False(t, b.status(t).On, "the phone has not added it yet")

		entry, err := g.list.SignAdd(newcomer, time.Now(), phone.approval)
		require.NoError(t, err)
		require.NoError(t, b.relay.Append(t.Context(), g.list.ID(), entry))
		later(2 * time.Second)
		assert.Equal(t, remote.StepDone, b.Approval().Step, "%v", b.Approval().Err)
		assert.True(t, b.status(t).Connected)
	})
}

// A list that has the new PC by another device than the one its person
// confirmed is not taken.
func TestApproval_AddedByAnotherDeviceIsNotJoined(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		phone, second := newOther(t, format.KindPhone, "Phone"), newOther(t, format.KindPhone, "Second")
		phone.add(t, a)
		second.add(t, a)
		b := newPC(t, g, "Laptop")
		defer b.close()

		scan := format.AsListed{List: g.list, Device: phone.Device, Identity: phone.identity, Adds: format.KindPC}.BeginScan(time.Now())
		require.NoError(t, b.relay.BeginApproval(t.Context(), scan.ApprovalID(), format.KindPC, format.WayQR))
		shown, err := b.Join(t.Context(), "Laptop", format.RoleHost)
		require.NoError(t, err)
		scanned, err := scan.Scan(shown.Code, time.Now())
		require.NoError(t, err)
		later(2 * time.Second)
		carried, err := b.relay.OpenApproval(t.Context())
		require.NoError(t, err)
		own, proof, newcomer, err := scanned.Offer(*carried.NewOffer, time.Now())
		require.NoError(t, err)
		require.NoError(t, b.relay.GiveOffer(t.Context(), carried.ID, remote.PartListedOffer, own))
		require.NoError(t, b.relay.GiveHash(t.Context(), carried.ID, remote.PartProof, proof))
		later(2 * time.Second)
		_, err = b.ConfirmApproval(t.Context(), approvalID(b))
		require.NoError(t, err)
		entry, err := g.list.SignAdd(newcomer, time.Now(), phone.approval)
		require.NoError(t, err)
		entry.Document = bytes.ReplaceAll(entry.Document, []byte(phone.ID().String()), []byte(second.ID().String()))
		digest := format.PurposeListEntry.Hash(entry.Document)
		r, s, err := ecdsa.Sign(rand.Reader, second.approval, digest[:])
		require.NoError(t, err)
		entry.Signature = append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
		require.NoError(t, b.relay.Append(t.Context(), g.list.ID(), entry))
		later(5 * time.Second)
		assert.False(t, b.status(t).On)
	})
}

// The one PC shows the code, and a new phone scans it.
func TestApproval_ByACodeThatANewPhoneScans(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		shown, err := a.Approve(t.Context(), format.KindPhone, format.WayQR)
		require.NoError(t, err)
		synctest.Wait()
		phone := newOther(t, format.KindPhone, "Phone")
		scanned, err := format.AsNew{Account: account, Device: phone.Device, Identity: phone.identity}.Scan(shown.Code, time.Now())
		require.NoError(t, err)
		carried, err := a.relay.OpenApproval(t.Context())
		require.NoError(t, err)
		own, proof, _, err := scanned.Offer(*carried.ListedOffer, time.Now())
		require.NoError(t, err)
		require.NoError(t, a.relay.GiveOffer(t.Context(), carried.ID, remote.PartNewOffer, own))
		require.NoError(t, a.relay.GiveHash(t.Context(), carried.ID, remote.PartProof, proof))
		later(2 * time.Second)
		require.Equal(t, remote.StepConfirm, a.Approval().Step)
		_, err = a.ConfirmApproval(t.Context(), approvalID(a))
		require.NoError(t, err)
		assert.Equal(t, []string{"Studio", "Phone"}, a.names(t))
	})
}

// A new PC takes part only where the listed device adds a PC, or says
// nothing of what it adds.
func TestApproval_OfAnotherKindIsNotTheNewPCs(t *testing.T) {
	for adds, mine := range map[format.Kind]bool{format.KindPC: true, "": true, format.KindPhone: false, format.KindBrowser: false} {
		around(t, func(t *testing.T, g *garam, a *pc) {
			a.turnOn(t)
			b := newPC(t, g, "Laptop")
			defer b.close()
			require.NoError(t, b.relay.BeginApproval(t.Context(), format.NewRandomID(), adds, format.WayNumbers))

			open, err := b.Approvable(t.Context())
			require.NoError(t, err)
			assert.Equal(t, mine, open, "adds %q", adds)
			_, err = b.Join(t.Context(), "Laptop", format.RoleHost)
			if mine {
				assert.NoError(t, err, "adds %q", adds)
				return
			}
			assert.ErrorIs(t, err, remote.ErrNoApproval, "adds %q", adds)
		})
	}
}

func TestApprove_TellsGaramTheKindItAdds(t *testing.T) {
	for adds, way := range map[format.Kind]format.Way{format.KindPhone: format.WayQR, format.KindBrowser: format.WayNumbers} {
		around(t, func(t *testing.T, g *garam, a *pc) {
			a.turnOn(t)
			_, err := a.Approve(t.Context(), adds, way)
			require.NoError(t, err)
			g.set(func() { assert.Equal(t, adds, g.adds) })
		})
	}
}

func TestApproval_AWayThatNeedsACameraIsRefused(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		for _, kind := range []format.Kind{format.KindPC, format.KindBrowser} {
			_, err := a.Approve(t.Context(), kind, format.WayQR)
			assert.ErrorIs(t, err, remote.ErrWay)
		}
		_, err := a.Approve(t.Context(), format.KindPhone, format.WayQR)
		require.NoError(t, err)
		synctest.Wait()
		// A garam that does not say what an approval adds: the way alone
		// keeps a PC off one that shows a code.
		g.set(func() { g.approval.Adds = "" })
		b := newPC(t, g, "Laptop")
		defer b.close()
		_, err = b.Join(t.Context(), "Laptop", format.RoleHost)
		assert.ErrorIs(t, err, remote.ErrWay)
		assert.Empty(t, b.ring.refs())
	})
}

func TestApproval_AWrongNumberEndsItAndIsCountedAcrossARestart(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		b := newPC(t, g, "Laptop")
		defer b.close()
		for i := range 5 {
			_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
			require.NoError(t, err)
			_, err = b.Join(t.Context(), "Laptop", format.RoleHost)
			require.NoError(t, err)
			later(5 * time.Second)
			assert.Nil(t, a.Approval().Other, "nothing is said of a device that was not checked")
			assert.Empty(t, a.Approval().Show, "the number it waits for is not shown")
			_, err = a.TypeNumber(t.Context(), approvalID(a), "no number")
			require.ErrorIs(t, err, format.ErrNumber)
			_, err = a.TypeNumber(t.Context(), approvalID(a), b.Approval().Show)
			require.ErrorIs(t, err, remote.ErrApprovalStep, "there is no second try")
			later(2 * time.Second)
			assert.Equal(t, remote.StepEnded, b.Approval().Step)
			assert.Empty(t, b.ring.refs(), "the keys that were made for it are gone")
			if i == 3 {
				a.restart()
			}
		}
		a.restart()
		_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		assert.ErrorIs(t, err, format.ErrTries)
		assert.Equal(t, []string{"Studio"}, a.names(t))
		later(time.Hour)
		_, err = a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		assert.NoError(t, err)
	})
}

func TestApproval_AddsNothingUnlessThePersonConfirms(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		b := newPC(t, g, "Laptop")
		defer b.close()
		_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)
		_, err = b.Join(t.Context(), "Laptop", format.RoleHost)
		require.NoError(t, err)
		_, err = a.ConfirmApproval(t.Context(), approvalID(a))
		require.ErrorIs(t, err, remote.ErrApprovalStep)
		later(5 * time.Second)
		listed, err := a.TypeNumber(t.Context(), approvalID(a), b.Approval().Show)
		require.NoError(t, err)
		_, err = b.TypeNumber(t.Context(), approvalID(b), listed.Show)
		require.NoError(t, err)

		a.ring.mu.Lock()
		a.ring.read = nil
		a.ring.mu.Unlock()
		a.person.refuse = errorx.New(errorx.KindPermissionDenied, "no")
		_, err = a.ConfirmApproval(t.Context(), approvalID(a))
		require.ErrorIs(t, err, a.person.refuse)
		assert.Zero(t, g.counted("append"))
		for _, ref := range a.ring.read {
			assert.False(t, strings.HasSuffix(ref, "/approval"), "the approval key is read before the person confirmed")
		}

		a.person.refuse = nil
		_, err = a.ConfirmApproval(t.Context(), approvalID(a))
		require.NoError(t, err, "they may confirm within the time")
		later(5 * time.Second)
		assert.Equal(t, remote.StepConfirm, b.Approval().Step)
		assert.False(t, b.status(t).On, "the new PC waits for its own person")
	})
}

func TestApproval_IsOverAfterTwoMinutes(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		b := newPC(t, g, "Laptop")
		defer b.close()
		_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)
		_, err = b.Join(t.Context(), "Laptop", format.RoleHost)
		require.NoError(t, err)
		later(5 * time.Second)
		listed, err := a.TypeNumber(t.Context(), approvalID(a), b.Approval().Show)
		require.NoError(t, err)
		_, err = b.TypeNumber(t.Context(), approvalID(b), listed.Show)
		require.NoError(t, err)
		a.person.during = func() { time.Sleep(3 * time.Minute) }
		_, err = a.ConfirmApproval(t.Context(), approvalID(a))
		assert.ErrorIs(t, err, format.ErrEnded)
		assert.Zero(t, g.counted("append"))
		assert.Equal(t, remote.StepEnded, a.Approval().Step)
		assert.Equal(t, remote.StepEnded, b.Approval().Step)
		assert.Empty(t, b.ring.refs())
	})
}

func TestApproval_ThatOneSideEndsIsOverForTheOther(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		b := newPC(t, g, "Laptop")
		defer b.close()
		_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)
		_, err = b.Join(t.Context(), "Laptop", format.RoleHost)
		require.NoError(t, err)
		later(5 * time.Second)
		_, err = a.TypeNumber(t.Context(), approvalID(a), b.Approval().Show)
		require.NoError(t, err)
		require.NoError(t, b.CancelApproval(t.Context()))
		later(2 * time.Second)
		_, err = a.ConfirmApproval(t.Context(), approvalID(a))
		assert.ErrorIs(t, err, remote.ErrApprovalStep)
		assert.Equal(t, []string{"Studio"}, a.names(t))
		assert.Empty(t, b.ring.refs())
	})
}

// garam plays the listed device to the new one: it gives a list of its
// own that has the new PC.
func TestApproval_TakesNoListButThatOfTheDeviceItChecked(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		b := newPC(t, g, "Laptop")
		defer b.close()
		_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)
		_, err = b.Join(t.Context(), "Laptop", format.RoleHost)
		require.NoError(t, err)
		later(5 * time.Second)
		listed, err := a.TypeNumber(t.Context(), approvalID(a), b.Approval().Show)
		require.NoError(t, err)
		_, err = b.TypeNumber(t.Context(), approvalID(b), listed.Show)
		require.NoError(t, err)
		_, err = b.ConfirmApproval(t.Context(), approvalID(b))
		require.NoError(t, err)

		false1 := newOther(t, format.KindPhone, "Phone")
		list, err := format.Begin(account, time.Now().UnixMilli(), false1.Device, false1.approval)
		require.NoError(t, err)
		hash, sequence := list.Newest()
		g.set(func() {
			g.place = &remote.Place{ID: list.ID(), Hash: hash, Sequence: sequence}
			g.served = func(int64) []format.Signed { return list.Entries() }
		})
		later(10 * time.Second)
		assert.False(t, b.status(t).On)
		g.set(func() { g.place, g.served = nil, nil })
		_, err = a.ConfirmApproval(t.Context(), approvalID(a))
		require.NoError(t, err)
		later(2 * time.Second)
		assert.True(t, b.status(t).Connected, "control")
	})
}

func TestApproval_AsksAgainWhereTheListChanged(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		phone := newOther(t, format.KindPhone, "Phone")
		phone.add(t, a)
		appended := g.counted("append")
		var once sync.Once
		a.person.during = func() {
			once.Do(func() {
				require.NoError(t, b.Remove(t.Context(), phone.ID()))
				synctest.Wait()
			})
		}
		err := a.Remove(t.Context(), b.self(t))
		require.ErrorIs(t, err, remote.ErrListMoved)
		assert.Equal(t, appended+1, g.counted("append"), "it signs nothing again by itself")
		assert.Equal(t, []string{"Studio", "Laptop"}, a.names(t))
		require.NoError(t, a.Remove(t.Context(), b.self(t)))
	})
}

func TestRemove_ADeviceThatIsRemovedDeletesItsKeys(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		require.NoError(t, a.Remove(t.Context(), b.self(t)))
		assert.Equal(t, []string{"Studio"}, a.names(t))
		later(time.Minute)
		// garam ended the sign-in, which may have been for another reason: no
		// key is deleted on its word.
		assert.ErrorIs(t, b.status(t).Problem, remote.ErrSignedOut)
		assert.False(t, b.status(t).Connected)
		assert.Len(t, b.ring.refs(), 4)
		assert.Equal(t, []string{"Studio", "Laptop"}, b.names(t))
		tried := g.counted("standing")
		b.restart()
		later(48 * time.Hour)
		assert.Equal(t, tried+1, g.counted("standing"), "it asks once and stands still")

		b.relay.signIn()
		b.Wake()
		synctest.Wait()
		status := b.status(t)
		assert.False(t, status.On)
		assert.False(t, status.Removed.IsZero())
		assert.Empty(t, status.Devices)
		assert.Empty(t, b.ring.refs())
		asked := g.count()
		later(time.Hour)
		assert.LessOrEqual(t, g.count()-asked, 1, "the PC that is on turns its keys, and the removed one asks nothing")
		assert.Empty(t, rows(t, b.db, "remote_entries", "remote_key_documents", "remote_receiving_keys", "remote_devices"))
	})
}

func TestRemove_OfThisPCItself(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		require.NoError(t, a.Remove(t.Context(), a.self(t)))
		synctest.Wait()
		status := a.status(t)
		assert.False(t, status.On)
		assert.True(t, status.Removed.IsZero(), "nobody has to be told of what they did here")
		assert.NoError(t, status.Problem)
		assert.Empty(t, a.ring.refs())
		assert.Equal(t, []string{"Laptop"}, b.names(t))
	})
}

// A removal counts from the entry on, whatever else garam gives.
func TestRemove_CountsAlsoWhereWhatFollowsDoesNotHold(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		require.NoError(t, b.TurnOff(t.Context()))
		laptop := b.self(t)
		require.NoError(t, a.Remove(t.Context(), laptop))
		g.set(func() {
			entries := g.list.Entries()
			broken := format.Signed{Document: []byte("{}"), Signature: make([]byte, 64)}
			g.served = func(after int64) []format.Signed { return append(slices.Clone(entries[after:]), broken) }
		})
		b.relay.signIn()
		require.NoError(t, b.TurnOn(t.Context(), remote.Begin{Name: "Laptop", Role: format.RoleBoth}))
		synctest.Wait()
		assert.False(t, b.status(t).On)
		assert.Empty(t, b.ring.refs())
	})
}

func TestRemove_AnAnswerThatWasLostIsReadFromTheList(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		lost := errorx.New(errorx.KindUnavailable, "lost")
		g.set(func() { g.after["append"] = func() error { return lost } })
		assert.NoError(t, a.Remove(t.Context(), b.self(t)))
		assert.Equal(t, []string{"Studio"}, a.names(t))
	})
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		lost := errorx.New(errorx.KindUnavailable, "lost")
		g.set(func() { g.answer["append"] = func() error { return lost } })
		assert.ErrorIs(t, a.Remove(t.Context(), b.self(t)), lost)
		assert.Equal(t, []string{"Studio", "Laptop"}, a.names(t), "it acts by no entry that garam did not take")
	})
}

// A browser that signed out is taken out with the next entry that is
// signed for another reason, and the person is shown both.
func TestRemove_TakesOutTheBrowsersThatLeft(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		browser := newOther(t, format.KindBrowser, "Firefox")
		browser.add(t, a)
		browser.leave(t, g)
		synctest.Wait()
		a.restart()
		devices := a.status(t).Devices
		require.Len(t, devices, 3)
		assert.True(t, devices[2].Left, "also after a restart")
		assert.False(t, devices[1].Left)

		require.NoError(t, a.Remove(t.Context(), b.self(t)))
		assert.Equal(t, []string{"Studio"}, a.names(t))
		act := a.person.last()
		require.Len(t, act.Left, 1)
		assert.Equal(t, "Firefox", act.Left[0].Name)
	})
}

func TestStatus_TellsOfANewDeviceUntilThePersonSawIt(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		assert.False(t, b.status(t).Devices[0].New, "a new PC is not told of those that were there")
		phone := newOther(t, format.KindPhone, "Phone")
		phone.add(t, a)
		tablet := newOther(t, format.KindPhone, "Tablet")
		tablet.add(t, a)
		for _, one := range []*pc{a, b} {
			one.restart()
			devices := one.status(t).Devices
			require.Len(t, devices, 4)
			assert.True(t, devices[2].New)
			assert.Equal(t, a.self(t), devices[2].By)
			assert.False(t, devices[2].Added.IsZero())
			require.NoError(t, one.Told(t.Context(), devices[2].ID))
			one.restart()
			devices = one.status(t).Devices
			assert.False(t, devices[2].New)
			assert.True(t, devices[3].New, "the person said nothing of this one")
		}
	})
}

func TestFollow_AForkStopsRemoteUseUntilThePersonChooses(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		// Two entries of the one device on top of the same one, which
		// only a garam or a copied key brings about.
		entries := g.list.Entries()
		phone := newOther(t, format.KindPhone, "Phone")
		phone.add(t, a)
		b.stop()
		first, err := format.ReadList(account, entries, nil)
		require.NoError(t, err)
		key := keyOf(t, a, "approval")
		fork, err := first.SignRemove(b.self(t), time.Now().UnixMilli(), a.self(t), key)
		require.NoError(t, err)
		forked := append(slices.Clone(entries), fork)
		hash := format.PurposeListEntry.Hash(fork.Document)
		b.start()
		synctest.Wait()
		require.True(t, b.status(t).Connected)
		g.set(func() {
			g.place = &remote.Place{ID: g.list.ID(), Hash: hash, Sequence: int64(len(forked))}
			g.served = func(after int64) []format.Signed { return forked[after:] }
		})
		g.drop()
		later(time.Minute)
		status := b.status(t)
		assert.Equal(t, remote.StoppedFork, status.Stopped)
		assert.False(t, status.Connected)
		assert.True(t, status.On)

		g.set(func() { g.place, g.served = nil, nil })
		asked := g.counted("follow")
		b.restart()
		later(24 * time.Hour)
		assert.Equal(t, remote.StoppedFork, b.status(t).Stopped, "it does not begin again by itself")
		require.NoError(t, b.TurnOn(t.Context(), remote.Begin{Name: "Laptop", Role: format.RoleBoth}))
		synctest.Wait()
		assert.False(t, b.status(t).Connected, "nor by its switch")
		assert.ErrorIs(t, b.Remove(t.Context(), phone.ID()), remote.ErrStopped)
		b.person.refuse = errorx.New(errorx.KindPermissionDenied, "no")
		assert.ErrorIs(t, b.GoOn(t.Context()), b.person.refuse)
		assert.Equal(t, remote.StoppedFork, b.status(t).Stopped)
		b.person.refuse = nil
		require.NoError(t, b.GoOn(t.Context()))
		synctest.Wait()
		assert.True(t, b.status(t).Connected)
		assert.Equal(t, []string{"Studio", "Laptop", "Phone"}, b.names(t))
		assert.Greater(t, g.counted("follow"), asked)
	})
}

func keyOf(t *testing.T, p *pc, name string) *ecdsa.PrivateKey {
	t.Helper()
	p.ring.mu.Lock()
	defer p.ring.mu.Unlock()
	for ref, value := range p.ring.values {
		if strings.HasSuffix(ref, "/"+name) {
			var raw format.Bytes
			require.NoError(t, raw.UnmarshalText([]byte(string(value))))
			key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
			require.NoError(t, err)
			return key
		}
	}
	t.Fatal("the keyring has no key " + name)
	return nil
}

func TestFollow_AnOlderListIsRefusedAlsoAfterARestart(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		b.stop()
		whole := g.list.Entries()
		g.set(func() {
			g.place = &remote.Place{ID: g.list.ID(), Hash: g.list.ID(), Sequence: 1}
			g.served = func(after int64) []format.Signed { return whole[min(after, 1):1] }
		})
		g.drop()
		b.start()
		later(time.Minute)
		for _, one := range []*pc{a, b} {
			assert.ErrorIs(t, one.status(t).Problem, format.ErrOlder)
			assert.Equal(t, []string{"Studio", "Laptop"}, one.names(t))
			assert.Empty(t, one.status(t).Stopped)
		}
		g.set(func() { g.place, g.served = nil, nil })
		later(time.Minute)
		assert.True(t, a.status(t).Connected)
		assert.True(t, b.status(t).Connected)
	})
}

func TestTurnKeys_AWeekAndEightDays(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		self := a.self(t)
		number := func() int64 {
			var d struct{ Keys []struct{ Number int64 } }
			require.NoError(t, json.Unmarshal(g.documents[self].Document, &d))
			return d.Keys[0].Number
		}
		later(7*24*time.Hour - 3*time.Hour)
		assert.EqualValues(t, 1, number())
		assert.Equal(t, refsOf(1), a.ring.refs())
		later(4 * time.Hour)
		assert.EqualValues(t, 3, number())
		assert.Equal(t, refsOf(1, 2), a.ring.refs())
		later(7*24*time.Hour - 2*time.Hour)
		assert.Equal(t, refsOf(1, 2), a.ring.refs(), "the old one is kept for 8 days")
		later(26*time.Hour + time.Hour)
		assert.EqualValues(t, 5, number())
		assert.Equal(t, refsOf(2, 3), a.ring.refs())

		// The other PC took each new document, and a restart keeps it.
		var kept int
		require.NoError(t, b.db.QueryRow("SELECT count(*) FROM remote_key_documents WHERE device = ? AND document = ?", self[:], []byte(g.documents[self].Document)).Scan(&kept))
		assert.Equal(t, 1, kept)
	})
}

// A PC that was off takes what waits before it gives out a new key.
func TestTurnKeys_AfterALongTimeOff(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		a.stop()
		later(30 * 24 * time.Hour)
		g.set(func() {
			g.answer["publish"] = func() error {
				assert.Equal(t, 2, g.calls["follow"], "the connection was not open")
				return nil
			}
		})
		a.start()
		synctest.Wait()
		assert.Equal(t, 1, g.counted("publish"))
		assert.Equal(t, refsOf(1, 2), a.ring.refs())
	})
}

func TestTurnKeys_ADocumentWhoseAnswerWasLostIsGivenAgain(t *testing.T) {
	for name, restarted := range map[string]bool{"in the same run": false, "after a restart": true} {
		t.Run(name, func(t *testing.T) {
			around(t, func(t *testing.T, g *garam, a *pc) {
				a.turnOn(t)
				g.set(func() { g.after["publish"] = func() error { return errorx.New(errorx.KindUnavailable, "lost") } })
				later(7*24*time.Hour + time.Minute)
				require.Equal(t, 1, g.counted("publish"))
				g.set(func() { delete(g.after, "publish") })
				if restarted {
					a.restart()
				}
				later(time.Hour)
				assert.Equal(t, 2, g.counted("publish"))
				assert.Equal(t, refsOf(1, 2), a.ring.refs(), "it is the same key")
				assert.NoError(t, a.status(t).Problem)
				later(24 * time.Hour)
				assert.Equal(t, 2, g.counted("publish"))
			})
		})
	}
}

func TestTurnKeys_AClockThatWasAhead(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		_, err := a.db.Exec("UPDATE remote_receiving_keys SET made_at = made_at + ?", (365 * 24 * time.Hour).Milliseconds())
		require.NoError(t, err)
		later(2 * time.Hour)
		assert.Equal(t, 1, g.counted("publish"), "a key made by a clock a year ahead does not last a year")
	})
}

func TestConnect_AnEarlierCopyOfThisPCDoesNotGoOn(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		kept := rows(t, a.db, "remote_key_documents")
		require.Len(t, kept, 1)
		later(7*24*time.Hour + time.Hour)
		require.Equal(t, 1, g.counted("publish"))
		a.stop()
		first, _ := g.list.Device(a.self(t))
		_, err := a.db.Exec("UPDATE remote_key_documents SET document = ?, signature = ?", []byte(first.KeyDocument.Document), []byte(first.KeyDocument.Signature))
		require.NoError(t, err)
		_, err = a.db.Exec("DELETE FROM remote_receiving_keys WHERE number > 2")
		require.NoError(t, err)
		a.start()
		later(time.Hour)
		assert.ErrorIs(t, a.status(t).Problem, remote.ErrEarlierCopy)
		assert.False(t, a.status(t).Connected)
	})
}

func TestConnect_WithoutItsKeysItAsksNothing(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		a.stop()
		a.ring.mu.Lock()
		clear(a.ring.values)
		a.ring.mu.Unlock()
		asked := g.count()
		a.start()
		later(time.Minute)
		assert.ErrorIs(t, a.status(t).Problem, remote.ErrKeyGone)
		read := len(a.ring.read)
		later(time.Hour)
		assert.Len(t, a.ring.read, read, "the keyring is not asked again and again")
		assert.Equal(t, asked, g.count())

		// Forgetting it is the way on, and then an approval.
		require.NoError(t, a.Forget(t.Context()))
		assert.False(t, a.status(t).On)
		assert.Empty(t, a.status(t).Devices)
	})
}

func TestConnect_AnotherAccountIsNotMixedIn(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		a.stop()
		claimed := g.counted("claim")
		a.relay.account = "grn:acc-2"
		a.start()
		later(time.Minute)
		assert.ErrorIs(t, a.status(t).Problem, remote.ErrOtherAccount)
		assert.Equal(t, claimed, g.counted("claim"))
		assert.ErrorIs(t, a.Remove(t.Context(), a.self(t)), remote.ErrOtherAccount)
		assert.Zero(t, g.counted("append"))
		asked := g.count()
		later(time.Hour)
		assert.LessOrEqual(t, g.count()-asked, 5, "it is not asked again and again")
		a.stop()
		a.relay.account = account
		a.start()
		synctest.Wait()
		assert.True(t, a.status(t).Connected)
	})
}

// A connection that ends is opened anew after 1 second, doubling to 30
// with a random part, and at once where another person signed in.
func TestRun_OpensALostConnectionAnew(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		later(2 * time.Minute)
		g.drop()
		later(time.Second - time.Millisecond)
		assert.Equal(t, 1, g.counted("follow"))
		later(500*time.Millisecond + 2*time.Millisecond)
		assert.Equal(t, 2, g.counted("follow"))
		later(2 * time.Minute)

		g.set(func() { g.answer["standing"] = func() error { return errorx.New(errorx.KindUnavailable, "down") } })
		g.drop()
		began := time.Now()
		var tries []time.Duration
		for asked := g.counted("standing"); time.Since(began) < 10*time.Minute; {
			later(100 * time.Millisecond)
			if now := g.counted("standing"); now > asked {
				asked = now
				tries = append(tries, time.Since(began))
			}
		}
		for i, least := range []time.Duration{1, 2, 4, 8, 16, 30, 30} {
			wait := tries[i]
			if i > 0 {
				wait -= tries[i-1]
			}
			least *= time.Second
			assert.GreaterOrEqual(t, wait, least-200*time.Millisecond, i)
			assert.LessOrEqual(t, wait, least*3/2+200*time.Millisecond, i)
		}
		g.set(func() { delete(g.answer, "standing") })
		a.Wake()
		synctest.Wait()
		assert.True(t, a.status(t).Connected)

		// One where garam has nothing for this PC is asked seldom, and one
		// where nobody is signed in not before somebody is.
		for most, err := range map[int]error{4: remote.ErrUnserved, 0: errorx.New(errorx.KindUnauthenticated, "sign in")} {
			g.set(func() { g.answer["standing"] = func() error { return err } })
			g.drop()
			later(2 * time.Minute)
			asked := g.count()
			later(time.Hour)
			assert.LessOrEqual(t, g.count()-asked, most)
			g.set(func() { delete(g.answer, "standing") })
			a.Wake()
			synctest.Wait()
		}
	})
}

// No private key is in the database, in the log or in an error.
func TestKeys_AreInTheKeyringAlone(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		later(8 * 24 * time.Hour)
		for _, one := range []*pc{a, b} {
			path := databasePath(t, one.db)
			_, err := one.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
			require.NoError(t, err)
			held, err := os.ReadFile(path)
			require.NoError(t, err)
			one.ring.mu.Lock()
			values := maps.Clone(one.ring.values)
			one.ring.mu.Unlock()
			require.Len(t, values, 6)
			for ref, value := range values {
				var raw format.Bytes
				require.NoError(t, raw.UnmarshalText([]byte(string(value))))
				assert.NotContains(t, string(held), string(raw), ref)
				assert.NotContains(t, string(held), string(value), ref)
				assert.NotContains(t, one.log.String(), string(value), ref)
				assert.NotContains(t, fmt.Sprintf("%v %+v %#v %s", value, value, value, value), string(value))
			}
			assert.Contains(t, string(held), "Laptop", "control")
		}
	})
}

func TestSecret_IsPrintedAsNone(t *testing.T) {
	var log bytes.Buffer
	secret := remote.Secret("k-e-y")
	slog.New(slog.NewJSONHandler(&log, nil)).Info("kept", "value", secret, "in", struct{ V remote.Secret }{secret})
	assert.NotContains(t, log.String(), "k-e-y")
	assert.Contains(t, log.String(), "[secret]")
}

func databasePath(t *testing.T, db *sql.DB) string {
	t.Helper()
	var n int
	var name, path string
	require.NoError(t, db.QueryRow("PRAGMA database_list").Scan(&n, &name, &path))
	return path
}

// rows are the rows of tables, each as text.
func rows(t *testing.T, db *sql.DB, tables ...string) []string {
	t.Helper()
	var all []string
	for _, table := range tables {
		found, err := db.Query("SELECT '" + table + " ' || folder FROM " + table)
		require.NoError(t, err)
		for found.Next() {
			var one string
			require.NoError(t, found.Scan(&one))
			all = append(all, one)
		}
		require.NoError(t, found.Close())
	}
	return all
}

func TestTurnOff_EndsAnApproval(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)
		require.NoError(t, a.TurnOff(t.Context()))
		synctest.Wait()
		asked := g.count()
		later(3 * time.Minute)
		assert.Equal(t, asked, g.count())
		assert.Equal(t, remote.StepEnded, a.Approval().Step)
		assert.Nil(t, g.approval)
	})
}

// A PC that is taken into a list begun anew leaves its old one, with new
// keys (Section 4.1).
func TestJoin_LeavesTheListItFollowed(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		was := a.self(t)
		b := newPC(t, g, "Laptop")
		defer b.close()
		require.NoError(t, b.TurnOn(t.Context(), remote.Begin{Name: "Laptop", Role: format.RoleHost, Anew: true}))
		synctest.Wait()
		approve(t, b, a)
		act := a.person.last()
		assert.Equal(t, remote.ActLeave, act.Kind)
		require.Len(t, act.Leaves, 1)
		assert.Equal(t, was, act.Leaves[0].ID())
		assert.Equal(t, []string{"Laptop", "Studio"}, a.names(t))
		assert.NotEqual(t, was, a.self(t))
		assert.Equal(t, refsOf(1), a.ring.refs(), "the old keys are gone")
		assert.True(t, a.status(t).Connected)
	})
}

func TestDiscard_DeletesKeysAndListWithoutAskingThePerson(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		a.person.refuse = errorx.New(errorx.KindPermissionDenied, "no")

		require.NoError(t, a.Discard(t.Context()))

		synctest.Wait()
		status := a.status(t)
		assert.False(t, status.On)
		assert.Empty(t, status.Devices)
		assert.Empty(t, a.ring.refs())
		assert.Zero(t, g.connected())
	})
}

// What is kept of an account is told to nobody else, asked of garam or
// not.
func TestStatus_TellsAnotherAccountNothingOfTheList(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		require.Equal(t, []string{"Studio"}, a.names(t))
		for _, who := range []string{"grn:user/eve", ""} {
			a.who.Store(&who)
			asked := g.count()

			assert.Empty(t, a.status(t).Devices, "signed in as %q", who)
			waiting, err := a.Waiting(t.Context())
			require.NoError(t, err)
			assert.Empty(t, waiting)
			assert.Equal(t, asked, g.count())
		}
		a.who.Store(nil)
		assert.Equal(t, []string{"Studio"}, a.names(t), "and is its owner's again")
	})
}

// Keys that a locked keyring does not let go are deleted later.
func TestForget_DeletesTheKeysOnceTheKeyringLetsThem(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		a.person.refuse = errorx.New(errorx.KindPermissionDenied, "no")
		require.ErrorIs(t, a.Forget(t.Context()), a.person.refuse)
		assert.True(t, a.status(t).Connected)
		a.person.refuse = nil

		a.ring.refuseWith(remote.ErrKeyringLocked)
		require.NoError(t, a.Forget(t.Context()))
		synctest.Wait()
		assert.False(t, a.status(t).On)
		assert.Zero(t, g.connected())
		assert.Len(t, a.ring.refs(), 4)
		a.ring.refuseWith(nil)
		asked := g.count()
		a.restart()
		assert.Empty(t, a.ring.refs())
		assert.Equal(t, asked, g.count())
	})
}

// garam gives out a key of its own for a device, and an older one.
func TestLearn_TakesNoKeyThatTheDeviceDidNotSign(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		phone := newOther(t, format.KindPhone, "Phone")
		phone.add(t, a)
		kept := func() string {
			var document []byte
			id := phone.ID()
			if err := b.db.QueryRow("SELECT document FROM remote_key_documents WHERE device = ?", id[:]).Scan(&document); err != nil {
				return ""
			}
			return string(document)
		}
		give := func(document format.Signed) {
			g.set(func() {
				g.documents[phone.ID()] = document
				g.tell(remote.Event{Keys: true})
			})
			synctest.Wait()
		}
		second, third := phone.document(t, 2), phone.document(t, 3)
		give(third)
		assert.Equal(t, string(third.Document), kept())
		give(second)
		assert.Equal(t, string(third.Document), kept())
		forged := phone
		forged.identity = newOther(t, format.KindPhone, "").identity
		give(forged.document(t, 4))
		assert.Equal(t, string(third.Document), kept())
		b.restart()
		assert.Equal(t, string(third.Document), kept())
		assert.True(t, b.status(t).Connected)
		give(phone.document(t, 5))
		assert.NotEqual(t, string(third.Document), kept(), "control")
	})
}

func TestTurnKeys_ANewerDocumentOfItsOwnEndsTheConnection(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		g.set(func() { g.answer["publish"] = func() error { return remote.ErrSequence } })
		later(7*24*time.Hour + time.Hour)
		assert.ErrorIs(t, a.status(t).Problem, remote.ErrEarlierCopy)
		assert.Zero(t, g.connected())
		assert.Equal(t, 1, g.counted("claim"), "it does not connect again to learn that")
		asked := g.count()
		later(24 * time.Hour)
		assert.Equal(t, asked, g.count())
	})
}

func TestLearn_GivesItsKeyAgainToAGaramThatLostIt(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		self := a.self(t)
		later(7*24*time.Hour + time.Hour)
		newest := g.documents[self]
		first, _ := g.list.Device(self)
		require.NotEqual(t, newest, first.KeyDocument)
		g.set(func() { g.documents[self] = first.KeyDocument })
		a.restart()
		assert.Equal(t, newest, g.documents[self])
	})
}

func TestFollow_TakesNoOtherList(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		at := *g.at()
		at.ID[0]++
		g.set(func() { g.place = &at })
		a.restart()
		assert.ErrorIs(t, a.status(t).Problem, remote.ErrOtherList)
		assert.False(t, a.status(t).Connected)
	})
}

func TestFollow_KeepsWhatHeldBeforeWhatDidNot(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		b.stop()
		phone := newOther(t, format.KindPhone, "Phone")
		phone.add(t, a)
		entries := g.list.Entries()
		broken, err := g.list.SignRemove(phone.ID(), time.Now().UnixMilli(), a.self(t), newOther(t, format.KindPhone, "").approval)
		require.NoError(t, err)
		g.set(func() {
			g.place = &remote.Place{ID: g.list.ID(), Hash: format.PurposeListEntry.Hash(broken.Document), Sequence: 4}
			g.served = func(after int64) []format.Signed { return append(slices.Clone(entries), broken)[after:] }
		})
		b.start()
		synctest.Wait()
		assert.False(t, b.status(t).Connected)
		assert.Equal(t, []string{"Studio", "Laptop", "Phone"}, b.names(t))
	})
}

// garam says that it took an entry and gives out a list without it.
func TestRemove_IsDoneOnlyOnceTheListHasIt(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		at := g.at()
		g.set(func() { g.place = at })
		assert.ErrorIs(t, a.Remove(t.Context(), b.self(t)), remote.ErrListMoved)
		assert.Equal(t, []string{"Studio", "Laptop"}, a.names(t))
	})
}

// The app ended while a new device was being approved.
func TestRun_DiscardsADeviceThatWasNeverApproved(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.stop()
		kept := sqlite.New(a.db)
		require.NoError(t, kept.Make(t.Context(), "made", account))
		require.NoError(t, a.ring.Set(t.Context(), "remote-device/made/identity", "key"))
		a.start()
		synctest.Wait()
		assert.Empty(t, a.ring.refs())
		assert.Zero(t, g.count())
	})
}

func TestApproval_ThatAnotherTookThePlaceOfIsOver(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)
		g.set(func() { g.approval = &remote.Carried{ID: format.NewRandomID(), Way: format.WayNumbers} })
		later(3 * time.Second)
		assert.Equal(t, remote.StepEnded, a.Approval().Step)
	})
}

func TestApproval_EndsOnTheNewDeviceAtTheSameTime(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		b := newPC(t, g, "Laptop")
		defer b.close()
		_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)
		a.stop()
		_, err = b.Join(t.Context(), "Laptop", format.RoleBoth)
		require.NoError(t, err)
		open := *g.approval
		g.set(func() { g.answer["open approval"] = func() error { g.approval = &open; return nil } })
		later(format.ApprovalLasts + 2*time.Second)
		assert.Equal(t, remote.StepEnded, b.Approval().Step)
		assert.Empty(t, b.Approval().Code+b.Approval().Show)
		assert.Empty(t, b.ring.refs())
	})
}

func TestApproval_CancelledWhileThePersonIsAskedAddsNothing(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		a.person.during = func() {
			if a.person.last().Kind == remote.ActAdd {
				assert.NoError(t, a.CancelApproval(t.Context()))
			}
		}
		newOther(t, format.KindPhone, "Phone").tryAdd(t, a, format.ErrEnded)
		assert.Equal(t, []string{"Studio"}, a.names(t))
	})
}

func TestApproval_ANewDeviceThatWasRemovedAtOnceIsNone(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		b := newPC(t, g, "Laptop")
		defer b.close()
		_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)
		_, err = b.Join(t.Context(), "Laptop", format.RoleBoth)
		require.NoError(t, err)
		later(5 * time.Second)
		listed, err := a.TypeNumber(t.Context(), approvalID(a), b.Approval().Show)
		require.NoError(t, err)
		_, err = b.TypeNumber(t.Context(), approvalID(b), listed.Show)
		require.NoError(t, err)
		added, err := a.ConfirmApproval(t.Context(), approvalID(a))
		require.NoError(t, err)
		require.NoError(t, a.Remove(t.Context(), added.Other.ID()))
		_, err = b.ConfirmApproval(t.Context(), approvalID(b))
		require.NoError(t, err)
		later(5 * time.Minute)
		assert.Equal(t, remote.StepEnded, b.Approval().Step)
		assert.Empty(t, b.ring.refs())
		assert.False(t, b.status(t).On)
	})
}

func TestApproval_ACodeIsNotShownOnceItsTimeIsOver(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		shown, err := a.Approve(t.Context(), format.KindPhone, format.WayQR)
		require.NoError(t, err)
		require.NotEmpty(t, shown.Code)
		later(format.ApprovalLasts + 2*time.Second)
		assert.Equal(t, remote.StepEnded, a.Approval().Step)
		assert.Empty(t, a.Approval().Code)
	})
}

// Where garam's answer to its own removal was lost, the PC learns of it
// as of one by another device, and nobody has to be told of it.
func TestRemove_OfThisPCItselfWhoseAnswerWasLost(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		lost := errorx.New(errorx.KindUnavailable, "lost")
		g.set(func() { g.after["append"] = func() error { return lost } })
		assert.ErrorIs(t, a.Remove(t.Context(), a.self(t)), lost)
		assert.Len(t, a.ring.refs(), 4)
		a.relay.signIn()
		a.Wake()
		synctest.Wait()
		assert.False(t, a.status(t).On)
		assert.True(t, a.status(t).Removed.IsZero())
		assert.Empty(t, a.ring.refs())
	})
}

// The app ended between the entry that removed this PC and the deletion
// of its keys.
func TestRemove_ThatWasCutShortIsFinished(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		_, err := b.db.Exec("CREATE TRIGGER cut BEFORE UPDATE OF state ON remote_devices BEGIN SELECT RAISE(ABORT, 'cut'); END")
		require.NoError(t, err)
		require.NoError(t, a.Remove(t.Context(), b.self(t)))
		b.relay.signIn()
		b.Wake()
		synctest.Wait()
		require.Len(t, b.ring.refs(), 4)
		require.Equal(t, []string{"Studio"}, b.names(t), "the entry is kept")
		b.stop()
		_, err = b.db.Exec("DROP TRIGGER cut")
		require.NoError(t, err)
		asked := g.count()
		b.start()
		synctest.Wait()
		assert.False(t, b.status(t).On)
		assert.False(t, b.status(t).Removed.IsZero())
		assert.Empty(t, b.ring.refs())
		assert.Equal(t, asked, g.count(), "what is kept here is enough")
	})
}

// What garam gave out is acted on, also where who asked for it has gone.
func TestFollow_IsFinishedWhereTheCallIsOver(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		b.stop()
		require.NoError(t, a.Remove(t.Context(), b.self(t)))
		b.relay.signIn()
		ctx, cancel := context.WithCancel(t.Context())
		g.set(func() { g.answer["entries"] = func() error { cancel(); return nil } })
		_, err := b.Approve(ctx, format.KindPhone, format.WayQR)
		assert.ErrorIs(t, err, remote.ErrOff)
		assert.Empty(t, b.ring.refs())
		b.start()
	})
}

// A step of the person's that comes upon a fork or a removal ends the
// connection too.
func TestFollow_AStopEndsTheConnectionThatIsOpen(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		phone := newOther(t, format.KindPhone, "Phone")
		before := g.list.Entries()
		phone.add(t, a)
		first, err := format.ReadList(account, before, nil)
		require.NoError(t, err)
		fork, err := first.SignRemove(a.self(t), time.Now().UnixMilli(), a.self(t), keyOf(t, a, "approval"))
		require.NoError(t, err)
		forked := append(slices.Clone(before), fork)
		require.Equal(t, 1, g.connected())
		g.set(func() {
			g.place = &remote.Place{ID: g.list.ID(), Hash: format.PurposeListEntry.Hash(fork.Document), Sequence: int64(len(forked))}
			g.served = func(after int64) []format.Signed { return forked[after:] }
		})
		_, err = a.Approve(t.Context(), format.KindPhone, format.WayQR)
		require.ErrorIs(t, err, remote.ErrStopped)
		require.Equal(t, remote.StoppedFork, a.status(t).Stopped)
		asked := g.counted("standing")
		_, err = a.Approve(t.Context(), format.KindPhone, format.WayQR)
		require.ErrorIs(t, err, remote.ErrStopped)
		require.Equal(t, asked, g.counted("standing"), "garam is not asked again")
		synctest.Wait()
		assert.Zero(t, g.connected())
	})
}

func TestSweep_DeletesWhatTheKeyringHeldBack(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		held := func() {
			t.Helper()
			g.set(func() { g.list = nil })
			a.turnOn(t)
			a.ring.refuseWith(remote.ErrKeyringLocked)
			require.NoError(t, a.Forget(t.Context()))
			synctest.Wait()
			require.Len(t, a.ring.refs(), 4)
			a.ring.refuseWith(nil)
		}
		held()
		a.Wake()
		synctest.Wait()
		assert.Empty(t, a.ring.refs(), "as it would connect")

		held()
		a.person.refuse = errorx.New(errorx.KindPermissionDenied, "no")
		require.Error(t, a.TurnOn(t.Context(), remote.Begin{Name: "Studio", Role: format.RoleHost}))
		assert.Empty(t, a.ring.refs(), "once the keyring is open")
		a.person.refuse = nil
	})
}

func TestRun_DiscardsWhatItCouldNotBefore(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.stop()
		require.NoError(t, sqlite.New(a.db).Make(t.Context(), "made", account))
		require.NoError(t, a.ring.Set(t.Context(), "remote-device/made/identity", "key"))
		_, err := a.db.Exec("CREATE TRIGGER cut BEFORE UPDATE OF state ON remote_devices BEGIN SELECT RAISE(ABORT, 'cut'); END")
		require.NoError(t, err)
		a.start()
		synctest.Wait()
		require.Len(t, a.ring.refs(), 1)
		_, err = a.db.Exec("DROP TRIGGER cut")
		require.NoError(t, err)
		a.Wake()
		synctest.Wait()
		assert.Empty(t, a.ring.refs())
		a.turnOn(t)
		assert.Len(t, a.ring.refs(), 4)
		assert.Len(t, rows(t, a.db, "remote_devices"), 1)
	})
}

// What an earlier run left is ended late, and never takes the device of
// an approval that is under way with it.
func TestRun_DiscardsNoDeviceOfThisRun(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		b := newPC(t, g, "Laptop")
		defer b.close()
		b.stop()
		require.NoError(t, sqlite.New(b.db).Make(t.Context(), "made", account))
		_, err := b.db.Exec("CREATE TRIGGER cut BEFORE UPDATE OF state ON remote_devices BEGIN SELECT RAISE(ABORT, 'cut'); END")
		require.NoError(t, err)
		b.start()
		synctest.Wait()
		_, err = a.Approve(t.Context(), format.KindPC, format.WayNumbers)
		require.NoError(t, err)
		b.person.during = func() {
			_, err := b.db.Exec("DROP TRIGGER cut")
			assert.NoError(t, err)
		}
		_, err = b.Join(t.Context(), "Laptop", format.RoleBoth)
		require.NoError(t, err)
		b.Wake()
		synctest.Wait()
		assert.Len(t, b.ring.refs(), 4)
		assert.Len(t, rows(t, b.db, "remote_devices"), 1)
	})
}

// Another device adds an entry between the removal of a browser that
// left and the entry the person confirmed.
func TestSign_StopsWhereTheListWentOnBetweenItsEntries(t *testing.T) {
	around2(t, func(t *testing.T, g *garam, a, b *pc) {
		phone := newOther(t, format.KindPhone, "Phone")
		phone.add(t, a)
		browser := newOther(t, format.KindBrowser, "Firefox")
		browser.add(t, a)
		browser.leave(t, g)
		synctest.Wait()
		key := keyOf(t, a, "approval")
		g.set(func() {
			g.after["append"] = func() error {
				delete(g.after, "append")
				entry, err := g.list.SignRemove(phone.ID(), time.Now().UnixMilli(), a.self(t), key)
				require.NoError(t, err)
				return g.taken(entry)
			}
		})
		assert.ErrorIs(t, a.Remove(t.Context(), b.self(t)), remote.ErrListMoved)
		assert.Equal(t, []string{"Studio", "Laptop"}, a.names(t))
	})
}

// Two documents of one number are a key that was used by two copies.
func TestLearn_AnotherDocumentOfItsOwnEndsRemoteUse(t *testing.T) {
	for name, sequence := range map[string]int64{"of the same number": 1, "with another key under a number": 2} {
		t.Run(name, func(t *testing.T) {
			around(t, func(t *testing.T, g *garam, a *pc) {
				a.turnOn(t)
				self := a.self(t)
				first, err := ecdh.X25519().GenerateKey(rand.Reader)
				require.NoError(t, err)
				second, err := ecdh.P256().GenerateKey(rand.Reader)
				require.NoError(t, err)
				other, err := format.KeyDocument{
					Account: account, At: time.Now().UnixMilli(), Device: self, Sequence: sequence,
					Keys: []format.ReceivingKey{
						{Key: first.PublicKey().Bytes(), Number: 1, Suites: []int64{format.SuiteChaCha}},
						{Key: second.PublicKey().Bytes(), Number: 2, Suites: []int64{format.SuiteAES}},
					},
				}.Sign(keyOf(t, a, "identity"))
				require.NoError(t, err)
				g.set(func() { g.documents[self] = other })
				g.drop()
				later(time.Minute)
				assert.ErrorIs(t, a.status(t).Problem, remote.ErrEarlierCopy)
				asked := g.count()
				later(24 * time.Hour)
				assert.Equal(t, asked, g.count())
			})
		})
	}
}

// A connection that is lost again and again as soon as it is ready is
// opened anew more and more seldom.
func TestRun_WaitsLongerWhereNoConnectionHolds(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		for range 11 * 60 {
			later(time.Second)
			g.drop()
		}
		assert.LessOrEqual(t, g.counted("follow"), 6+22)
	})
}

// The time of an approval is the wall clock's: it goes on while the
// computer sleeps, and one that went back ends the approval.
func TestApproval_IsOverByTheWallClock(t *testing.T) {
	for name, ahead := range map[string]time.Duration{"slept": format.ApprovalLasts, "went back": -10 * time.Second} {
		t.Run(name, func(t *testing.T) {
			around(t, func(t *testing.T, g *garam, a *pc) {
				a.turnOn(t)
				b := newPC(t, g, "Laptop")
				defer b.close()
				_, err := a.Approve(t.Context(), format.KindPC, format.WayNumbers)
				require.NoError(t, err)
				_, err = b.Join(t.Context(), "Laptop", format.RoleBoth)
				require.NoError(t, err)
				later(5 * time.Second)
				listed, err := a.TypeNumber(t.Context(), approvalID(a), b.Approval().Show)
				require.NoError(t, err)
				_, err = b.TypeNumber(t.Context(), approvalID(b), listed.Show)
				require.NoError(t, err)
				a.ahead.Store(int64(ahead))
				b.ahead.Store(int64(ahead))
				_, err = b.ConfirmApproval(t.Context(), approvalID(b))
				assert.ErrorIs(t, err, format.ErrEnded)
				later(time.Second)
				assert.Equal(t, remote.StepEnded, a.Approval().Step)
				assert.Equal(t, remote.StepEnded, b.Approval().Step)
				assert.Empty(t, b.ring.refs())
			})
		})
	}
}

// The other clock stands still while the computer sleeps, so that no
// time that is compared may have a reading of it.
func TestApproval_KeepsNoReadingOfTheOtherClock(t *testing.T) {
	a := newPC(t, newGaram(), "Studio")
	t.Cleanup(func() { a.stop(); _ = a.db.Close() })
	require.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: "Studio", Role: format.RoleHost}))
	require.Contains(t, time.Now().String(), "m=", "control")
	shown, err := a.Approve(t.Context(), format.KindPhone, format.WayQR)
	require.NoError(t, err)
	assert.NotContains(t, shown.Ends.String(), "m=")
	require.NoError(t, a.CancelApproval(t.Context()))
}

func TestRemove_OfThisPCItselfIsFinishedWhereTheCallIsOver(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		a.turnOn(t)
		newOther(t, format.KindPhone, "Phone").add(t, a)
		ctx, cancel := context.WithCancel(t.Context())
		g.set(func() { g.after["append"] = func() error { cancel(); return nil } })
		require.NoError(t, a.Remove(ctx, a.self(t)))
		assert.False(t, a.status(t).On)
		assert.Empty(t, a.ring.refs())
	})
}

// The person confirmed joining a list and not leaving the one this PC
// came into meanwhile.
func TestJoin_LeavesNoListThePersonWasNotToldOf(t *testing.T) {
	around(t, func(t *testing.T, g *garam, a *pc) {
		b := newPC(t, g, "Laptop")
		defer b.close()
		b.person.during = func() {
			b.person.mu.Lock()
			b.person.during = nil
			b.person.mu.Unlock()
			b.turnOn(t)
			assert.NoError(t, a.TurnOn(t.Context(), remote.Begin{Name: "Studio", Role: format.RoleHost, Anew: true}))
		}
		_, err := b.Join(t.Context(), "Laptop", format.RoleBoth)
		assert.ErrorIs(t, err, remote.ErrListMoved)
		assert.Equal(t, []string{"Laptop"}, b.names(t))
		assert.Len(t, b.ring.refs(), 4)
	})
}

// approvalID is the approval p is at, or none.
func approvalID(p interface{ Approval() *remote.Approval }) format.RandomID {
	if a := p.Approval(); a != nil {
		return a.ID
	}
	return format.RandomID{}
}
