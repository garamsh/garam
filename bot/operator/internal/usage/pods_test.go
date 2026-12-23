package usage_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/usage"
)

// The UIDs of the test's Pods, which the gateway names its workspaces by.
const (
	uidA       = "6f1c2a9e-3b7d-4a51-9c0e-2d8f5b1a7c34"
	uidMoved   = "0b9d4e21-8a6f-4c13-b7e2-5f3a9d1c6e80"
	uidNowhere = "d4a7f0c2-1e59-4b86-8c3d-9a2f6e0b5d17"
)

// The gateway's records and events in the JSON garamsh/sluice v0.1.0-dev.6 writes them: egressapi's
// LLMUsage and LLMLimit as the data of a CloudEvent whose subject is the record's workspace, sent in a
// batch (egressapi/events.go, internal/events).
type (
	secretRef struct {
		Caller string `json:"caller"`
		Name   string `json:"name"`
	}
	llmUsage struct {
		Workspace    string    `json:"workspace"`
		Secret       secretRef `json:"secret"`
		Model        string    `json:"model"`
		Minute       time.Time `json:"minute"`
		Requests     int64     `json:"requests"`
		InputTokens  int64     `json:"inputTokens"`
		OutputTokens int64     `json:"outputTokens"`
		Refused      int64     `json:"refused"`
	}
	llmLimit struct {
		Workspace  string    `json:"workspace"`
		Secret     secretRef `json:"secret"`
		Model      string    `json:"model"`
		Limit      string    `json:"limit"`
		At         time.Time `json:"at"`
		RetryAfter time.Time `json:"retryAfter"`
	}
	sluiceEvent struct {
		SpecVersion     string    `json:"specversion"`
		ID              string    `json:"id"`
		Source          string    `json:"source"`
		Type            string    `json:"type"`
		Subject         string    `json:"subject"`
		DataContentType string    `json:"datacontenttype"`
		Time            time.Time `json:"time"`
		Data            any       `json:"data"`
	}
)

var at = time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

func sluiceUsage(id, workspace string) sluiceEvent {
	return sluiceEvent{SpecVersion: specVersion, ID: id, Source: source, Type: "sh.garam.sluice.llm.usage",
		Subject: workspace, DataContentType: jsonData, Time: at,
		Data: llmUsage{Workspace: workspace, Secret: secretRef{Caller: caller, Name: route}, Model: model,
			Minute: at, Requests: 3, InputTokens: 30, OutputTokens: 12, Refused: 1}}
}

func sluiceLimit(id, workspace string) sluiceEvent {
	return sluiceEvent{SpecVersion: specVersion, ID: id, Source: source, Type: "sh.garam.sluice.llm.limit",
		Subject: workspace, DataContentType: jsonData, Time: at,
		Data: llmLimit{Workspace: workspace, Secret: secretRef{Caller: caller, Name: route}, Model: model,
			Limit: "tokensPerDay", At: at, RetryAfter: at.Add(14 * time.Hour)}}
}

// send posts events as the gateway does, one batch under its token, and takes a 202.
func (f *fixture) send(events ...sluiceEvent) {
	f.t.Helper()
	require.Equal(f.t, http.StatusAccepted, f.answer(events...))
}

func (f *fixture) answer(events ...sluiceEvent) int {
	f.t.Helper()
	token := f.token("system:serviceaccount:egress-system:sluice", usage.DefaultAudience)
	return f.post(token, "application/cloudevents-batch+json", events)
}

// reported are the ids of the events a report would carry.
func (f *fixture) reported() []string {
	held, _, _ := f.buffer.Pending(connection.MaxUsagePerReport)
	ids := make([]string, 0, len(held))
	for _, e := range held {
		ids = append(ids, e.ID)
	}
	return ids
}

// runOnce runs the Pods' loop through its first list.
func (f *fixture) runOnce() {
	f.t.Helper()
	require.ErrorIs(f.t, f.pods.Run(context.Background()), context.Canceled)
}

func TestReceiver_ReportsTheGatewaysEventsOfAPodsUIDAsTheDeclarationOfItsBot(t *testing.T) {
	f := newFixture(t)
	f.listed = map[string]usage.Workspace{
		uidA:     {BotNamespace: botNamespace, BotName: "a", BotUID: uidOfA},
		uidMoved: {BotNamespace: botNamespace, BotName: "a", BotUID: "uid-before"},
	}

	f.send(sluiceUsage(firstEvent, uidA), sluiceLimit("e-2", uidA), sluiceUsage("e-3", uidMoved), sluiceUsage("e-4", uidNowhere))

	held, _, _ := f.buffer.Pending(connection.MaxUsagePerReport)
	require.Len(t, held, 2, "a Bot since replaced and a UID no Pod has are left out")
	assert.Equal(t, connection.UsageEvent{ID: firstEvent, Source: source, Type: connection.UsageTypeLLMUsage, Time: at,
		Data: connection.UsageData{DeclarationID: declarationOfA, Route: route, Model: model,
			Requests: 3, InputTokens: 30, OutputTokens: 12, Refused: 1}}, held[0])
	assert.Equal(t, declarationOfA, held[1].Data.DeclarationID)
	assert.Equal(t, connection.LimitTokensPerDay, held[1].Data.Limit)
}

