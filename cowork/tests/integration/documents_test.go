package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coworksdk "github.com/garamsh/garam/lib/cowork-sdk-go"
)

type apiDocument struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Scope     string   `json:"scope"`
	Team      string   `json:"team"`
	Owner     string   `json:"owner"`
	Attendees []string `json:"attendees"`
	Assignee  string   `json:"assignee"`
	Status    string   `json:"status"`
	Due       string   `json:"due"`
}

func (s *stack) document(t *testing.T, who, method, path, body string, want int) apiDocument {
	t.Helper()
	status, got := s.call(t, who, method, path, body)
	require.Equal(t, want, status, got)
	var d apiDocument
	if want < 300 {
		require.NoError(t, json.Unmarshal([]byte(got), &d))
	}
	return d
}

// TestDocuments_AMineMeetingIsReadByItsOwnerAndAttendeesAlone creates
// a meeting for ada and bob, and reads it from Postgres as each of
// them and as carol, whom the platform allows: carol is refused it and
// does not find it in the list. A page made the old way is the
// control, read by all three as an organisation note.
func TestDocuments_AMineMeetingIsReadByItsOwnerAndAttendeesAlone(t *testing.T) {
	s := newStack(t)
	meeting := s.document(t, "ada", http.MethodPost, "/orgs/acme/pages",
		`{"title":"sync","kind":"meeting","scope":"mine","attendees":["grn:root/iam/user/bob","grn:root/iam/user/bob"]}`, http.StatusCreated)
	assert.Equal(t, "meeting", meeting.Kind)
	assert.Equal(t, "grn:root/iam/user/ada", meeting.Owner)
	assert.Equal(t, []string{"grn:root/iam/user/bob"}, meeting.Attendees)
	old := s.createPage(t, "old")

	got := s.document(t, "bob", http.MethodGet, "/orgs/acme/pages/"+meeting.ID, "", http.StatusOK)
	assert.Equal(t, "mine", got.Scope)
	s.document(t, "carol", http.MethodGet, "/orgs/acme/pages/"+meeting.ID, "", http.StatusForbidden)
	s.document(t, "carol", http.MethodPatch, "/orgs/acme/pages/"+meeting.ID, `{"title":"x"}`, http.StatusForbidden)
	s.document(t, "carol", http.MethodDelete, "/orgs/acme/pages/"+meeting.ID, "", http.StatusForbidden)

	var ids []string
	for _, p := range s.list(t, "carol") {
		ids = append(ids, p.ID)
	}
	assert.Equal(t, []string{old}, ids)
	assert.Len(t, s.list(t, "bob"), 2)
	oldDoc := s.document(t, "carol", http.MethodGet, "/orgs/acme/pages/"+old, "", http.StatusOK)
	assert.Equal(t, [2]string{"note", "organisation"}, [2]string{oldDoc.Kind, oldDoc.Scope})
}

// TestDocuments_ATaskKeepsItsFieldsAndAScopeReachesWhatIsBeneath
// creates a task with an assignee and a due date, changes its status,
// then places a page and its child in a team and reads both back.
func TestDocuments_ATaskKeepsItsFieldsAndAScopeReachesWhatIsBeneath(t *testing.T) {
	s := newStack(t)
	task := s.document(t, "ada", http.MethodPost, "/orgs/acme/pages",
		`{"title":"ship","kind":"task","assignee":"grn:root/iam/user/bob","due":"2026-12-31"}`, http.StatusCreated)
	assert.Equal(t, [3]string{"todo", "grn:root/iam/user/bob", "2026-12-31"}, [3]string{task.Status, task.Assignee, task.Due})

	task = s.document(t, "bob", http.MethodPatch, "/orgs/acme/pages/"+task.ID, `{"status":"done","due":""}`, http.StatusOK)
	assert.Equal(t, [3]string{"done", "grn:root/iam/user/bob", ""}, [3]string{task.Status, task.Assignee, task.Due})
	s.document(t, "ada", http.MethodPatch, "/orgs/acme/pages/"+task.ID, `{"scope":"team"}`, http.StatusBadRequest)

	top := s.createPage(t, "top")
	status, body := s.call(t, "ada", http.MethodPost, "/orgs/acme/pages", `{"title":"child","parent":"`+top+`"}`)
	require.Equal(t, http.StatusCreated, status, body)
	var child apiDocument
	require.NoError(t, json.Unmarshal([]byte(body), &child))
	s.document(t, "ada", http.MethodPatch, "/orgs/acme/pages/"+top, `{"scope":"team","team":"core"}`, http.StatusOK)

	got := s.document(t, "ada", http.MethodGet, "/orgs/acme/pages/"+child.ID, "", http.StatusOK)
	assert.Equal(t, [2]string{"team", "core"}, [2]string{got.Scope, got.Team})
	s.document(t, "ada", http.MethodPatch, "/orgs/acme/pages/"+child.ID, `{"scope":"mine"}`, http.StatusConflict)
}

// TestDocuments_ANoteRoundTripsThroughTheGeneratedClient creates a note
// and a task through lib/cowork-sdk-go, the generated client a caller
// uses, and reads each back: a note's answer carries no status, assignee
// or due, and a task's carries its status. The note is the document the
// contract must tell the truth about (ADR-0215 §3).
func TestDocuments_ANoteRoundTripsThroughTheGeneratedClient(t *testing.T) {
	s := newStack(t)
	client, err := coworksdk.NewClientWithResponses(s.url, coworksdk.WithRequestEditorFn(
		func(_ context.Context, req *http.Request) error {
			req.AddCookie(&http.Cookie{Name: "garam_session", Value: "ada"})
			return nil
		},
	))
	require.NoError(t, err)

	note, err := client.CreatePageWithResponse(context.Background(), "acme",
		coworksdk.CreatePageJSONRequestBody{Title: "notes"})
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, note.StatusCode(), string(note.Body))
	require.NotNil(t, note.JSON201)
	assert.Equal(t, coworksdk.DocumentKindNote, note.JSON201.Kind)
	assert.Nil(t, note.JSON201.Status)
	assert.Nil(t, note.JSON201.Assignee)
	assert.Nil(t, note.JSON201.Due)
	assert.NotContains(t, string(note.Body), `"status"`)

	read, err := client.GetPageWithResponse(context.Background(), "acme", note.JSON201.Id)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, read.StatusCode(), string(read.Body))
	require.NotNil(t, read.JSON200)
	assert.Nil(t, read.JSON200.Status)
	assert.Nil(t, read.JSON200.Assignee)
	assert.Nil(t, read.JSON200.Due)
	assert.NotContains(t, string(read.Body), `"status"`)

	kind := coworksdk.DocumentKindTask
	task, err := client.CreatePageWithResponse(context.Background(), "acme",
		coworksdk.CreatePageJSONRequestBody{Title: "ship", Kind: &kind})
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, task.StatusCode(), string(task.Body))
	require.NotNil(t, task.JSON201)
	// The control: the field is absent on a note and present on a task,
	// so the note's absence is the document's and not a response that
	// dropped the field for every page.
	require.NotNil(t, task.JSON201.Status, string(task.Body))
	assert.Equal(t, coworksdk.DocumentStatusTodo, *task.JSON201.Status)
	assert.Nil(t, task.JSON201.Assignee)
}
