package daemonapi_test

import (
	"context"
	"errors"
	"testing"

	"github.com/garamsh/garam-bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam-bot/api/daemon/v1alpha1/conformance/client"

	"github.com/garamsh/garam/connector/internal/handover"
	"github.com/garamsh/garam/connector/internal/handover/daemonapi"
)

// subject adapts daemonapi.Client to interface 12's client suite.
type subject struct{}

func (subject) dial() *daemonapi.Client {
	return daemonapi.New(v1alpha1.SocketPath())
}

func (s subject) Check(ctx context.Context, _ client.Place) error {
	err := s.dial().Check(ctx)
	if errors.Is(err, handover.ErrUnsupported) {
		return errors.Join(client.ErrUnsupported, err)
	}
	return err
}

func (s subject) Watch(ctx context.Context,
	place client.Place) (client.View, error) {
	return s.dial().Watch(ctx, place.Sleep), nil
}

func (s subject) Claim(ctx context.Context, _ client.Place,
	id string) (string, error) {
	token, err := s.dial().Claim(ctx, id)
	return string(token), err
}

func (s subject) Delete(ctx context.Context, _ client.Place,
	owner, kind, name string) error {
	return s.dial().Delete(ctx, owner, kind, name, "")
}

func TestClientConformance(t *testing.T) {
	client.Run(t, subject{})
}
