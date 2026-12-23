package main

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// lateGateway is secrets whose gateway takes the second sync.
type lateGateway struct {
	secret.Service
	synced int
}

func (l *lateGateway) GatewayBehind() bool { return l.synced < 2 }

func (l *lateGateway) SyncGateway(context.Context) error {
	l.synced++
	if l.synced < 2 {
		return secret.ErrGateway
	}
	return nil
}

func TestGatewayStart_TriesAGatewayThatIsBehindUntilItIsInStep(t *testing.T) {
	secrets := &lateGateway{}
	ctx, cancel := context.WithCancel(t.Context())
	tick, done := make(chan time.Time), make(chan struct{})
	go func() {
		defer close(done)
		(&gatewayStart{secrets: secrets}).retry(ctx, tick)
	}()
	for range 4 {
		tick <- time.Time{}
	}
	cancel()
	<-done
	assert.Equal(t, 2, secrets.synced)
}

// Before a sign-in no organization's decision can be asked for.
func TestGatewayStart_BringsTheGatewayInStepAfterASignIn(t *testing.T) {
	secrets := &lateGateway{synced: 2}
	ctx, cancel := context.WithCancel(t.Context())
	signedIn, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		(&gatewayStart{secrets: secrets, signedIn: signedIn}).retry(ctx, nil)
	}()
	signedIn <- struct{}{}
	cancel()
	<-done
	assert.Equal(t, 3, secrets.synced)
}
