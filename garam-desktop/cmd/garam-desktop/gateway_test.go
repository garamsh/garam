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
		(&gatewayStart{secrets: secrets}).retry(ctx, tick, nil)
	}()
	for range 4 {
		tick <- time.Time{}
	}
	cancel()
	<-done
	assert.Equal(t, 2, secrets.synced)
}

// Whose organizations' decisions can be asked for changes with who is
// signed in, and an organization takes a secret back at any time.
func TestGatewayStart_BringsTheGatewayInStepAtARecheckAndWhereTheAccountChanged(t *testing.T) {
	secrets := &lateGateway{synced: 2}
	ctx, cancel := context.WithCancel(t.Context())
	account, recheck, done := make(chan struct{}), make(chan time.Time), make(chan struct{})
	go func() {
		defer close(done)
		(&gatewayStart{secrets: secrets, account: account}).retry(ctx, nil, recheck)
	}()
	account <- struct{}{}
	recheck <- time.Time{}
	cancel()
	<-done
	assert.Equal(t, 4, secrets.synced)
}
