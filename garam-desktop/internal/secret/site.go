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

// shape answers what a secret of kind keeps, from what the owner gave:
// the kind, the provider and the sites, and for a model key its allowed
// models and limits. A model key goes to its provider's host alone,
// which for a cloud's is raw, and a secret of another kind than http
// has no model or limit.
func shape(kind Kind, provider Provider, raw []string, models []string, limits Limits) (Secret, error) {
	if kind == "" {
		kind = KindHTTP
	}
	shaped := Secret{Kind: kind, AllowedModels: []string{}}
	switch kind {
	case KindHTTP:
		kept, err := sites(raw)
		shaped.Sites = kept
		return shaped, err
	case KindOther:
		shaped.Sites = []string{}
		return shaped, nil
	case KindModel:
	default:
		return Secret{}, ErrKind
	}
	at := []string{provider.host()}
	switch provider {
	case ProviderAnthropic, ProviderOpenAI:
	case ProviderFoundry, ProviderBedrock, ProviderVertex:
		at = slices.Clone(raw)
	default:
		return Secret{}, ErrKind
	}
	if limits.TokensPerDay < 0 {
		return Secret{}, ErrLimits
	}
	for _, m := range models {
		m = strings.TrimSpace(m)
		if !isModel(m) {
			return Secret{}, ErrModels
		}
		if !slices.Contains(shaped.AllowedModels, m) {
			shaped.AllowedModels = append(shaped.AllowedModels, m)
		}
	}
	if len(shaped.AllowedModels) == 0 || len(shaped.AllowedModels) > MaxModels {
		return Secret{}, ErrModels
	}
	shaped.Provider, shaped.Limits, shaped.Sites = provider, limits, at
	return shaped, nil
}

// oauthPrefix starts an OAuth token Anthropic gives a sign-in.
const oauthPrefix = "sk-ant-oat"

// isOAuthToken reports whether value is such a token.
func isOAuthToken(value string) bool {
	return strings.HasPrefix(strings.TrimSpace(value), oauthPrefix)
}

// isModel reports whether m names a model as mvmd's LLM gateway reads
// one: 1 to MaxModelRunes visible ASCII characters with no quote or
// backslash (mvmd ADR 0111 item 1).
func isModel(m string) bool {
	return m != "" && len(m) <= MaxModelRunes && !strings.ContainsFunc(m, func(c rune) bool {
		return c <= ' ' || c > '~' || c == '"' || c == '\\'
	})
}
