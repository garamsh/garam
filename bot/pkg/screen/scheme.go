package screen

import (
	"net/url"
	"slices"
	"strings"
)

// blank is the one address of another scheme a browser target opens: the page a tab starts at.
const blank = "about:blank"

// CheckURL refuses an address a browser target does not open: any scheme other than http and https,
// about:blank excepted, and an http or https address with no host. file:, chrome:, javascript:,
// data: and the rest of about: are refused here, before the browser is asked, and again for each
// request the browser makes (Fetch), so a redirect to one is refused as an open is.
func CheckURL(raw string) error {
	if raw == blank {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return refuse(CodeSiteRefused, "the address is not a URL")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Hostname() == "" {
			return refuse(CodeSiteRefused, "the address names no host")
		}
		return nil
	case "":
		return refuse(CodeSiteRefused, "the address has no scheme; a browser target opens http and https alone")
	}

	return refuse(CodeSiteRefused, "a browser target opens http and https alone, not %s:", strings.ToLower(u.Scheme))
}

// checkSite is CheckURL and then the target's own hosts: a name on its list, which an IP literal
// is never, so a redirect to http://127.0.0.1 is refused though it is an http address.
func checkSite(raw string, hosts []string) error {
	if err := CheckURL(raw); err != nil {
		return err
	}
	if raw == blank {
		return nil
	}
	u, _ := url.Parse(raw)
	// Host names are compared without regard to case: the declaration's grammar is lower case, and
	// an address may be written in any.
	if host := strings.ToLower(u.Hostname()); !slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, host) }) {
		return refuse(CodeSiteRefused, "the target does not reach %s", host)
	}

	return nil
}
