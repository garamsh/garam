package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// readServices decodes the setting as one JSON object of services,
// refusing a field it does not know, a service named twice and anything
// after the object.
func readServices(raw string) (map[string]tokenService, error) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	if t, err := decoder.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("it is not a JSON object")
	}
	read := map[string]tokenService{}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name, _ := key.(string)
		if _, twice := read[name]; twice {
			return nil, fmt.Errorf("it names the service %q twice", name)
		}
		var s tokenService
		// Each value is read through a decoder of its own: the one that
		// walks the object cannot refuse the fields it does not know.
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		inner := json.NewDecoder(bytes.NewReader(value))
		inner.DisallowUnknownFields()
		if err := inner.Decode(&s); err != nil {
			return nil, fmt.Errorf("the service %q: %w", name, err)
		}
		read[name] = s
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("it holds more than one JSON value")
	}
	return read, nil
}

// tokenServices reads the services setting: none where it is unset. It
// refuses a service with no audience, a scope of none or over 32 names,
// a scope name that is empty, holds a space or is named twice, no host
// or a host the gateway does not take, no header, and a header scheme
// other than DPoP, which is what the tokens are; and a service named
// twice, a field it does not know and anything after the object.
func tokenServices(getenv func(string) string) (map[string]tokenbroker.Service, error) {
	raw := getenv(tokenServicesEnv)
	if raw == "" {
		return nil, nil
	}
	read, err := readServices(raw)
	if err != nil {
		return nil, fmt.Errorf("%s is not a JSON object of services: %w", tokenServicesEnv, err)
	}
	services := make(map[string]tokenbroker.Service, len(read))
	for name, s := range read {
		if name == "" || s.Audience == "" || len(s.Scope) == 0 || len(s.Scope) > maxServiceScope ||
			len(s.Hosts) == 0 || s.Header.Name == "" {
			return nil, fmt.Errorf("%s names the service %q without an audience, scope, host or header", tokenServicesEnv, name)
		}
		seen := map[string]bool{}
		for _, action := range s.Scope {
			if action == "" || strings.ContainsAny(action, " \t\r\n") || seen[action] {
				return nil, fmt.Errorf("%s names the service %q with a scope name that is empty, holds a space or is named twice",
					tokenServicesEnv, name)
			}
			seen[action] = true
		}
		if !strings.EqualFold(s.Header.Scheme, "DPoP") {
			return nil, fmt.Errorf("%s names the service %q with a header scheme that is not DPoP", tokenServicesEnv, name)
		}
		for _, h := range s.Hosts {
			if _, err := egressapi.ParseDestination(h); err != nil {
				return nil, fmt.Errorf("%s names the service %q with the host %q the gateway does not take", tokenServicesEnv, name, h)
			}
		}
		services[name] = tokenbroker.Service{Audience: s.Audience, Scope: s.Scope, Hosts: s.Hosts,
			Header: tokenbroker.Header{Name: s.Header.Name, Scheme: "DPoP"}}
	}
	return services, nil
}
