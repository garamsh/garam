package tokenbroker_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
)

const (
	workspaceID = "workspace-1"
	// secondToken and secondPod are the gateway's of another node.
	secondToken = "second-gateway-sa-token"
	secondPod   = "second-gateway-pod-uid"
	// tokenLife is the life garam gives a service's token.
	tokenLife = 10 * time.Minute
	// moment is long enough for what needs no waiting for.
	moment = 100 * time.Millisecond
)

// clock is a time a test moves.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) pass(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

// inRun is a broker for a Bot in a run, with a gateway on each of two nodes, and the clock it goes by.
func inRun(t *testing.T, options ...func(*tokenbroker.Config)) (*harness, *clock) {
	t.Helper()
	d := &delegator{answer: machinetoken.Delegated{AccessToken: accessToken, TokenType: dpop, ExpiresIn: tokenLife, Owner: owner}}
	at := &clock{at: time.Now()}
	h := newHarness(t, append([]func(*tokenbroker.Config){withService(d), func(c *tokenbroker.Config) {
		c.Now = at.now
		c.Run = func(string) (string, bool) { return runName, true }
		c.Stands = func(_ context.Context, uid, run string) bool { return uid == botUID && run == runName }
		c.Held = func(context.Context, string, string, time.Time) {}
	}}, options...)...)
	h.reviews.tokens[secondToken] = tokenbroker.Caller{User: gatewayUser, Pod: secondPod}
	return h, at
}

// serviceToken asks for the service's token as the gateway of token, and answers how long it is given for.
func (h *harness) serviceToken(t *testing.T, token string, at *clock) time.Duration {
	t.Helper()
	req := request()
	req.Connection, req.ProofJwk, req.Workspace.Id = serviceName, proofJWK, workspaceID
	got, err := h.issue(t, token, req)
	require.NoError(t, err)
	return got.GetExpiresAt().AsTime().Sub(at.now()).Round(time.Second)
}

type discardClient = grpc.BidiStreamingClient[tokenv1.DiscardTokensRequest, tokenv1.DiscardTokensResponse]

// follow opens the stream of the gateway of token, on a connection of its own as sluice does, and answers it
// once the broker's headers came, and what breaks it.
func (h *harness) follow(t *testing.T, token string) (discardClient, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(metadata.AppendToOutgoingContext(t.Context(), "authorization", "Bearer "+token), 10*time.Second)
	t.Cleanup(cancel)
	stream, err := h.dial(t).DiscardTokens(ctx)
	require.NoError(t, err)
	headers, err := stream.Header()
	require.NoError(t, err)
	require.NotNil(t, headers, "no headers came before the first word")
	return stream, cancel
}

// word is the next word on stream.
func word(t *testing.T, stream discardClient) *tokenv1.DiscardTokensResponse {
	t.Helper()
	got := make(chan *tokenv1.DiscardTokensResponse, 1)
	go func() {
		if said, err := stream.Recv(); err == nil {
			got <- said
		}
	}()
	select {
	case said := <-got:
		return said
	case <-time.After(10 * time.Second):
		require.Fail(t, "the gateway was told nothing")
		return nil
	}
}

func answer(t *testing.T, stream discardClient, said *tokenv1.DiscardTokensResponse) {
	t.Helper()
	require.NoError(t, stream.Send(&tokenv1.DiscardTokensRequest{Number: said.GetNumber()}))
}

// waits is how much longer the Bot's next run waits after a moment.
func (h *harness) waits(t *testing.T) time.Duration {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), moment)
	defer cancel()
	return h.broker.Wait(ctx, botUID).Round(time.Second)
}

// settles is that the Bot's next run waits for nothing, once the answers on their way have come.
func (h *harness) settles(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	assert.Zero(t, h.broker.Wait(ctx, botUID))
}

func TestDiscardTokens_HasTheGatewayDropAnEndedRunsTokenBeforeTheNextRun(t *testing.T) {
	h, at := inRun(t)
	stream, _ := h.follow(t, gatewayToken)
	require.Equal(t, time.Minute, h.serviceToken(t, gatewayToken, at), "a run may end and no word be sent of it")
	require.Zero(t, h.waits(t), "control: no run ended")

	h.broker.Discard(botUID)

	said := word(t, stream)
	assert.Equal(t, workspaceID, said.GetWorkspace().GetId())
	assert.Equal(t, 40*time.Second, h.waits(t), "the next run waits for the answer")
	answer(t, stream, said)
	h.settles(t)
}

