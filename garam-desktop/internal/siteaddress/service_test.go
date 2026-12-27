package siteaddress_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
	"github.com/garamsh/garam/garam-desktop/internal/siteaddress/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// world is a name server, a network and a hub of a test's own.
type world struct {
	siteaddress.Service
	db *sql.DB
	// looks holds one look-up at a time.
	looks sync.Mutex
	// answers are what each name answers.
	answers map[string][]string
	sites   []string
	models  []string
	// asked are the names looked up.
	asked []string
	// dialed are the addresses connected to, and dead those that do not
	// answer.
	dialed  []string
	dead    map[string]bool
	changed int
	// answered runs once, after a name was answered and before the hub
	// reads the answer.
	answered func()
	// connects, where set, is the connection to an address.
	connects func(ctx context.Context, address string) (net.Conn, error)
}

// begin is a hub whose first start is over where begun.
func begin(t *testing.T, begun bool) *world {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	w := &world{db: db, answers: map[string][]string{}, dead: map[string]bool{}}
	w.Service = siteaddress.NewService(sqlite.New(db), func(context.Context) (map[siteaddress.Use][]string, error) {
		return map[siteaddress.Use][]string{siteaddress.UseSites: w.sites, siteaddress.UseModels: w.models}, nil
	},
		siteaddress.WithChanged(func(context.Context) { w.changed++ }),
		siteaddress.WithNetwork(netip.MustParsePrefix("192.168.7.20/24"), netip.MustParsePrefix("2600:7::20/64"), netip.MustParsePrefix("127.0.0.1/8")),
		siteaddress.WithResolver(func(_ context.Context, _, host string) ([]netip.Addr, error) {
			w.looks.Lock()
			defer w.looks.Unlock()
			w.asked = append(w.asked, host)
			if w.answers[host] == nil {
				return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
			}
			answer := addresses(w.answers[host]...)
			if then := w.answered; then != nil {
				w.answered = nil
				w.looks.Unlock()
				then()
				w.looks.Lock()
			}
			return answer, nil
		}),
		siteaddress.WithDial(func(ctx context.Context, _, address string) (net.Conn, error) {
			if w.connects != nil {
				return w.connects(ctx, address)
			}
			w.dialed = append(w.dialed, address)
			if w.dead[address] {
				return nil, errors.New("no answer")
			}
			near, far := net.Pipe()
			_ = far.Close()
			return near, nil
		}))
	if begun {
		require.NoError(t, w.Look(t.Context()))
		w.changed = 0
	}
	return w
}

func addresses(texts ...string) []netip.Addr {
	var all []netip.Addr
	for _, a := range texts {
		all = append(all, netip.MustParseAddr(a))
	}
	return all
}

// goes connects to host, and answers where the connection was made.
func (w *world) goes(t *testing.T, host string) (string, error) {
	t.Helper()
	w.dialed = nil
	conn, err := w.DialContext(t.Context(), "tcp", net.JoinHostPort(host, "443"))
	if err != nil {
		return "", err
	}
	require.NoError(t, conn.Close())
	return w.dialed[len(w.dialed)-1], nil
}

func (w *world) name(t *testing.T, host string) siteaddress.Name {
	t.Helper()
	names, err := w.List(t.Context())
	require.NoError(t, err)
	for _, n := range names {
		if n.Host == host {
			return n
		}
	}
	return siteaddress.Name{Host: host}
}

