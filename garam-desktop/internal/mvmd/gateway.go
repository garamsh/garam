package mvmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"slices"

	"github.com/garamsh/mvmd/lib/machineapi"
	"github.com/garamsh/mvmd/lib/sealed"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// The Machine API's spec releases the hub tells apart: secretsRelease
// added a caller's secrets and a Machine's gateway hosts and bindings,
// sealedRelease takes a secret's value only sealed to a gateway key
// (mvmd ADR 0104), and llmRelease takes a model key as an llm secret
// (mvmd ADR 0111).
const (
	secretsRelease = 4
	sealedRelease  = 7
	llmRelease     = 12
)

// Gateway is the secret.Gateway of mvmd's egress and LLM gateways: the
// caller's secrets of this PC's Machine API, each named by the hub's
// name of the copy, a DNS label as a Machine API name is. On a PC that
// does not run mvmd for garam it keeps nothing.
//
// An HTTP secret's value is substituted in a request's headers only,
// mvmd's default (mvmd ADR 0083 item 5). A model key is an llm secret,
// which the LLM gateway puts in a model request alone (mvmd ADR 0111),
// and needs a Machine API of release 12 or later. To a Machine API of
// release 7 or later a value is put sealed to the gateway key the setup
// gave garam, and only where
// the Machine API lists that key as the setup's file holds it
// (ADR-0297); to an earlier one it is put in plaintext over the
// caller's mutual TLS to this PC, as release 6 takes it.
type Gateway struct {
	repository Repository
}

var _ secret.Gateway = (*Gateway)(nil)

// NewGateway returns the Gateway of the PC whose Host repository keeps.
func NewGateway(repository Repository) *Gateway {
	return &Gateway{repository: repository}
}

// session is a client of the PC's Machine API with what a put needs:
// the release it answered, the caller its certificate names, which a
// seal binds, and the Host it was dialled from.
type session struct {
	client  *machineapi.Client
	release uint32
	caller  string
	host    Host
}

// session is a session of the Machine API where the PC runs mvmd for
// garam and its release keeps secrets, and nil where it does not run it.
func (g *Gateway) session(ctx context.Context) (*session, error) {
	host, err := g.repository.Get(ctx)
	if err != nil || !host.Ready() {
		return nil, err
	}
	client, p, err := dial(host)
	if err != nil {
		return nil, err
	}
	info, err := client.Info(ctx)
	if err != nil {
		return nil, called(err)
	}
	if info.SpecRelease < secretsRelease {
		return nil, errorx.Wrap(ErrRelease, "spec release 4 keeps a caller's secrets")
	}
	return &session{client: client, release: info.SpecRelease, caller: p.cert.Subject.CommonName, host: host}, nil
}

// client is the session's client, nil where the PC does not run mvmd.
func (g *Gateway) client(ctx context.Context) (*machineapi.Client, error) {
	s, err := g.session(ctx)
	if err != nil || s == nil {
		return nil, err
	}
	return s.client, nil
}

// request is the PUT that keeps value as the secret id's for sites:
// sealed to the gateway key from a release that takes sealed values
// only, and in plaintext before it. A model key's, with llm, is an llm
// secret, which a release before 12 does not take.
func (s *session) request(ctx context.Context, id string, value secret.Value, sites []string, llm *secret.LLM) (machineapi.SecretRequest, error) {
	r := machineapi.SecretRequest{Hosts: slices.Clone(sites)}
	if llm != nil {
		if s.release < llmRelease {
			return machineapi.SecretRequest{}, errorx.Wrap(ErrRelease, "spec release 12 keeps a model key for mvmd's LLM gateway")
		}
		r.Provider, r.LLM = machineapi.ProviderLLM, llmOf(*llm)
	}
	if s.release < sealedRelease {
		r.Value = string(value)
		return r, nil
	}
	key, err := s.gatewayKey(ctx)
	if err != nil {
		return machineapi.SecretRequest{}, err
	}
	r, err = machineapi.SealSecret(key, s.caller, id, r, []byte(value), nil)
	if err != nil {
		return machineapi.SecretRequest{}, errorx.Wrap(ErrRefused, err.Error())
	}
	return r, nil
}

// llmOf is a model key's LLM settings as an llm secret holds them: its
// models sorted, as the seal binds them, and its limits only where it
// has one (mvmd ADR 0111 item 1).
func llmOf(l secret.LLM) *machineapi.LLM {
	models := slices.Clone(l.AllowedModels)
	slices.Sort(models)
	out := &machineapi.LLM{Provider: string(l.Provider), AllowedModels: models}
	if l.Limits.RequestsPerMinute > 0 || l.Limits.TokensPerDay > 0 {
		out.Limits = &machineapi.LLMLimits{RequestsPerMinute: int64(l.Limits.RequestsPerMinute), TokensPerDay: int64(l.Limits.TokensPerDay)}
	}
	return out
}

// gatewayKey is the gateway key a value is sealed to: the public half
// in the file the setup gave garam, read at each put so that a setup
// run again for a rotation is followed, and only where the Machine API
// lists a key of its ID with those bytes and the algorithm the seal
// uses. A key the Machine API answers is never sealed to on its word
// alone, since the party that lists a key is not to choose it (mvmd ADR
// 0104 item 2).
func (s *session) gatewayKey(ctx context.Context) (machineapi.GatewayKey, error) {
	if s.host.GatewayKey == "" {
		return machineapi.GatewayKey{}, errorx.Wrap(ErrGatewayKey, "the setup gave garam no gateway key")
	}
	b, err := os.ReadFile(s.host.GatewayKey)
	if err != nil {
		return machineapi.GatewayKey{}, errorx.Wrap(ErrGatewayKey, err.Error())
	}
	pub, err := sealed.ParsePublicKey(b)
	if err != nil {
		return machineapi.GatewayKey{}, errorx.Wrap(ErrGatewayKey, s.host.GatewayKey+" "+err.Error())
	}
	want := machineapi.NewGatewayKey(pub)
	listed, err := s.client.GatewayKeys(ctx)
	if err != nil {
		return machineapi.GatewayKey{}, called(err)
	}
	for _, k := range listed {
		if k.ID != want.ID {
			continue
		}
		if !bytes.Equal(k.PublicKey, want.PublicKey) || k.Algorithm != want.Algorithm {
			return machineapi.GatewayKey{}, errorx.Wrap(ErrGatewayKey, "the Machine API lists the key "+want.ID+" with another public key or algorithm")
		}
		return want, nil
	}
	return machineapi.GatewayKey{}, errorx.Wrap(ErrGatewayKey, "the Machine API does not list the key "+want.ID)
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
func (g *Gateway) Put(ctx context.Context, id string, value secret.Value, sites []string, llm *secret.LLM) error {
	ready, err := g.Ready(ctx)
	if err != nil || !ready {
		return err
	}
	for _, site := range sites {
		if machineapi.CheckGatewayHost(site) != nil {
			return errorx.Wrap(ErrSite, site)
		}
	}
	session, err := g.session(ctx)
	if err != nil || session == nil {
		return err
	}
	r, err := session.request(ctx, id, value, sites, llm)
	if err != nil {
		return err
	}
	_, _, err = session.client.PutSecret(ctx, id, r)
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
