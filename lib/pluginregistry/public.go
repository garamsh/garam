package pluginregistry

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"oras.land/oras-go/v2/registry/remote/retry"
)

// ErrNotPublic answers a request to an address no public registry is at.
var ErrNotPublic = errors.New("pluginregistry: the address is not a public one")

// maxRedirects bounds the redirects one request follows.
const maxRedirects = 5

// refused are the ranges beyond what netip's own predicates name that no public registry is at: this
// network, shared address space, the IETF protocol assignments, benchmarking, and the reserved class.
var refused = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
}

// isPublic reports whether addr may be reached: it is no private, loopback, link-local, multicast or
// unspecified address, nor in refused. An IPv4 address mapped into IPv6 is read as the IPv4 address.
func isPublic(addr netip.Addr) bool {
	addr = addr.WithZone("").Unmap()
	if !addr.IsValid() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	for _, p := range refused {
		if p.Contains(addr) {
			return false
		}
	}

	return true
}

// PublicClient is the HTTP client for reading registries a member names, which a server must not let
// reach its own network: every connection, a redirect's and a token service's included, is made to a
// public address alone, since the check is on the address the dial resolved and not on the name; a
// redirect to a plain http address is refused; and no proxy of the environment is used. Its requests
// are retried as retry.DefaultClient's are.
func PublicClient() *http.Client { return publicClient(isPublic) }

func publicClient(allowed func(netip.Addr) bool) *http.Client {
	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return fmt.Errorf("%w: %s", ErrNotPublic, address)
			}
			if !allowed(ap.Addr()) {
				return fmt.Errorf("%w: %s", ErrNotPublic, ap.Addr())
			}

			return nil
		},
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = dialer.DialContext
	client := retry.NewClient()
	client.Transport = retry.NewTransport(transport)
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("pluginregistry: more than %d redirects", maxRedirects)
		}
		if req.URL.Scheme != "https" {
			return fmt.Errorf("%w: a redirect to %s", ErrNotPublic, req.URL.Redacted())
		}

		return nil
	}

	return client
}