func TestDialContext_GoesToAConfirmedOrAPublicAddressAlone(t *testing.T) {
	for _, tc := range []struct {
		name    string
		answers []string
		to      string
		err     error
	}{
		{"confirmed", []string{"10.1.0.5"}, "10.1.0.5:443", nil},
		{"confirmed, as IPv6 carries it", []string{"::ffff:10.1.0.5"}, "10.1.0.5:443", nil},
		{"confirmed, as NAT64 carries it", []string{"64:ff9b::a01:5"}, "[64:ff9b::a01:5]:443", nil},
		{"public", []string{"93.184.215.14"}, "93.184.215.14:443", nil},
		{"what a VPN answers in place of a public one", []string{"198.18.0.7"}, "198.18.0.7:443", nil},
		{"another", []string{"10.1.0.6"}, "", siteaddress.ErrWaiting},
		{"another, as IPv6 carries it", []string{"::ffff:10.1.0.6"}, "", siteaddress.ErrWaiting},
		{"another, as NAT64 carries it", []string{"64:ff9b::a01:6"}, "", siteaddress.ErrWaiting},
		{"another, unique local", []string{"fd12::5"}, "", siteaddress.ErrWaiting},
		{"another, shared address space", []string{"100.64.0.9"}, "", siteaddress.ErrWaiting},
		{"another, public on this computer's network", []string{"2600:7::5"}, "", siteaddress.ErrWaiting},
		{"another before the confirmed one", []string{"10.1.0.6", "10.1.0.5"}, "10.1.0.5:443", nil},
		{"another before a public one", []string{"10.1.0.6", "93.184.215.14"}, "93.184.215.14:443", nil},
		{"loopback", []string{"127.0.0.1"}, "", siteaddress.ErrBarred},
		{"IPv6 loopback", []string{"::1"}, "", siteaddress.ErrBarred},
		{"unspecified", []string{"0.0.0.0"}, "", siteaddress.ErrBarred},
		{"this computer", []string{"192.168.7.20"}, "", siteaddress.ErrBarred},
		{"this computer, as IPv6 carries it", []string{"::ffff:192.168.7.20"}, "", siteaddress.ErrBarred},
		{"this computer's public one", []string{"2600:7::20"}, "", siteaddress.ErrBarred},
		{"metadata", []string{"169.254.169.254"}, "", siteaddress.ErrBarred},
		{"metadata in shared address space", []string{"100.100.100.200"}, "", siteaddress.ErrBarred},
		{"metadata in unique local", []string{"fd00:ec2::254"}, "", siteaddress.ErrBarred},
		{"metadata of Azure", []string{"168.63.129.16"}, "", siteaddress.ErrBarred},
		{"6to4", []string{"2002:a01:5::1"}, "", siteaddress.ErrBarred},
		{"none", nil, "", siteaddress.ErrUnresolved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := begin(t, true)
			w.sites = []string{"nas.example"}
			require.NoError(t, w.Confirm(t.Context(), "nas.example", addresses("10.1.0.5")))
			w.answers["nas.example"] = tc.answers

			to, err := w.goes(t, "nas.example")
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.to, to)
			if tc.err != nil {
				assert.Empty(t, w.dialed)
			}
		})
	}
}

// The next allowed address is tried where one does not answer.
func TestDialContext_TriesEachAllowedAddress(t *testing.T) {
	w := begin(t, true)
	w.answers["nas.example"] = []string{"10.1.0.5", "10.1.0.6"}
	require.NoError(t, w.Confirm(t.Context(), "nas.example", addresses("10.1.0.5", "10.1.0.6")))
	to, err := w.goes(t, "nas.example")
	require.NoError(t, err)
	assert.Equal(t, "10.1.0.5:443", to, "the second is left alone while the first answers")
	w.dead["10.1.0.5:443"] = true
	to, err = w.goes(t, "nas.example")
	require.NoError(t, err)
	assert.Equal(t, "10.1.0.6:443", to)
	w.dead["10.1.0.6:443"] = true
	_, err = w.goes(t, "nas.example")
	require.ErrorContains(t, err, "no answer")
	assert.Equal(t, []string{"10.1.0.5:443", "10.1.0.6:443"}, w.dialed)
}

// An address that says nothing holds no request up, and one that waits
// for the owner is not tried beside it.
func TestDialContext_TriesTheNextAddressBesideOneThatSaysNothing(t *testing.T) {
	w := begin(t, true)
	w.sites = []string{"nas.example"}
	w.answers["nas.example"] = []string{"fd12::5", "10.1.0.7", "10.1.0.6"}
	require.NoError(t, w.Confirm(t.Context(), "nas.example", addresses("fd12::5", "10.1.0.6")))
	tried := make(chan string, 3)
	late, lateFar := net.Pipe()
	// Set while both ends are open: a pipe refuses a deadline once the
	// other end has closed.
	require.NoError(t, lateFar.SetReadDeadline(time.Now().Add(5*time.Second)))
	near, far := net.Pipe()
	defer func() { require.NoError(t, errors.Join(near.Close(), far.Close(), lateFar.Close())) }()
	w.connects = func(ctx context.Context, address string) (net.Conn, error) {
		tried <- address
		if address == "[fd12::5]:443" {
			// It connects as it is given up.
			<-ctx.Done()
			return late, nil
		}
		return near, nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	conn, err := w.DialContext(ctx, "tcp", "nas.example:443")
	require.NoError(t, err)
	assert.Same(t, near, conn)
	require.NoError(t, ctx.Err())

	_, err = lateFar.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF, "the connection no one waits for is closed")
	close(tried)
	var all []string
	for address := range tried {
		all = append(all, address)
	}
	assert.Equal(t, []string{"[fd12::5]:443", "10.1.0.6:443"}, all)
}

