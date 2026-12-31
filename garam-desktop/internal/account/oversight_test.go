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
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		person := map[string]string{"grn": "grn:root/iam/user/mina", "name": "Mina"}
		registered := map[string]any{
			"grn": "grn:acme/iam/bot/painter", "name": "Painter", "state": "requested",
			"owner": person, "soul": "paint", "soulVersion": 2, "isolation": "on_this_pc",
			"createdAt": "2026-12-13T00:00:00Z",
		}
		switch r.Method + " " + path {
		case "GET /v1/orgs/acme/bot-registrations":
			return answer(w, 200, map[string]any{"bots": []any{registered}})
		case "GET /v1/orgs/acme/registered-bots/painter":
			return answer(w, 200, registered)
		case "POST /v1/orgs/acme/registered-bots/painter/approval":
			registered["state"] = "active"
			return answer(w, 200, registered)
		case "GET /v1/orgs/acme/invitations":
			return answer(w, 200, map[string]any{"invitations": []any{map[string]any{
				"id": invitationID, "role": "member", "createdByGrn": "grn:root/iam/user/sam",
				"createdAt": "2026-12-11T00:00:00Z", "expiresAt": "2026-12-18T00:00:00Z",
			}}})
		case "DELETE /v1/orgs/acme/registered-bots/painter":
			return answer(w, 204, nil)
		}
		return false
	}
	c, _ := signedIn(t, f)
	ctx := t.Context()

	registrations, err := c.OrgRegistrations(ctx, "acme")
	require.NoError(t, err)
	require.Len(t, registrations, 1)
	assert.Equal(t, "painter", registrations[0].Slug)
	assert.Equal(t, "Mina", registrations[0].OwnerName)
	one, err := c.OrgRegistration(ctx, "acme", "painter")
	require.NoError(t, err)
	assert.Equal(t, 2, one.SoulVersion)
	assert.Equal(t, "on_this_pc", one.Isolation)
	approved, err := c.ApproveBot(ctx, "acme", "painter", 2)
	require.NoError(t, err)
	assert.Equal(t, "active", approved.State)
	require.NoError(t, c.EndOrgRegistration(ctx, "acme", "painter"))

	invitations, err := c.Invitations(ctx, "acme")
	require.NoError(t, err)
	require.Len(t, invitations, 1)
	assert.Equal(t, invitationID, invitations[0].ID)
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

func TestOrgRegistrations_AnswersNoneWhereTheRouteIsGone(t *testing.T) {
	f := newFake()
	f.refuse = http.StatusGone
	c, _ := signedIn(t, f)

	all, err := c.OrgRegistrations(t.Context(), "acme")

	require.NoError(t, err)
	assert.Empty(t, all)
}
