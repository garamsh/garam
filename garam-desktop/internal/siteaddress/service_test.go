package siteaddress_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
	"github.com/garamsh/garam/garam-desktop/internal/siteaddress/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// world is a name server, a network and a hub of a test's own.
type world struct {
	siteaddress.Service
	// answers are what each name answers.
	answers map[string][]string
	sites   []string
	// dialed are the addresses connected to, and dead those that do not
	// answer.
	dialed  []string
	dead    map[string]bool
	changed int
}

// begin is a hub whose first start is over where begun.
func begin(t *testing.T, begun bool) *world {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	w := &world{answers: map[string][]string{}, dead: map[string]bool{}}
	w.Service = siteaddress.NewService(sqlite.New(db), func(context.Context) ([]string, error) { return w.sites, nil },
		siteaddress.WithChanged(func(context.Context) { w.changed++ }),
		siteaddress.WithNetwork(netip.MustParsePrefix("192.168.7.20/24"), netip.MustParsePrefix("2600:7::20/64"), netip.MustParsePrefix("127.0.0.1/8")),
		siteaddress.WithResolver(func(_ context.Context, _, host string) ([]netip.Addr, error) {
			if w.answers[host] == nil {
				return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
			}
			return addresses(w.answers[host]...), nil
		}),
		siteaddress.WithDial(func(_ context.Context, _, address string) (net.Conn, error) {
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
	w.dead["10.1.0.5:443"] = true

	to, err := w.goes(t, "nas.example")
	require.NoError(t, err)
	assert.Equal(t, "10.1.0.6:443", to)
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
		inside, err := w.Inside(t.Context(), host)
		require.NoError(t, err)
		assert.False(t, inside, host)
	}
}

func TestLook_ClosesANameWhoseAddressChangedUntilTheOwnerConfirmsIt(t *testing.T) {
	w := begin(t, true)
	w.sites = []string{"nas.example"}
	w.answers["nas.example"] = []string{"10.1.0.5"}
	require.NoError(t, w.Confirm(t.Context(), "nas.example", addresses("10.1.0.5")))
	inside := func() bool {
		ok, err := w.Inside(t.Context(), "nas.example")
		require.NoError(t, err)
		return ok
	}
	require.NoError(t, w.Look(t.Context()))
	require.True(t, inside())

	w.changed = 0
	w.answers["nas.example"] = []string{"10.1.0.5", "10.1.0.6"}
	require.NoError(t, w.Look(t.Context()))
	assert.False(t, inside())
	assert.Equal(t, 1, w.changed, "the gateway is told")
	assert.Equal(t, siteaddress.Name{Host: "nas.example", Confirmed: addresses("10.1.0.5"), Found: addresses("10.1.0.5", "10.1.0.6")}, w.name(t, "nas.example"))
	require.NoError(t, w.Look(t.Context()))
	assert.Equal(t, 1, w.changed, "and once")

	// The owner answers what they read, not what came since.
	w.answers["nas.example"] = []string{"10.1.0.7"}
	require.NoError(t, w.Look(t.Context()))
	require.NoError(t, w.Confirm(t.Context(), "nas.example", addresses("10.1.0.5", "10.1.0.6")))
	assert.False(t, inside())
	_, err := w.goes(t, "nas.example")
	require.ErrorIs(t, err, siteaddress.ErrWaiting)

	require.NoError(t, w.Confirm(t.Context(), "nas.example", addresses("10.1.0.7")))
	assert.True(t, inside())
	w.answers["nas.example"] = []string{"10.1.0.5"}
	_, err = w.goes(t, "nas.example")
	require.ErrorIs(t, err, siteaddress.ErrWaiting, "the address before is confirmed no more")
	assert.False(t, inside(), "what a request met closes the gateway too")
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

type counted struct {
	siteaddress.Service
	dial func(ctx context.Context) (net.Conn, error)
}

func (c counted) DialContext(ctx context.Context, _, _ string) (net.Conn, error) { return c.dial(ctx) }
