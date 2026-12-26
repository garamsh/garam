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

	"github.com/garamsh/garam/bot/api/publicaddr"
)

// ErrNotPublic answers a request to an address no public registry is at.
var ErrNotPublic = errors.New("pluginregistry: the address is not a public one")

// maxRedirects bounds the redirects one request follows.
const maxRedirects = 5

// refuseNonPublic is a dialer's Control: it refuses the address a dial
// resolved unless publicaddr, the rule a workspace's egress and the tool
// proxy decide a public destination by, takes it.
func refuseNonPublic(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrNotPublic, address)
	}
	if !publicaddr.Is(ap.Addr()) {
		return fmt.Errorf("%w: %s", ErrNotPublic, ap.Addr())
	}

	return nil
}

// PublicClient is the HTTP client for reading registries a member names, which a server must not let
// reach its own network: every connection, a redirect's and a token service's included, is made to a
// public address alone, since the check is on the address the dial resolved and not on the name; a
// redirect to a plain http address is refused; and no proxy of the environment is used. Its requests
// are retried as retry.DefaultClient's are.
func PublicClient() *http.Client {
	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   refuseNonPublic,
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