// A bot chooses the names under such a site, and can make up any number.
func TestDialContext_KeepsAFewWaitingNamesOfOneSiteAlone(t *testing.T) {
	const few = 8
	w := begin(t, true)
	w.sites = []string{"*.wild.example", "own.wild.example"}
	meets := func(prefix, address string, want, full error) {
		w.changed = 0
		for i := range few + 3 {
			host := fmt.Sprintf("%s%d.wild.example", prefix, i)
			w.answers[host] = []string{address}
			_, err := w.goes(t, host)
			if i < few {
				require.ErrorIs(t, err, want, host)
			} else {
				require.ErrorIs(t, err, full, host)
			}
		}
		assert.Zero(t, w.changed)
	}
	// Those no one can confirm take no place of those the owner can.
	meets("ad", "0.0.0.0", siteaddress.ErrBarred, siteaddress.ErrBarred)
	meets("a", "10.1.0.5", siteaddress.ErrWaiting, siteaddress.ErrFull)
	names, err := w.List(t.Context())
	require.NoError(t, err)
	assert.Len(t, names, 2*few)

	// A site the owner named is asked of whatever its name is under.
	w.answers["own.wild.example"] = []string{"10.1.0.5"}
	_, err = w.goes(t, "own.wild.example")
	require.ErrorIs(t, err, siteaddress.ErrWaiting)
	assert.NotEmpty(t, w.name(t, "own.wild.example").Found)

	// One the owner answered makes room for another.
	require.NoError(t, w.Confirm(t.Context(), "a0.wild.example", addresses("10.1.0.5")))
	_, err = w.goes(t, "a9.wild.example")
	require.ErrorIs(t, err, siteaddress.ErrWaiting)
	assert.NotEmpty(t, w.name(t, "a9.wild.example").Found)
}

// A look-up that began before the owner confirmed, or before a newer
// one, and ends after says nothing of the name now.
func TestLookUp_ThatBeganBeforeWhatIsKeptChangesNothing(t *testing.T) {
	for name, look := range map[string]func(*testing.T, *world){
		"all": func(t *testing.T, w *world) { require.NoError(t, w.Look(t.Context())) },
		"a request's": func(t *testing.T, w *world) {
			if conn, err := w.DialContext(t.Context(), "tcp", "nas.example:443"); err == nil {
				require.NoError(t, conn.Close())
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := begin(t, true)
			w.sites = []string{"nas.example"}
			w.answers["nas.example"] = []string{"10.1.0.6"}
			require.NoError(t, w.Look(t.Context()))
			w.answers["nas.example"] = []string{"10.1.0.5"}
			w.answered = func() {
				w.answers["nas.example"] = []string{"10.1.0.6"}
				require.NoError(t, w.Confirm(t.Context(), "nas.example", addresses("10.1.0.6")))
			}
			look(t, w)
			assert.Equal(t, siteaddress.Name{Host: "nas.example", Confirmed: addresses("10.1.0.6")}, w.name(t, "nas.example"))

			w.answered = func() {
				w.answers["nas.example"] = []string{"10.1.0.7"}
				require.NoError(t, w.Look(t.Context()))
			}
			look(t, w)
			assert.Equal(t, addresses("10.1.0.7"), w.name(t, "nas.example").Found, "what a newer one found waits on")

			// The next one that begins is believed.
			w.answers["nas.example"] = []string{"10.1.0.6"}
			look(t, w)
			assert.Empty(t, w.name(t, "nas.example").Found)
		})
	}
}

