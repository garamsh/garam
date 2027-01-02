package scenario_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	workersqlite "github.com/garamsh/garam/garam-desktop/internal/worker/sqlite"
)

// workFiles answers the routes of a worker's files, which the reference
// daemon does not serve, and keeps what was asked of them.
type workFiles struct {
	mu    sync.Mutex
	asked []string
}

func (f *workFiles) serve(w http.ResponseWriter, r *http.Request) bool {
	rest, ok := strings.CutPrefix(r.URL.Path, v1alpha1.Prefix+"/objects/Bot/")
	bot, route, of := strings.Cut(rest, "/")
	answers := map[string]string{
		"clones": `{"base":"b1"}`,
		"take":   `{"base":"b1","commit":"c1"}`,
	}
	answer, known := answers[route]
	if !ok || !of || !known || r.Method != http.MethodPost {
		return false
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return true
	}
	f.mu.Lock()
	f.asked = append(f.asked, route+" "+bot+" "+string(body))
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, answer)
	return true
}

// A lead with the workers' tools on starts two workers, answers what one
// asks, takes what the other made and dismisses both (ADR-0505). The
// engines are the story's: what a model does with the tools is not shown
// here.
func TestStory_ALeadWorksWithTwoWorkers(t *testing.T) {
	developer := false
	s := beginWith(t, func(p *app.HubParts) {
		p.WorkerTools = true
		// A lead is woken by its workers only where it runs isolated.
		p.Seats = developing{SeatPlace: p.Daemon, on: &developer}
	})
	files := &workFiles{}
	s.daemon.mu.Lock()
	s.daemon.serveWork = files.serve
	s.daemon.mu.Unlock()
	lead, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "scout", SOUL: "You help."})
	require.NoError(t, err)
	s.serve(t)

	s.chat(t, lead.ID, "split this in two")
	first := s.wake(t, lead.ID)
	start := func(name string, copies []map[string]string) {
		t.Helper()
		got := s.call(t, lead.ID, bottool.StartWorker, map[string]any{"name": name, "work": "do " + name, "copies": copies})
		require.False(t, got.IsError, "%s", text(t, got))
	}
	start("asker", nil)
	start("coder", []map[string]string{{"folder": "repo", "branch": "main"}})
	s.end(t, lead.ID, first.id, "started both")

	all, err := s.hub.Workers.List(t.Context(), lead.ID, lead.ID)
	require.NoError(t, err)
	require.Len(t, all, 2)
	byName := map[string]worker.Worker{}
	for _, w := range all {
		byName[w.Name] = w
	}
	asker, coder := byName["asker"], byName["coder"]

	teller := worker.NewTeller(workersqlite.New(s.db), s.hub.Messages)
	// round follows and gives the turns, and tells the lead how they
	// ended, as the app's loops do.
	round := func() {
		t.Helper()
		require.NoError(t, s.hub.Workers.Round(t.Context()))
		require.NoError(t, teller.Tell(t.Context()))
	}
	// inHand has side's engine take the one turn it was given.
	inHand := func(side string) given {
		t.Helper()
		fresh := s.daemon.fresh(side)
		require.Len(t, fresh, 1, "%s was given one turn", side)
		s.daemon.take(fresh[0])
		require.NoError(t, s.daemon.StartMessageTask(side, "work", fresh[0].id))
		return fresh[0]
	}
	finish := func(side string, turn given, result string) {
		t.Helper()
		require.NoError(t, s.daemon.FinishMessage(side, turn.id, v1alpha1.OutcomeDone, result))
		round()
		assert.True(t, s.suspended(t, side), "%s is stopped between turns", side)
	}

	round()
	// The copies are made first, and their worker is given its turn after.
	round()
	asking, coding := inHand(asker.SideBot), inHand(coder.SideBot)
	assert.Equal(t, []string{bottool.AskLead}, s.listed(t, asker.SideBot), "a worker has no tool of the hub's")

	got := s.call(t, asker.SideBot, bottool.AskLead, map[string]any{"question": "which port?"})
	require.False(t, got.IsError, "%s", text(t, got))
	finish(asker.SideBot, asking, "I asked")
	finish(coder.SideBot, coding, "the branch is ready")

	// The courier writes the wake and gives it at its next pass.
	s.deliver(t)
	woken := s.wake(t, lead.ID)
	assert.Contains(t, woken.content, "which port?")
	got = s.call(t, lead.ID, bottool.TellWorker, map[string]any{"id": asker.ID, "words": "port 8080"})
	require.False(t, got.IsError, "%s", text(t, got))
	got = s.call(t, lead.ID, bottool.TakeFromWorker, map[string]any{"id": coder.ID, "copy": "copy-repo"})
	require.False(t, got.IsError, "%s", text(t, got))
	s.end(t, lead.ID, woken.id, "answered and took")

	round()
	answered := inHand(asker.SideBot)
	assert.Contains(t, answered.content, "port 8080")
	finish(asker.SideBot, answered, "done on 8080")

	s.deliver(t)
	last := s.wake(t, lead.ID)
	assert.Contains(t, last.content, "done on 8080")
	for _, w := range []worker.Worker{asker, coder} {
		got = s.call(t, lead.ID, bottool.DismissWorker, map[string]any{"id": w.ID})
		require.False(t, got.IsError, "%s", text(t, got))
	}
	s.end(t, lead.ID, last.id, "all done")
	round()

	for _, w := range []worker.Worker{asker, coder} {
		d, err := s.hub.Workers.Read(t.Context(), w.ID)
		require.NoError(t, err)
		assert.Equal(t, worker.StateDismissed, d.State)
		assert.True(t, s.suspended(t, w.SideBot), "%s runs nothing", w.Name)
	}
	files.mu.Lock()
	defer files.mu.Unlock()
	require.Len(t, files.asked, 2)
	assert.True(t, strings.HasPrefix(files.asked[0], "clones "+coder.SideBot+" "), files.asked[0])
	assert.True(t, strings.HasPrefix(files.asked[1], "take "+coder.SideBot+" "), files.asked[1])
}

// suspended says whether the daemon holds name stopped.
func (s *story) suspended(t *testing.T, name string) bool {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", s.daemon.socket)
		},
	}}
	response, err := client.Get("http://daemon" + v1alpha1.Prefix + "/objects/Bot/" + name)
	require.NoError(t, err)
	defer func() { require.NoError(t, response.Body.Close()) }()
	require.Equal(t, http.StatusOK, response.StatusCode)
	var entry v1alpha1.Entry
	require.NoError(t, json.NewDecoder(response.Body).Decode(&entry))
	return entry.Stopped || entry.Stopping
}
