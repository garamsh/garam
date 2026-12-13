package mvmd

import (
	"context"
	"errors"
	"slices"

	"github.com/garamsh/mvmd/lib/machineapi"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// secretsRelease is the Machine API's spec release that added a
// caller's secrets and a Machine's gateway hosts and bindings.
const secretsRelease = 4

// Gateway is the secret.Gateway of mvmd's egress gateway: the caller's
// secrets of this PC's Machine API, each named by the hub's identifier
// of the secret, a DNS label as a Machine API name is. On a PC that does
// not run mvmd for garam it keeps nothing.
//
// A value is put as mvmd's spec release 6 takes it: in plaintext over
// the caller's mutual TLS to this PC, substituted in a request's headers
// only, mvmd's default (mvmd ADR 0083 item 5).
type Gateway struct {
	repository Repository
}

var _ secret.Gateway = (*Gateway)(nil)

// NewGateway returns the Gateway of the PC whose Host repository keeps.
func NewGateway(repository Repository) *Gateway {
	return &Gateway{repository: repository}
}

// client is a client of the Machine API where the PC runs mvmd for
// garam and its release keeps secrets, and nil where it does not run it.
func (g *Gateway) client(ctx context.Context) (*machineapi.Client, error) {
	host, err := g.repository.Get(ctx)
	if err != nil || !host.Ready() {
		return nil, err
	}
	client, _, err := dial(host)
	if err != nil {
		return nil, err
	}
	info, err := client.Info(ctx)
	if err != nil {
		return nil, called(err)
	}
	if info.SpecRelease < secretsRelease {
		return nil, ErrRelease
	}
	return client, nil
}

// Ready implements secret.Gateway: the PC runs mvmd for garam.
func (g *Gateway) Ready(ctx context.Context) (bool, error) {
	host, err := g.repository.Get(ctx)
	if err != nil {
		return false, err
	}
	return host.Ready(), nil
}

// Put implements secret.Gateway. A site the gateway does not take is
// refused only on a PC that runs mvmd for garam, before anything is sent.
func (g *Gateway) Put(ctx context.Context, id string, value secret.Value, sites []string) error {
	ready, err := g.Ready(ctx)
	if err != nil || !ready {
		return err
	}
	for _, site := range sites {
		if machineapi.CheckGatewayHost(site) != nil {
			return errorx.Wrap(ErrSite, site)
		}
	}
	client, err := g.client(ctx)
	if err != nil || client == nil {
		return err
	}
	_, _, err = client.PutSecret(ctx, id, machineapi.SecretRequest{Value: string(value), Hosts: slices.Clone(sites)})
	return called(err)
}

// Delete implements secret.Gateway.
func (g *Gateway) Delete(ctx context.Context, id string) error {
	client, err := g.client(ctx)
	if err != nil || client == nil {
		return err
	}
	err = client.DeleteSecret(ctx, id)
	var answered *machineapi.Error
	if errors.As(err, &answered) && answered.Code == machineapi.CodeNotFound {
		return nil
	}
	return called(err)
}

// Held implements secret.Gateway.
func (g *Gateway) Held(ctx context.Context) ([]string, error) {
	client, err := g.client(ctx)
	if err != nil || client == nil {
		return nil, err
	}
	kept, err := client.Secrets(ctx)
	if err != nil {
		return nil, called(err)
	}
	ids := make([]string, 0, len(kept))
	for _, s := range kept {
		ids = append(ids, s.Name)
	}
	return ids, nil
}

// called reads a Machine API call's failure: a refusal the API answered
// as ErrRefused with what it said, which never quotes a value, and any
// other as ErrUnreachable.
func called(err error) error {
	if err == nil {
		return nil
	}
	var answered *machineapi.Error
	if errors.As(err, &answered) && answered.Status < 500 {
		return errorx.Wrap(ErrRefused, answered.Error())
	}
	return errorx.Wrap(ErrUnreachable, err.Error())
}