// An address the owner wrote as the site is one they confirmed, unless no
// one can.
func TestDialContext_GoesToAnAddressTheOwnerWrote(t *testing.T) {
	w := begin(t, true)
	to, err := w.goes(t, "10.1.0.9")
	require.NoError(t, err)
	assert.Equal(t, "10.1.0.9:443", to)
	for _, host := range []string{"127.0.0.1", "::1", "192.168.7.20", "169.254.169.254"} {
		_, err = w.goes(t, host)
		require.ErrorIs(t, err, siteaddress.ErrBarred, host)
	}
}

func TestLook_TakesTheAddressesOfTheFirstStartAlone(t *testing.T) {
	w := begin(t, false)
	w.sites = []string{"nas.example:8443", "public.example", "away.example", "*.wild.example"}
	w.answers = map[string][]string{"nas.example": {"10.1.0.5"}, "public.example": {"93.184.215.14"}}
	require.NoError(t, w.Look(t.Context()))

	assert.Equal(t, siteaddress.Name{Host: "nas.example", Confirmed: addresses("10.1.0.5"), Taken: true}, w.name(t, "nas.example"))
	to, err := w.goes(t, "nas.example")
	require.NoError(t, err)
	assert.Equal(t, "10.1.0.5:443", to)
	require.NoError(t, w.Told(t.Context(), "nas.example"))
	assert.False(t, w.name(t, "nas.example").Taken)

	// One that did not answer then, and one that was public, wait.
	w.answers["away.example"] = []string{"10.1.0.7"}
	w.answers["public.example"] = []string{"10.1.0.8"}
	require.NoError(t, w.Look(t.Context()))
	for _, host := range []string{"away.example", "public.example"} {
		n := w.name(t, host)
		assert.Empty(t, n.Confirmed, host)
		assert.NotEmpty(t, n.Found, host)
		_, err := w.goes(t, host)
		require.ErrorIs(t, err, siteaddress.ErrWaiting, host)
	}
}

func TestLook_ClosesANameWhoseAddressChangedUntilTheOwnerConfirmsIt(t *testing.T) {
	w := begin(t, true)
	w.sites = []string{"nas.example"}
	w.answers["nas.example"] = []string{"10.1.0.5"}
	require.NoError(t, w.Confirm(t.Context(), "nas.example", addresses("10.1.0.5")))
	confirmed := func() []netip.Addr {
		all, err := w.Confirmed(t.Context(), "nas.example")
		require.NoError(t, err)
		return all
	}
	assert.Equal(t, 1, w.changed, "the gateway is told")
	require.NoError(t, w.Look(t.Context()))
	require.Equal(t, addresses("10.1.0.5"), confirmed())

	w.answers["nas.example"] = []string{"10.1.0.5", "10.1.0.6"}
	require.NoError(t, w.Look(t.Context()))
	assert.Equal(t, 1, w.changed, "what waits is none of the gateway's")
	assert.Equal(t, siteaddress.Name{Host: "nas.example", Confirmed: addresses("10.1.0.5"), Found: addresses("10.1.0.5", "10.1.0.6")}, w.name(t, "nas.example"))

	// The owner answers what they read, not what came since.
	w.answers["nas.example"] = []string{"10.1.0.7"}
	require.NoError(t, w.Look(t.Context()))
	require.NoError(t, w.Confirm(t.Context(), "nas.example", addresses("10.1.0.5", "10.1.0.6")))
	assert.Equal(t, addresses("10.1.0.5", "10.1.0.6"), confirmed())
	_, err := w.goes(t, "nas.example")
	require.ErrorIs(t, err, siteaddress.ErrWaiting)

	require.NoError(t, w.Confirm(t.Context(), "nas.example", addresses("10.1.0.7")))
	assert.Equal(t, addresses("10.1.0.7"), confirmed())
	assert.Equal(t, 3, w.changed)
	w.answers["nas.example"] = []string{"10.1.0.5"}
	_, err = w.goes(t, "nas.example")
	require.ErrorIs(t, err, siteaddress.ErrWaiting, "the address before is confirmed no more")
	assert.Equal(t, addresses("10.1.0.7"), confirmed())
}

