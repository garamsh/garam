package workspaceaccess_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

const (
	available = "Available"
	starting  = "Starting"
	failed    = "Failed"
	reporting = 5 * time.Second
	every     = 5 * time.Millisecond
)

// hosts stands in for the watched namespaces' Bots, their Pods and the condition each holds.
type hosts struct {
	mu   sync.Mutex
	held map[string]*workspaceaccess.Available // by the Bot's name
	all  map[string]workspaceaccess.Host
}

func newHosts() *hosts {
	return &hosts{held: map[string]*workspaceaccess.Available{}, all: map[string]workspaceaccess.Host{}}
}

func (h *hosts) Hosts(_ context.Context, namespace string) ([]workspaceaccess.Host, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []workspaceaccess.Host
	for name, host := range h.all {
		if host.Bot.Namespace != namespace {
			continue
		}
		host.Held = ""
		if held := h.held[name]; held != nil {
			host.Held = held.Reason
		}
		out = append(out, host)
	}
	return out, nil
}

func (h *hosts) WriteAvailable(_ context.Context, bot workspaceaccess.Bot, _ string, want *workspaceaccess.Available) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.held[bot.Name] = want
	return nil
}

func (h *hosts) set(host workspaceaccess.Host) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.all[host.Bot.Name] = host
}

// reason is the reason of the condition the Bot holds, and empty where it holds none.
func (h *hosts) reason(name string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if held := h.held[name]; held != nil {
		return held.Reason
	}
	return ""
}

func (h *hosts) message(name string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.held[name].Message
}

func (h *hosts) becomes(t *testing.T, name, reason string) {
	t.Helper()
	require.Eventually(t, func() bool { return h.reason(name) == reason }, reporting, every,
		"the condition is %q, not %q", h.reason(name), reason)
}

func (h *hosts) stays(t *testing.T, name, reason string) {
	t.Helper()
	require.Never(t, func() bool { return h.reason(name) != reason }, 150*time.Millisecond, every)
}

// host is the Bot and Pod of p, its container running.
func (p *process) host(uid string) workspaceaccess.Host {
	return workspaceaccess.Host{
		Bot: workspaceaccess.Bot{Namespace: watched, Name: mira}, UID: uid, Generation: 3, Exists: true,
		PodUID: p.pod.UID, Reports: true, Container: p.pod.Container,
	}
}

func forHosting(claims *jwt.Claims, _ map[string]any) {
	claims.Audience = jwt.Audience{hosting.ClusterAudience}
}

func reportPath(name string) string { return hosting.BotsPath + name + hosting.AvailabilitySuffix }

func reportOf(reason string) hosting.Report {
	return hosting.Report{
		Available: reason == available, Reason: reason, Since: time.Now().UTC().Format(time.RFC3339), ObservedGeneration: 3,
	}
}

func (p *process) report(name, reason string) answered {
	return p.call(http.MethodPut, reportPath(name), reportOf(reason))
}

// hostingPlace is a service, its Bot mira and an instance of it that holds a credential of interface 9.
func hostingPlace(t *testing.T) (*harness, *hosts, *process, workspaceaccess.Host) {
	t.Helper()
	held := newHosts()
	h := newHarness(t, options{hosts: held})
	declared := h.bot()
	p := h.instanceIn(watched, declared, forHosting)
	host := p.host(declared.UID)
	held.set(host)
	return h, held, p, host
}

func TestHosting_WritesWhatTheBotsProcessReports(t *testing.T) {
	_, held, p, _ := hostingPlace(t)
	held.becomes(t, mira, starting)
	for _, reason := range []string{available, "WaitingForWorkspace", "Queued", "EgressLimit", available} {
		require.Equal(t, http.StatusNoContent, p.report(mira, reason).status)
		held.becomes(t, mira, reason)
	}
	require.Equal(t, http.StatusNoContent, p.report(mira, "Queued").status)
	held.becomes(t, mira, "Queued")
	assert.Equal(t, "The cluster has no room for the bot's workspace yet.", held.message(mira))
}

// Only the credential names the Bot a report is of (HOST-1).
func TestHosting_AProcessCannotReportAnotherBot(t *testing.T) {
	h, held, p, _ := hostingPlace(t)
	const rin = "rin"
	h.namespaces.set(func(n *namespaces) {
		n.bots[workspaceaccess.Bot{Namespace: watched, Name: rin}] = workspaceaccess.Declared{UID: "rin-uid"}
	})
	held.set(workspaceaccess.Host{
		Bot: workspaceaccess.Bot{Namespace: watched, Name: rin}, UID: "rin-uid", Exists: true, PodUID: "rin-pod",
		Reports: true, Container: "containerd://rin",
	})
	held.becomes(t, rin, starting)

	refused := p.report(rin, available)
	assert.Equal(t, http.StatusForbidden, refused.status)
	assert.Equal(t, access.CodeUnknownBot, refused.code)
	held.stays(t, rin, starting)
	held.stays(t, mira, starting)

	p.botHeader = []string{rin}
	assert.Equal(t, http.StatusForbidden, p.report(rin, available).status, "nor by naming it in Garam-Bot")
	held.stays(t, rin, starting)

	p.botHeader = nil
	require.Equal(t, http.StatusNoContent, p.report(mira, available).status, "control: its own")
	held.becomes(t, mira, available)
	held.stays(t, rin, starting)
}

