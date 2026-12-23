package loginrenewal_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/loginrenewal"
)

func TestAfter_EndsARunOnceItsEngineRenewsNoLogin(t *testing.T) {
	var answer atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(int(answer.Load()))
	}))
	defer proxy.Close()
	stopped := func(url string) func() bool {
		t.Setenv(loginrenewal.Variable, url)
		ctx, stop := context.WithCancel(t.Context())
		run, release := loginrenewal.After(ctx)
		t.Cleanup(release)
		require.NoError(t, run.Err())
		stop()
		return func() bool { return run.Err() != nil }
	}

	require.Eventually(t, stopped(""), 5*time.Second, time.Millisecond, "a place that keeps no login")
	answer.Store(loginrenewal.Settled)
	require.Eventually(t, stopped(proxy.URL), 5*time.Second, time.Millisecond)
	answer.Store(http.StatusBadGateway)
	require.Eventually(t, stopped(proxy.URL), 5*time.Second, time.Millisecond, "a proxy that cannot tell")
	answer.Store(loginrenewal.Renewing)
	ended := stopped(proxy.URL)
	require.Never(t, ended, 200*time.Millisecond, 5*time.Millisecond)
	answer.Store(loginrenewal.Settled)
	require.Eventually(t, ended, 5*time.Second, time.Millisecond)
}

func TestWait_GoesOnNoLongerThanAsked(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(loginrenewal.Renewing)
	}))
	defer proxy.Close()
	t.Setenv(loginrenewal.Variable, proxy.URL)
	now := time.Now()

	loginrenewal.Wait(t.Context(), now.Add(100*time.Millisecond))

	require.Less(t, time.Since(now), 5*time.Second)
	require.GreaterOrEqual(t, time.Since(now), 100*time.Millisecond)
}