// A request at the first start takes nothing from what it takes.
func TestLook_TakesTheAddressesOfTheFirstStartWhateverARequestMet(t *testing.T) {
	w := begin(t, false)
	w.sites = []string{"nas.example"}
	w.answers["nas.example"] = []string{"10.1.0.5"}
	w.answered = func() {
		_, err := w.goes(t, "nas.example")
		require.ErrorIs(t, err, siteaddress.ErrWaiting)
	}
	require.NoError(t, w.Look(t.Context()))
	assert.Equal(t, siteaddress.Name{Host: "nas.example", Confirmed: addresses("10.1.0.5"), Taken: true}, w.name(t, "nas.example"))
}

// The model keys of a hub that took its sites before are taken by
// themselves, and a name that waits for a site is not taken for a
// model.
func TestLook_TakesTheAddressesOfEachUseOnce(t *testing.T) {
	w := begin(t, false)
	_, err := w.db.ExecContext(t.Context(), "INSERT INTO site_addresses_begun (id) VALUES (1)")
	require.NoError(t, err)
	w.sites, w.models = []string{"nas.example", "both.example"}, []string{"model.example", "both.example", "public.example", "away.example"}
	w.answers = map[string][]string{
		"nas.example": {"10.1.0.5"}, "both.example": {"10.1.0.6"}, "model.example": {"10.1.0.7"}, "public.example": {"93.184.215.14"},
	}
	require.NoError(t, w.Look(t.Context()))
	w.answers["away.example"] = []string{"10.1.0.8"}
	require.NoError(t, w.Look(t.Context()))

	names, err := w.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []siteaddress.Name{
		{Host: "away.example", Found: addresses("10.1.0.8")},
		{Host: "both.example", Found: addresses("10.1.0.6")},
		{Host: "model.example", Confirmed: addresses("10.1.0.7"), Taken: true},
		{Host: "nas.example", Found: addresses("10.1.0.5")},
	}, names, "a model at a public address has nothing kept")
}

// A name is looked up again only where that may tell something new.
func TestLookAgain_LooksUpWhatWaitsWhatNeverAnsweredAndWhatWasRefused(t *testing.T) {
	w := begin(t, false)
	w.sites = []string{"nas.example", "waits.example", "away.example"}
	w.models = []string{"model.example"}
	w.answers = map[string][]string{"nas.example": {"10.1.0.5"}, "model.example": {"93.184.215.14"}}
	again := func(refused ...string) []string {
		w.asked = nil
		require.NoError(t, w.LookAgain(t.Context(), refused))
		slices.Sort(w.asked)
		return w.asked
	}
	assert.Equal(t, []string{"away.example", "model.example", "nas.example", "waits.example"}, again(), "the first look is of all")
	w.answers["waits.example"] = []string{"10.1.0.6"}
	assert.Equal(t, []string{"away.example", "waits.example"}, again())
	assert.Equal(t, []string{"away.example", "waits.example"}, again())
	assert.NotEmpty(t, w.name(t, "waits.example").Found)

	w.answers["model.example"] = []string{"10.1.0.7"}
	assert.Equal(t, []string{"away.example", "model.example", "waits.example"}, again("model.example", "gone.example"))
	assert.Equal(t, addresses("10.1.0.7"), w.name(t, "model.example").Found)
	assert.Empty(t, w.name(t, "gone.example").Found)

	// One that answers what was confirmed again waits no more.
	require.NoError(t, w.Confirm(t.Context(), "waits.example", addresses("10.1.0.6")))
	w.answers["model.example"] = []string{"93.184.215.14"}
	assert.Equal(t, []string{"away.example", "model.example"}, again())
	assert.Equal(t, []string{"away.example"}, again())
	w.sites = nil
	assert.Empty(t, again())
	assert.Empty(t, w.name(t, "nas.example").Confirmed, "one in use no more is forgotten")
}

// A name that does not answer now, and one that answers a public address,
// keep what the owner confirmed.
func TestLook_KeepsWhatWasConfirmedWhileTheNameIsAway(t *testing.T) {
	w := begin(t, true)
	w.sites = []string{"nas.example"}
	require.NoError(t, w.Confirm(t.Context(), "nas.example", addresses("10.1.0.5")))
	for _, answers := range [][]string{nil, {"93.184.215.14"}, {"127.0.0.1"}} {
		w.answers["nas.example"] = answers
		require.NoError(t, w.Look(t.Context()))
		assert.Equal(t, addresses("10.1.0.5"), w.name(t, "nas.example").Confirmed)
	}
	assert.Equal(t, addresses("127.0.0.1"), w.name(t, "nas.example").Barred)
}

