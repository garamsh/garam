package account_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

const placedInstance = "grn:acme/iam/instance/a1"

// placedCase is one bot of a cluster: what garam judges of it, what the
// cluster made of its setup at generation 2, the one now declared, and
// how it is to stand.
type placedCase struct {
	id, status, reason string
	// outcome is what the cluster made of the setup, empty where its
	// report says nothing of it, and of is the generation it is of.
	outcome string
	of      int
	// running is its Running condition's status, empty for none.
	running, why string

	stands, judged, because string
}

var placedCases = []placedCase{
	{id: "runs", status: "Unknown", reason: "NotReported", outcome: "applied", of: 2, running: "True", why: "Running", stands: "online", judged: "True", because: "Running"},
	{id: "starts", status: "Unknown", reason: "NotReported", outcome: "applied", of: 2, running: "False", why: "WaitingForControllerTrust", stands: "offline", judged: "False", because: "Starting"},
	{id: "invalid", status: "Unknown", reason: "NotReported", outcome: "applied", of: 2, running: "False", why: "BotInvalid", stands: "offline", judged: "False", because: "BotInvalid"},
	{id: "others", status: "Unknown", reason: "NotReported", outcome: "applied", of: 2, running: "False", why: "NotFromGaram", stands: "offline", judged: "False", because: "NotFromGaram"},
	{id: "failed", status: "Unknown", reason: "NotReported", outcome: "applied", of: 2, running: "False", why: "Error", stands: "offline", judged: "False", because: "Failed"},
	{id: "applied", status: "Unknown", reason: "NotReported", outcome: "applied", of: 2, stands: "offline", judged: "Unknown", because: "NotReported"},
	{id: "earlier", status: "Unknown", reason: "NotReported", outcome: "applied", of: 1, running: "True", why: "Running", stands: "offline", judged: "Unknown", because: "NotReported"},
	{id: "refused", status: "False", reason: "Stopped", outcome: "refused", of: 2, stands: "offline", judged: "False", because: "BotInvalid"},
	{id: "away", status: "Unknown", reason: "PlaceUnreachable", outcome: "applied", of: 2, running: "True", why: "Running", stands: "offline", judged: "Unknown", because: "PlaceUnreachable"},
	{id: "stale", status: "Unknown", reason: "ReportStale", outcome: "applied", of: 2, running: "True", why: "Running", stands: "offline", judged: "Unknown", because: "ReportStale"},
	{id: "stopped", status: "False", reason: "Stopped", outcome: "applied", of: 2, running: "True", why: "Running", stands: "offline", judged: "False", because: "Stopped"},
}

// placedOnCluster has garam answer placedCases on one cluster, and counts
// the reads of its report. With refuse, the report is refused.
func placedOnCluster(f *fake, refuse bool) *int {
	f.places = map[string][]string{"acme/connector": {"a1"}}
	reads := new(int)
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		bots, declared, outcomes, objects := []any{}, []any{}, []any{}, []any{}
		for _, c := range placedCases {
			bots = append(bots, map[string]any{
				"grn": "grn:acme/iam/bot/" + c.id, "name": c.id, "namespace": "bots", "instance": placedInstance, "instanceName": "one",
				"availability": map[string]any{"status": c.status, "reason": c.reason},
			})
			declared = append(declared, map[string]any{"id": c.id, "generation": 2, "instance": placedInstance,
				"object": map[string]any{"kind": "Bot"}, "createdAt": placedAt, "updatedAt": placedAt})
			outcomes = append(outcomes, map[string]any{"id": c.id, "generation": c.of, "outcome": c.outcome})
			conditions := []any{"not a condition"}
			if c.running != "" {
				conditions = append(conditions, map[string]any{"type": "Running", "status": c.running, "reason": c.why, "observedGeneration": 7})
			}
			objects = append(objects, map[string]any{"kind": "Bot", "owner": "garam", "declarationId": c.id, "generation": 7,
				"apiVersion": "v1alpha1", "name": c.id, "namespace": "bots", "uid": c.id, "status": map[string]any{"conditions": conditions}})
		}
		at := "/v1/orgs/acme/installations/connector/instances/a1/"
		switch r.Method + " " + path {
		case "GET /v1/orgs/acme/chat/bots":
			return answer(w, 200, map[string]any{"bots": bots})
		case "GET /v1/orgs/acme/presence":
			return answer(w, 200, map[string]any{"entries": []any{}})
		case "GET /v1/orgs/acme/installations":
			return answer(w, 200, []any{map[string]any{"grn": "grn:acme/iam/installation/connector", "name": "c"}})
		case "GET /v1/orgs/acme/installations/connector/instances":
			return answer(w, 200, []any{map[string]any{"grn": placedInstance, "name": "one"}})
		case "GET " + at + "declarations":
			return answer(w, 200, map[string]any{"declarations": declared})
		case "GET " + at + "report":
			*reads++
			if refuse {
				return answer(w, 403, map[string]any{"code": "x", "detail": "no"})
			}
			return answer(w, 200, map[string]any{"instance": placedInstance, "lastContactAt": placedAt, "report": map[string]any{
				"connector": map[string]any{"version": "1"}, "declarations": outcomes, "objects": objects, "observedAt": placedAt}})
		}
		return false
	}
	return reads
}

func TestPresence_SaysABotGaramHasNoWordOfByWhatItsClusterMadeOfItsSetup(t *testing.T) {
	f := newFake()
	reads := placedOnCluster(f, false)
	c, _ := signedIn(t, f)

	entries, err := c.Presence(t.Context(), "acme")

	require.NoError(t, err)
	want := make([]account.Presence, 0, len(placedCases))
	for _, p := range placedCases {
		want = append(want, account.Presence{Who: "grn:acme/iam/bot/" + p.id, Status: p.stands, Judged: p.judged, Reason: p.because})
	}
	assert.ElementsMatch(t, want, entries)
	assert.Equal(t, 1, *reads, "a cluster's report is read once for all its bots")
}

func TestPresence_KeepsGaramsJudgementWhereTheReportIsRefused(t *testing.T) {
	f := newFake()
	reads := placedOnCluster(f, true)
	c, _ := signedIn(t, f)

	entries, err := c.Presence(t.Context(), "acme")

	require.NoError(t, err)
	require.Len(t, entries, len(placedCases))
	for i, p := range placedCases {
		assert.Equal(t, account.Presence{Who: "grn:acme/iam/bot/" + p.id, Status: "offline", Judged: p.status, Reason: p.reason}, entries[i])
	}
	assert.Equal(t, 1, *reads)
}

func TestAvailability_OfABotWhosePlaceIsNamedReadsWhatThePlaceMadeOfItsSetup(t *testing.T) {
	f := newFake()
	placedOnCluster(f, false)
	inner := f.extra
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if path == "/v1/orgs/acme/bots/runs/availability" {
			return answer(w, 200, map[string]any{"status": "Unknown", "reason": "NotReported", "version": 1, "since": placedAt})
		}
		return inner(w, r, path)
	}
	c, _ := signedIn(t, f)

	got, err := c.Availability(t.Context(), account.Bot{ID: "runs", Place: account.Place{Org: "acme", GRN: placedInstance}}, nil)

	require.NoError(t, err)
	assert.Equal(t, account.StatusTrue, got.Status)
	assert.Equal(t, "Running", got.Reason)
}