func TestDiscardTokens_TellsOnlyOfABotWhoseTokenTheGatewayMayHold(t *testing.T) {
	h, at := inRun(t)
	stream, _ := h.follow(t, gatewayToken)
	h.serviceToken(t, gatewayToken, at)

	h.broker.Discard("another-bot-uid")
	h.broker.Discard(botUID)
	first := word(t, stream)
	answer(t, stream, first)
	h.settles(t)
	h.broker.Discard(botUID)
	assert.Zero(t, h.waits(t), "the run after used no token")
	h.serviceToken(t, gatewayToken, at)
	h.broker.Discard(botUID)

	assert.Equal(t, first.GetNumber()+1, word(t, stream).GetNumber(), "it was told of an end that ended nothing it holds")
}

// A gateway from before DiscardTokens opens no stream.
func TestDiscardTokens_AGatewayWithNoStreamKeepsARunsTokenForTenSecondsAndNoRunWaitsForIt(t *testing.T) {
	h, at := inRun(t)
	assert.Equal(t, 10*time.Second, h.serviceToken(t, gatewayToken, at))

	h.broker.Discard(botUID)

	assert.Zero(t, h.waits(t))
}

func TestDiscardTokens_OneGatewayOfTwoThatDoesNotAnswerHoldsTheNextRunUntilItHasDroppedItsTokensItself(t *testing.T) {
	h, at := inRun(t)
	answers, _ := h.follow(t, gatewayToken)
	silent, _ := h.follow(t, secondToken)
	h.serviceToken(t, gatewayToken, at)
	h.serviceToken(t, secondToken, at)

	h.broker.Discard(botUID)
	answer(t, answers, word(t, answers))
	word(t, silent)

	assert.Equal(t, 40*time.Second, h.waits(t))
	at.pass(39 * time.Second)
	assert.Equal(t, time.Second, h.waits(t))
	at.pass(time.Second)
	assert.Zero(t, h.waits(t))
}

func TestDiscardTokens_AGatewayWhoseStreamBrokeBeforeTheRunsEndIsWaitedForFromThen(t *testing.T) {
	h, at := inRun(t)
	stream, breaks := h.follow(t, gatewayToken)
	h.serviceToken(t, gatewayToken, at)
	breaks()
	_, err := stream.Recv()
	require.Error(t, err)
	// The broker finds it broken a little later, and gives a token for ten seconds from then on.
	require.Eventually(t, func() bool { return h.serviceToken(t, gatewayToken, at) == 10*time.Second }, 10*time.Second, time.Millisecond)
	at.pass(15 * time.Second)

	h.broker.Discard(botUID)

	assert.Equal(t, 25*time.Second, h.waits(t))
}

func TestDiscardTokens_AWordNotAnsweredIsToldAgainOnTheStreamTheGatewayOpensNext(t *testing.T) {
	h, at := inRun(t)
	first, _ := h.follow(t, gatewayToken)
	h.serviceToken(t, gatewayToken, at)
	h.broker.Discard(botUID)
	word(t, first)

	second, _ := h.follow(t, gatewayToken)

	_, err := first.Recv()
	assert.Equal(t, codes.Aborted, status.Code(err), "the one before is ended: %v", err)
	answer(t, second, word(t, second))
	h.settles(t)
	assert.Equal(t, time.Minute, h.serviceToken(t, gatewayToken, at), "the end of the one before ends the other")
}

func TestDiscardTokens_ATokenAskedForAsTheRunEndsIsDroppedToo(t *testing.T) {
	asked, ended := make(chan struct{}), make(chan struct{})
	h, at := inRun(t, func(c *tokenbroker.Config) {
		c.Run = func(string) (string, bool) {
			close(asked)
			<-ended
			return runName, true
		}
	})
	stream, _ := h.follow(t, gatewayToken)
	given := make(chan struct{})
	go func() {
		defer close(given)
		h.serviceToken(t, gatewayToken, at)
	}()
	<-asked

	h.broker.Discard(botUID)
	close(ended)

	assert.Equal(t, workspaceID, word(t, stream).GetWorkspace().GetId())
	<-given
}

