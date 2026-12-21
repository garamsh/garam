package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/garamsh/sluice/egressapi"

	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

// tokenServicesEnv names the setting of the connections the token
// broker exchanges for itself, as garam's own API (ADR-0372): a JSON
// object of services by connection name, each with its audience, one
// to 32 scope names, its hosts and the header its token goes in.
const tokenServicesEnv = "GARAM_TOKEN_SERVICES"

// maxServiceScope is how many actions garam's exchange takes.
const maxServiceScope = 32

type tokenService struct {
	Audience string   `json:"audience"`
	Scope    []string `json:"scope"`
	Hosts    []string `json:"hosts"`
	Header   struct {
		Name   string `json:"name"`
		Scheme string `json:"scheme"`
	} `json:"header"`
}

// tokenServices reads the services setting: none where it is unset. It
// refuses a service with no audience, a scope of none or over 32 names,
// no host or a host the gateway does not take, and no header, and a
// field it does not know.
func tokenServices(getenv func(string) string) (map[string]tokenbroker.Service, error) {
	raw := getenv(tokenServicesEnv)
	if raw == "" {
		return nil, nil
	}
	var read map[string]tokenService
	decoder := json.NewDecoder(bytes.NewReader([]byte(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&read); err != nil {
		return nil, fmt.Errorf("%s is not a JSON object of services: %w", tokenServicesEnv, err)
	}
	services := make(map[string]tokenbroker.Service, len(read))
	for name, s := range read {
		if name == "" || s.Audience == "" || len(s.Scope) == 0 || len(s.Scope) > maxServiceScope ||
			len(s.Hosts) == 0 || s.Header.Name == "" || strings.ContainsAny(strings.Join(s.Scope, ""), " \t\r\n") {
			return nil, fmt.Errorf("%s names the service %q without an audience, scope, host or header, or with a scope name that holds a space",
				tokenServicesEnv, name)
		}
		for _, h := range s.Hosts {
			if _, err := egressapi.ParseDestination(h); err != nil {
				return nil, fmt.Errorf("%s names the service %q with the host %q the gateway does not take", tokenServicesEnv, name, h)
			}
		}
		services[name] = tokenbroker.Service{Audience: s.Audience, Scope: s.Scope, Hosts: s.Hosts,
			Header: tokenbroker.Header{Name: s.Header.Name, Scheme: s.Header.Scheme}}
	}
	return services, nil
}
