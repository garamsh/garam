package secret

import (
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// defaultPort is the port of an https URL that names none, which a
// site leaves out.
const defaultPort = "443"

// wildcard starts a site that is every subdomain of a domain.
const wildcard = "*."

// dnsName is a host name of letters, digits and '-' in labels.
var dnsName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?(\.[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?)*$`)

// envName is the name of an environment variable a bot's code is given.
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

// site is one place a value may go: a host and a port.
type site struct {
	host string
	// wild is a site of every subdomain of host.
	wild bool
	port string
}

// parseSite reads s as a site, lowercased, its port left out where it
// is 443.
func parseSite(s string) (site, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	host, port := s, defaultPort
	if h, p, err := net.SplitHostPort(s); err == nil {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != p {
			return site{}, false
		}
		host, port = h, p
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	wild := strings.HasPrefix(host, wildcard)
	host = strings.TrimPrefix(host, wildcard)
	if ip := net.ParseIP(host); ip != nil && !wild {
		return site{host: ip.String(), port: port}, true
	}
	if !dnsName.MatchString(host) {
		return site{}, false
	}
	return site{host: host, wild: wild, port: port}, true
}

// String writes the site as the owner gives it.
func (s site) String() string {
	host := s.host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if s.wild {
		host = wildcard + host
	}
	if s.port == defaultPort {
		return host
	}
	return host + ":" + s.port
}

// matches reports whether u's host and port are the site's.
func (s site) matches(u *url.URL) bool {
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	if port == "" {
		port = defaultPort
	}
	if port != s.port {
		return false
	}
	if s.wild {
		return strings.HasSuffix(host, "."+s.host)
	}
	return host == s.host
}

// sites reads raw as sites, each once, in order, or answers ErrSite.
func sites(raw []string) ([]string, error) {
	if len(raw) > MaxSites {
		return nil, ErrSite
	}
	kept := []string{}
	for _, r := range raw {
		s, ok := parseSite(r)
		if !ok {
			return nil, ErrSite
		}
		if !slices.Contains(kept, s.String()) {
			kept = append(kept, s.String())
		}
	}
	return kept, nil
}

// allows reports whether one of sites, as kept, is u's.
func allows(sites []string, u *url.URL) bool {
	return slices.ContainsFunc(sites, func(raw string) bool {
		s, ok := parseSite(raw)
		return ok && s.matches(u)
	})
}