func TestReceiver_ReportsTheEventsOfAPodGoneBeforeTheyArrive(t *testing.T) {
	f := newFixture(t)
	f.listed = map[string]usage.Workspace{uidA: {BotNamespace: botNamespace, BotName: "a", BotUID: uidOfA}}
	f.runOnce()
	f.listed = nil
	f.now = f.now.Add(time.Minute)
	f.runOnce()

	f.now = f.now.Add(usage.PodsKept - time.Minute)
	f.send(sluiceUsage(firstEvent, uidA))
	assert.Equal(t, []string{firstEvent}, f.reported(), "a Pod listed before it went is remembered")

	f.now = f.now.Add(time.Second)
	f.send(sluiceUsage("e-2", uidA))
	assert.Equal(t, []string{firstEvent}, f.reported(), "and forgotten past PodsKept")
}

func TestReceiver_ListsOnceForAUIDNoPodHasAndNoSoonerThanTheFloor(t *testing.T) {
	f := newFixture(t)
	f.send(sluiceUsage(firstEvent, uidNowhere), sluiceUsage("e-2", uidMoved))
	f.send(sluiceUsage("e-3", uidNowhere))
	assert.Equal(t, 1, f.lists, "one list answers a batch's unknown UIDs, and a UID known to name no Pod lists nothing")
	assert.Empty(t, f.waits)

	f.send(sluiceUsage("e-4", "a1b2c3d4-0000-4000-8000-000000000000"))
	assert.Equal(t, 2, f.lists)
	assert.Equal(t, []time.Duration{5 * time.Second}, f.waits, "a second list waits for the floor")
}

func TestReceiver_ListsAgainForAPodMadeAfterTheLastList(t *testing.T) {
	f := newFixture(t)
	f.runOnce()
	f.listed = map[string]usage.Workspace{uidA: {BotNamespace: botNamespace, BotName: "a", BotUID: uidOfA}}

	f.send(sluiceUsage(firstEvent, uidA))

	assert.Equal(t, []string{firstEvent}, f.reported())
}

func TestReceiver_AnswersAPostWhoseWorkspaceItCouldNotReadToBeSentAgain(t *testing.T) {
	f := newFixture(t)
	bot := usage.Workspace{BotNamespace: botNamespace, BotName: "a", BotUID: uidOfA}
	f.listed = map[string]usage.Workspace{uidA: bot}
	f.runOnce()
	f.listed = map[string]usage.Workspace{uidA: bot, uidMoved: bot}
	f.listErr = errors.New("the API server is away")
	batch := []sluiceEvent{sluiceUsage(firstEvent, uidA), sluiceUsage("e-2", uidMoved), sluiceUsage("e-3", uidNowhere)}

	require.Equal(t, http.StatusServiceUnavailable, f.answer(batch...))
	assert.Equal(t, []string{firstEvent}, f.reported(), "what it could name is held")
	assert.Equal(t, 2, f.lists, "one list that failed answers the whole post")

	// garam accepts a report before the gateway sends the batch again.
	_, _, mark := f.buffer.Pending(connection.MaxUsagePerReport)
	f.buffer.Taken(mark)
	f.listErr = nil

	f.send(batch...)
	assert.Equal(t, []string{"e-2"}, f.reported(),
		"the failed list remembers no UID as naming no Pod, and the accepted event is not reported again")
}

func TestPods_ForgetsTheLongestUnseenPastMaxPods(t *testing.T) {
	f := newFixture(t)
	bot := usage.Workspace{BotNamespace: botNamespace, BotName: "a", BotUID: uidOfA}
	f.listed = map[string]usage.Workspace{uidA: bot}
	f.runOnce()
	f.listed = map[string]usage.Workspace{}
	for i := range usage.MaxPods {
		f.listed[time.Duration(i).String()] = bot
	}
	f.now = f.now.Add(time.Minute)
	f.runOnce()

	f.send(sluiceUsage(firstEvent, uidA), sluiceUsage("e-2", time.Duration(1).String()))

	assert.Equal(t, []string{"e-2"}, f.reported())
}

func TestReceiver_LogsHowManyEventsItDroppedByWhy(t *testing.T) {
	var log bytes.Buffer
	f := newFixtureLogging(t, slog.New(slog.NewJSONHandler(&log, nil)))
	f.listed = map[string]usage.Workspace{
		uidA:     {BotNamespace: botNamespace, BotName: "a", BotUID: uidOfA},
		uidMoved: {BotNamespace: botNamespace, BotName: "gone", BotUID: "uid-gone"},
	}
	unknownType := sluiceUsage(firstEvent, uidA)
	unknownType.Type = "sh.garam.sluice.dns.refused"
	noModel := sluiceUsage("e-2", uidA)
	noModel.Data = llmUsage{Workspace: uidA, Secret: secretRef{Name: route}, Minute: at}

	f.send(unknownType, noModel, sluiceUsage("e-3", uidNowhere), sluiceUsage("e-4", uidNowhere),
		sluiceUsage("e-5", uidMoved))

	assert.Contains(t, log.String(),
		`"unknownType":1,"unreadable":1,"unknownWorkspace":2,"undeclaredBot":1`)
}