func TestLook_ForgetsANameInUseNoMore(t *testing.T) {
	w := begin(t, true)
	w.sites = []string{"nas.example", "*.wild.example"}
	for _, host := range []string{"nas.example", "a.wild.example", "wild.example"} {
		require.NoError(t, w.Confirm(t.Context(), host, addresses("10.1.0.5")))
	}
	w.sites = w.sites[1:]
	require.NoError(t, w.Look(t.Context()))

	names, err := w.List(t.Context())
	require.NoError(t, err)
	require.Len(t, names, 1)
	assert.Equal(t, "a.wild.example", names[0].Host)
}

func TestCheck_AnswersWhatTheOwnerHasYetToConfirm(t *testing.T) {
	w := begin(t, true)
	w.answers = map[string][]string{
		"known.example": {"10.1.0.5"}, "nas.example": {"10.1.0.6"}, "public.example": {"93.184.215.14"}, "here.example": {"192.168.7.20"},
	}
	require.NoError(t, w.Confirm(t.Context(), "known.example", addresses("10.1.0.5")))
	names, err := w.Check(t.Context(), []string{"known.example", "NAS.example:8443", "public.example", "here.example", "away.example", "*.wild.example"})
	require.NoError(t, err)
	assert.Equal(t, []siteaddress.Name{
		{Host: "nas.example", Found: addresses("10.1.0.6")}, {Host: "here.example", Barred: addresses("192.168.7.20")},
	}, names)
	assert.Empty(t, w.name(t, "nas.example").Found, "a look keeps nothing")
}

func TestConfirm_RefusesWhatNoOneCanConfirm(t *testing.T) {
	w := begin(t, true)
	for _, a := range []string{"127.0.0.1", "192.168.7.20", "169.254.169.254", "100.100.100.200", "93.184.215.14"} {
		require.ErrorIs(t, w.Confirm(t.Context(), "nas.example", addresses("10.1.0.5", a)), siteaddress.ErrAddress, a)
	}
	require.ErrorIs(t, w.Confirm(t.Context(), "nas.example", nil), siteaddress.ErrAddress)
	assert.Empty(t, w.name(t, "nas.example").Confirmed)
}

// A proxy would look the name up in its own way, and a connection kept
// open is checked no more.
func TestTransport_ConnectsAnewForEachRequestAndAsksNoProxy(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	dials := 0
	s := counted{dial: func(ctx context.Context) (net.Conn, error) {
		dials++
		return (&net.Dialer{}).DialContext(ctx, "tcp", strings.TrimPrefix(server.URL, "http://"))
	}}
	client := &http.Client{Transport: siteaddress.Transport(s)}
	for range 2 {
		response, err := client.Get("http://nas.example/")
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
	}
	assert.Equal(t, 2, dials)
	transport, ok := siteaddress.Transport(s).(*http.Transport)
	require.True(t, ok)
	assert.Nil(t, transport.Proxy)
}

// The address is one the owner confirmed, and the server there still
// proves that it is the name's.
func TestTransport_ChecksTheNameOfTheServerOverTLS(t *testing.T) {
	// Its certificate is for example.com.
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	defer server.Close()
	get := func(url string, trusted bool) error {
		transport, ok := siteaddress.Transport(counted{dial: func(ctx context.Context) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
		}}).(*http.Transport)
		require.True(t, ok)
		if trusted {
			if transport.TLSClientConfig == nil {
				transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
			}
			transport.TLSClientConfig.RootCAs = x509.NewCertPool()
			transport.TLSClientConfig.RootCAs.AddCert(server.Certificate())
		}
		response, err := (&http.Client{Transport: transport}).Get(url)
		if err != nil {
			return err
		}
		return response.Body.Close()
	}
	require.NoError(t, get("https://example.com/", true))
	var other x509.HostnameError
	require.ErrorAs(t, get("https://nas.example/", true), &other)
	var unknown x509.UnknownAuthorityError
	require.ErrorAs(t, get("https://example.com/", false), &unknown)
}

type counted struct {
	siteaddress.Service
	dial func(ctx context.Context) (net.Conn, error)
}

func (c counted) DialContext(ctx context.Context, _, _ string) (net.Conn, error) { return c.dial(ctx) }
