package account_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const invitationID = "6f1f3b7e-0f6c-4a53-9d37-0a9a7e1a1c11"

func answer(w http.ResponseWriter, status int, body any) bool {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if body != nil {
		_ = json.NewEncoder(w).Encode(body)
	}
	return true
}

func TestOversight_ReadsAndDecidesWhatTheOrganizationHolds(t *testing.T) {
	f := newFake()
	var sent []string
	var limit string
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		sent = append(sent, r.Method+" "+path)
		person := map[string]string{"grn": "grn:root/iam/user/mina", "name": "Mina"}
		request := map[string]any{
			"id": "r1", "org": "acme", "name": "Translator", "soul": "translate", "state": "asked",
			"ownedBy": "organization", "person": person, "requestedBy": map[string]string{"grn": "grn:root/iam/user/sam", "name": "sam"},
			"createdAt": "2026-12-13T00:00:00Z", "expiresAt": "2026-12-20T00:00:00Z",
		}
		registered := map[string]any{
			"grn": "grn:acme/iam/bot/painter", "name": "Painter", "state": "requested", "startedBy": "member",
			"owner": person, "soul": "paint", "soulVersion": 2, "isolation": "on_this_pc", "runsOn": "member_pc",
			"createdAt": "2026-12-13T00:00:00Z",
		}
		switch r.Method + " " + path {
		case "GET /v1/orgs/acme/bot-creation-requests":
			return answer(w, 200, map[string]any{"requests": []any{request}})
		case "POST /v1/orgs/acme/bot-creation-requests":
			return answer(w, 201, request)
		case "POST /v1/orgs/acme/bot-creation-requests/r1/withdraw":
			request["state"] = "withdrawn"
			return answer(w, 200, request)
		case "GET /v1/orgs/acme/bot-registrations":
			return answer(w, 200, map[string]any{"bots": []any{registered}})
		case "GET /v1/orgs/acme/registered-bots/painter":
			return answer(w, 200, registered)
		case "POST /v1/orgs/acme/bot-registrations":
			return answer(w, 201, registered)
		case "POST /v1/orgs/acme/registered-bots/painter/approval":
			registered["state"] = "active"
			return answer(w, 200, registered)
		case "GET /v1/orgs/acme/registered-bot-access":
			limit = r.URL.Query().Get("pageSize")
			return answer(w, 200, map[string]any{"entries": []any{map[string]any{
				"id": "a1", "bot": "grn:acme/iam/bot/painter", "botName": "Painter", "actor": "owner", "target": "mailbox",
				"openedAt": "2026-12-13T09:12:00Z", "recordedAt": "2026-12-13T09:12:01Z",
			}}})
		case "GET /v1/orgs/acme/audit-records":
			return answer(w, 200, map[string]any{"nextPageToken": "next", "records": []any{map[string]any{
				"id": 7, "action": "doc.read", "subject": "grn:root/iam/user/mina", "resource": "grn:acme/doc/x/1",
				"outcome": "deny", "kind": "denial", "count": 2, "service": "platform", "policyIds": []string{},
				"versionFrom": 1, "versionTo": 1, "firstAt": "2026-12-13T08:00:00Z", "lastAt": "2026-12-13T09:00:00Z",
			}}})
		case "GET /v1/orgs/acme/invitations":
			return answer(w, 200, map[string]any{"invitations": []any{map[string]any{
				"id": invitationID, "role": "member", "createdByGrn": "grn:root/iam/user/sam",
				"createdAt": "2026-12-11T00:00:00Z", "expiresAt": "2026-12-18T00:00:00Z",
			}}})
		case "POST /v1/orgs/acme/invitations":
			return answer(w, 201, map[string]any{"token": "tok", "orgGrn": "grn:root/iam/org/acme", "role": "admin", "expiresAt": "2026-12-20T00:00:00Z"})
		case "DELETE /v1/orgs/acme/invitations/" + invitationID:
			return answer(w, 204, nil)
		case "DELETE /v1/orgs/acme/registered-bots/painter":
			return answer(w, 204, nil)
		}
		return false
	}
	c, _ := signedIn(t, f)
	ctx := t.Context()

	requests, err := c.BotRequests(ctx, "acme")
	require.NoError(t, err)
	require.Len(t, requests, 1)
	assert.Equal(t, "Mina", requests[0].PersonName)
	assert.Equal(t, "sam", requests[0].RequestedBy)
	asked, err := c.RequestBot(ctx, "acme", "grn:root/iam/user/mina", "Translator", "translate")
	require.NoError(t, err)
	assert.Equal(t, "asked", asked.State)
	withdrawn, err := c.WithdrawBotRequest(ctx, "acme", "r1")
	require.NoError(t, err)
	assert.Equal(t, "withdrawn", withdrawn.State)

	registrations, err := c.OrgRegistrations(ctx, "acme")
	require.NoError(t, err)
	require.Len(t, registrations, 1)
	assert.Equal(t, "painter", registrations[0].Slug)
	assert.Equal(t, "Mina", registrations[0].OwnerName)
	one, err := c.OrgRegistration(ctx, "acme", "painter")
	require.NoError(t, err)
	assert.Equal(t, 2, one.SoulVersion)
	assert.Equal(t, "on_this_pc", one.Isolation)
	_, err = c.InviteBot(ctx, "acme", "grn:root/iam/user/mina", "Painter")
	require.NoError(t, err)
	approved, err := c.ApproveBot(ctx, "acme", "painter", 2)
	require.NoError(t, err)
	assert.Equal(t, "active", approved.State)
	require.NoError(t, c.EndOrgRegistration(ctx, "acme", "painter"))

	access, err := c.BotAccess(ctx, "acme", 100)
	require.NoError(t, err)
	require.Len(t, access, 1)
	assert.Equal(t, "mailbox", access[0].Target)
	assert.Equal(t, "painter", access[0].Bot)
	assert.Equal(t, "Painter", access[0].BotName)
	assert.Equal(t, "100", limit, "the page size goes to the organization")
	page, err := c.AuditRecords(ctx, "acme", "")
	require.NoError(t, err)
	assert.Equal(t, "next", page.Next)
	assert.Equal(t, "doc.read", page.Records[0].Action)

	invitations, err := c.Invitations(ctx, "acme")
	require.NoError(t, err)
	require.Len(t, invitations, 1)
	assert.Equal(t, invitationID, invitations[0].ID)
	invited, err := c.Invite(ctx, "acme", "admin")
	require.NoError(t, err)
	assert.Equal(t, "tok", invited.Token)
	require.NoError(t, c.Revoke(ctx, "acme", invitationID))
	assert.Contains(t, sent, "DELETE /v1/orgs/acme/invitations/"+invitationID)
}

func TestOversight_AnswersTheOrganizationsRefusal(t *testing.T) {
	f := newFake()
	f.refuse = http.StatusForbidden
	c, _ := signedIn(t, f)

	_, err := c.Invitations(t.Context(), "acme")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refused 403")
	assert.Error(t, c.EndOrgRegistration(t.Context(), "acme", "painter"))
}

func TestRevoke_RefusesAnIdentifierThatIsNoInvitation(t *testing.T) {
	c, _ := signedIn(t, newFake())

	assert.Error(t, c.Revoke(t.Context(), "acme", "not-a-uuid"))
}
