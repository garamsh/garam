package bot

import (
	"bytes"
	"context"
	"encoding/pem"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// steadyIdentity holds one token and keeps what it was told is refused.
type steadyIdentity struct {
	refused []string
	// none says the token is not held yet.
	none func() bool
}

func (i *steadyIdentity) Token() string {
	if i.none != nil && i.none() {
		return ""
	}
	return "token"
}
func (*steadyIdentity) Obtained() <-chan struct{}            { return nil }
func (i *steadyIdentity) Refused(token string)               { i.refused = append(i.refused, token) }
func (*steadyIdentity) Proof(m, u, _ string) (string, error) { return m + " " + u, nil }

// reported runs a presence against a garam that answers each report with
// answer, for d of its clock, which is at work while working of the time
// passed says so.
func reported(t *testing.T, d time.Duration, working func(time.Duration) bool, answer func(body string) int,
	tokenFrom ...time.Duration,
) (sent []string, identity *steadyIdentity, log string) {
	t.Helper()
	var passed time.Duration
	garam := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		assert.Equal(t, "PUT /bots/grn:acme%2Fiam%2Fbot%2Fscout/presence", r.Method+" "+r.URL.EscapedPath())
		assert.Equal(t, "DPoP token", r.Header.Get("Authorization"))
		assert.Equal(t, "PUT https://garam.test/bots/grn:acme%2Fiam%2Fbot%2Fscout/presence", r.Header.Get(headerProof))
		sent = append(sent, passed.String()+" "+string(body))
		w.WriteHeader(answer(string(body)))
	}))
	t.Cleanup(garam.Close)
	root := filepath.Join(t.TempDir(), "garam.crt")
	require.NoError(t, os.WriteFile(root, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: garam.Certificate().Raw}), 0o600))
	identity = &steadyIdentity{none: func() bool { return len(tokenFrom) > 0 && passed < tokenFrom[0] }}
	controller, err := NewControllerClient(ControllerConfig{
		URL: garam.URL, Origin: "https://garam.test", RootFile: root, Address: "grn:acme/iam/bot/scout", Identity: identity,
	})
	require.NoError(t, err)
	out := &bytes.Buffer{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	start := time.Unix(1000, 0)
	(&presence{
		controller: controller,
		working:    func() bool { return working(passed) },
		now:        func() time.Time { return start.Add(passed) },
		sleep: func(_ context.Context, wait time.Duration) error {
			if passed += wait; passed > d {
				cancel()
				return ctx.Err()
			}
			return nil
		},
		logger: slog.New(slog.NewTextHandler(out, nil)),
	}).run(ctx)
	return sent, identity, out.String()
}

func busyFromFour(passed time.Duration) bool { return passed >= 4*time.Second }

func TestPresence_ReportsAChangeAtOnceAndOtherwiseEveryThirtySeconds(t *testing.T) {
	sent, _, log := reported(t, 36*time.Second, busyFromFour, func(string) int { return http.StatusNoContent })

	assert.Equal(t, []string{`0s {"status":"online"}`, `4s {"status":"working"}`, `34s {"status":"working"}`}, sent)
	assert.Empty(t, log)
}

func TestPresence_AGaramThatTakesNoWorkingIsToldOnlineAtOnceAndFromThenOn(t *testing.T) {
	sent, _, _ := reported(t, 36*time.Second, busyFromFour, func(body string) int {
		if strings.Contains(body, "working") {
			return http.StatusBadRequest
		}
		return http.StatusNoContent
	})

	assert.Equal(t, []string{
		`0s {"status":"online"}`, `4s {"status":"working"}`, `4s {"status":"online"}`, `34s {"status":"online"}`,
	}, sent)
}

func TestPresence_ARefusedReportIsAskedAgainAndSaysNothingAgainstTheToken(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusNotFound} {
		sent, identity, log := reported(t, 62*time.Second, busyFromFour, func(string) int { return status })

		assert.Equal(t, []string{`0s {"status":"online"}`, `30s {"status":"working"}`, `1m0s {"status":"working"}`}, sent)
		assert.Empty(t, identity.refused)
		assert.Equal(t, 1, strings.Count(log, "presence not reported"))
	}
}

func TestPresence_AFailedReportIsMadeAgainAfterFiveSecondsDoublingToThirty(t *testing.T) {
	sent, _, _ := reported(t, 95*time.Second, func(time.Duration) bool { return false }, func(string) int {
		return http.StatusServiceUnavailable
	})

	online := ` {"status":"online"}`
	assert.Equal(t, []string{"0s" + online, "5s" + online, "15s" + online, "35s" + online, "1m5s" + online, "1m35s" + online}, sent)
}

func TestPresence_ATokenNotYetHeldIsWaitedForShortlyAndNotWarnedOf(t *testing.T) {
	sent, _, log := reported(t, 6*time.Second, func(time.Duration) bool { return false },
		func(string) int { return http.StatusNoContent }, time.Second)

	assert.Equal(t, []string{`5s {"status":"online"}`}, sent)
	assert.Empty(t, log)
}

// garam keeps none of a change that comes within 2 seconds of a report, so a short task's end waits.
func TestPresence_AChangeWaitsTwoAndAHalfSecondsFromTheReportBefore(t *testing.T) {
	sent, _, _ := reported(t, 12*time.Second, func(passed time.Duration) bool { return passed >= 2*time.Second && passed < 6*time.Second },
		func(string) int { return http.StatusNoContent })

	assert.Equal(t, []string{`0s {"status":"online"}`, `4s {"status":"working"}`, `8s {"status":"online"}`}, sent)
}
