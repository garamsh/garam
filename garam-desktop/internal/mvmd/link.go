package mvmd

import (
	"net"
	"os"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// ErrNoProxy is a PC set up before mvmd's setup answered its proxy,
// whose bots on mvmd cannot be reached until mvmd is turned on again.
var ErrNoProxy = errorx.NewWithCode(errorx.KindFailedPrecondition, "mvmd.no_proxy",
	"this PC's mvmd was set up without its proxy; turn mvmd on again", nil)

// Link is the link the hub hands the daemon so that its mvmd provider
// makes the bots' Machines as garam's caller, with each bot's bindings
// (bot ADR 0086, interface 12 LINK-1): a model key's binding names its
// model API and no placeholder, which the daemon draws for each Machine
// (bot ADR 0092, LINK-6). It reads the caller's files,
// which the daemon's account cannot, and holds the key: the hub hands
// it over the daemon's socket alone and keeps it nowhere.
func Link(host Host, bindings map[string][]secret.Binding) (v1alpha1.MvmdLink, error) {
	if !host.Ready() {
		return v1alpha1.MvmdLink{}, ErrNotReady
	}
	if host.Proxy == "" || host.ProxyCA == "" {
		return v1alpha1.MvmdLink{}, ErrNoProxy
	}
	files := map[string]*string{}
	link := v1alpha1.MvmdLink{MachineAPI: host.MachineAPI, Proxy: host.Proxy}
	files[host.CA], files[host.ProxyCA] = &link.CA, &link.ProxyCA
	files[host.Certificate], files[host.Key] = &link.Certificate, &link.Key
	for path, into := range files {
		content, err := os.ReadFile(path)
		if err != nil {
			return v1alpha1.MvmdLink{}, errorx.Wrap(ErrCredential, err.Error())
		}
		*into = string(content)
	}
	link.Bindings = map[string][]v1alpha1.SecretBinding{}
	for bot, bound := range bindings {
		for _, b := range bound {
			link.Bindings[bot] = append(link.Bindings[bot], v1alpha1.SecretBinding{
				Placeholder: b.Placeholder, Secret: b.Gateway, Hosts: gatewayHosts(b.Sites), Model: string(b.Model),
			})
		}
	}
	return link, nil
}

// gatewayHosts is each of a secret's sites as a Machine's gateway host
// is written, host:port (interface 3's GATE-1): a site without a port is
// reached over https, on 443.
func gatewayHosts(sites []string) []string {
	hosts := make([]string, 0, len(sites))
	for _, site := range sites {
		site = strings.ToLower(site)
		if _, _, err := net.SplitHostPort(site); err != nil {
			site = net.JoinHostPort(site, "443")
		}
		if !slices.Contains(hosts, site) {
			hosts = append(hosts, site)
		}
	}
	return hosts
}