func TestDiscardTokens_AdmitsTheGatewayAloneAndNoLongerThanItsTokenStands(t *testing.T) {
	h, _ := inRun(t, func(c *tokenbroker.Config) { c.ReviewEvery = 10 * time.Millisecond })
	for _, token := range []string{"forged-token", otherToken} {
		stream, err := h.client.DiscardTokens(metadata.AppendToOutgoingContext(t.Context(), "authorization", "Bearer "+token))
		require.NoError(t, err)
		_, err = stream.Recv()
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: %v", token, err)
	}
	stream, _ := h.follow(t, gatewayToken)
	other, _ := h.follow(t, secondToken)

	h.reviews.forget(gatewayToken)

	_, err := stream.Recv()
	assert.Equal(t, codes.Unauthenticated, status.Code(err), err)
	h.reviews.mu.Lock()
	h.reviews.err = assert.AnError
	h.reviews.mu.Unlock()
	ended := make(chan error, 1)
	go func() { _, err := other.Recv(); ended <- err }()
	select {
	case err := <-ended:
		assert.Fail(t, "a review that fails ends a stream", "%v", err)
	case <-time.After(moment):
	}
}

// A token bound to no Pod does not tell one gateway from another.
func TestDiscardTokens_AGatewayNoPodNamesIsHeldAndGivenARunsTokenForTenSeconds(t *testing.T) {
	h, at := inRun(t)
	h.reviews.tokens[gatewayToken] = tokenbroker.Caller{User: gatewayUser}
	h.follow(t, gatewayToken)

	assert.Equal(t, 10*time.Second, h.serviceToken(t, gatewayToken, at))
	h.broker.Discard(botUID)
	assert.Zero(t, h.waits(t))
}

func TestDiscardTokens_CloseEndsTheStreamsSoTheServerCanEnd(t *testing.T) {
	h, _ := inRun(t)
	stream, _ := h.follow(t, gatewayToken)

	h.broker.Close()

	_, err := stream.Recv()
	assert.Equal(t, codes.Unavailable, status.Code(err), err)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	assert.NoError(t, h.server.Config.Shutdown(ctx))
}

// countedConn counts what is written on it.
type countedConn struct {
	net.Conn
	writes *atomic.Int32
}

func (c countedConn) Write(p []byte) (int, error) {
	c.writes.Add(1)
	return c.Conn.Write(p)
}

// sluice pings each 30 seconds, and grpc-go's own server would close the connection after a few.
func TestDiscardTokens_AGatewaysPingsEndNoStream(t *testing.T) {
	h, _ := inRun(t)
	var writes atomic.Int32
	var protocols http.Protocols
	protocols.SetHTTP2(true)
	pinging := &http.Transport{
		Protocols: &protocols, HTTP2: &http.HTTP2Config{SendPingTimeout: time.Millisecond, PingTimeout: 10 * time.Second},
		TLSClientConfig: h.tls(),
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
			return countedConn{Conn: conn, writes: &writes}, err
		},
	}
	defer pinging.CloseIdleConnections()
	open, end := io.Pipe()
	defer func() { _ = end.Close() }()
	stream, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		h.server.URL+"/sluice.token.v1.TokenBroker/DiscardTokens", open)
	require.NoError(t, err)
	stream.Header.Set("Content-Type", "application/grpc")
	stream.Header.Set("Te", "trailers")
	stream.Header.Set(authorization, "Bearer "+gatewayToken)
	response, err := pinging.RoundTrip(stream)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	require.Equal(t, 2, response.ProtoMajor)
	ended := make(chan error, 1)
	go func() { _, err := response.Body.Read(make([]byte, 1)); ended <- err }()

	before := writes.Load()
	require.Eventually(t, func() bool { return writes.Load() > before+50 }, 10*time.Second, time.Millisecond, "it pings")

	select {
	case err := <-ended:
		assert.Fail(t, "the stream ended over its pings", "%v", err)
	case <-time.After(moment):
	}
}