func TestHosting_AdmitsAHostByItsOwnCredentialAndKeyAlone(t *testing.T) {
	h, _, p, _ := hostingPlace(t)
	require.Equal(t, http.StatusNoContent, p.report(mira, available).status, "control")

	workspaces := *p
	workspaces.credential = h.credential(watched, p.podName, p.pod.UID)
	assert.Equal(t, access.CodeInvalidCredential, workspaces.report(mira, available).code, "interface 7's credential")
	assert.Equal(t, access.CodeInvalidCredential, p.acquire().code, "interface 9's credential, at interface 7")

	other := *p
	other.key = h.key()
	assert.Equal(t, access.CodeInvalidKey, other.report(mira, available).code, "another key")

	stray := h.instanceIn(watched, workspaceaccess.Declared{UID: "another-bot"}, forHosting)
	refused := stray.report(mira, available)
	assert.Equal(t, http.StatusForbidden, refused.status)
	assert.Equal(t, access.Code(hosting.CodeUnknownHost), refused.code, "a Pod that runs no such Bot")
}

func TestHosting_RefusesABodyThatIsNoReportAndACallItDoesNotServe(t *testing.T) {
	_, held, p, _ := hostingPlace(t)
	held.becomes(t, mira, starting)
	for name, body := range map[string]any{
		"an unknown member":         map[string]any{"available": true, "reason": available, "bot": "rin"},
		"True with another reason":  hosting.Report{Available: true, Reason: starting, Since: "2026-12-27T00:00:00Z", ObservedGeneration: 1},
		"the manager's own reason":  reportOf("NotFromGaram"),
		"no body":                   nil,
		"a reason of no such form ": reportOf("0/3 nodes are available"),
	} {
		refused := p.call(http.MethodPut, reportPath(mira), body)
		assert.Equal(t, http.StatusBadRequest, refused.status, name)
		assert.Equal(t, access.CodeInvalid, refused.code, name)
	}
	held.stays(t, mira, starting)
	assert.Equal(t, http.StatusNotFound, p.call(http.MethodGet, hosting.AssignmentPath, nil).status, "HOST-2")
}

func TestHosting_AProcessThatStopsReportingIsNotAvailable(t *testing.T) {
	h, held, p, _ := hostingPlace(t)
	require.Equal(t, http.StatusNoContent, p.report(mira, available).status)
	held.becomes(t, mira, available)

	h.advance(hosting.ReportStale - 5*time.Second)
	held.stays(t, mira, available)
	h.advance(10 * time.Second)
	held.becomes(t, mira, "Unresponsive")
}

func TestHosting_AProcessThatEndedIsNotAvailable(t *testing.T) {
	_, held, p, host := hostingPlace(t)
	require.Equal(t, http.StatusNoContent, p.report(mira, available).status)
	held.becomes(t, mira, available)

	ended := host
	ended.Container, ended.Ended = "", workspaceaccess.Ended{Reason: failed, Message: "out of memory"}
	held.set(ended)
	held.becomes(t, mira, failed)

	again := host
	again.Container = "containerd://again"
	held.set(again)
	held.becomes(t, mira, starting)

	held.set(host)
	held.becomes(t, mira, available)
	gone := host
	gone.Exists = false
	held.set(gone)
	held.becomes(t, mira, "Stopped")
}

// A Pod a manager of an earlier release made holds no credential of interface 9: its process says nothing,
// and that is not a word on it.
func TestHosting_SaysNothingOfAProcessThatWasGivenNoWayToReport(t *testing.T) {
	h, held, _, host := hostingPlace(t)
	held.becomes(t, mira, starting)
	host.Reports = false
	held.set(host)
	held.becomes(t, mira, "")
	h.advance(10 * hosting.ReportStale)
	held.stays(t, mira, "")
}

// A connector that starts again has heard no process yet, and a process whose reports failed tries again up
// to a minute apart: what the connector before it wrote stands for longer than that, and not for ever.
func TestHosting_ARestartedConnectorKeepsAConditionUntilAReportIsDue(t *testing.T) {
	held := newHosts()
	h := newHarness(t, options{hosts: held})
	// The time before a pass first sees the Bot does not count.
	h.advance(time.Hour)
	declared := h.bot()
	p := h.instanceIn(watched, declared, forHosting)
	held.held[mira] = &workspaceaccess.Available{Reason: available, Generation: 3}
	held.set(p.host(declared.UID))

	held.stays(t, mira, available)
	h.advance(110 * time.Second)
	held.stays(t, mira, available)
	h.advance(15 * time.Second)
	held.becomes(t, mira, "Unresponsive")
}

func TestHosting_AProcessWhoseReportsAreNeverTakenDoesNotStayStarting(t *testing.T) {
	h, held, _, host := hostingPlace(t)
	held.becomes(t, mira, starting)
	h.advance(110 * time.Second)
	held.stays(t, mira, starting)
	h.advance(15 * time.Second)
	held.becomes(t, mira, "Unresponsive")

	host.Container = "containerd://again"
	held.set(host)
	held.becomes(t, mira, starting)
}
