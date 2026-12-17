package account_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	"github.com/garamsh/garam/lib/session"
)

// fake is garam's public API as far as the account path reaches it:
// the device grant, the lists down to a place's declarations, and the
// availability route as ADR-0197 has it.
type fake struct {
	mu      sync.Mutex
	orgs    []string
	places  map[string][]string // "org/installation" -> instance ids
	decls   []map[string]any
	version int64
	status  string
	changed chan struct{}
	queries []string
	// extra answers the paths a test of its own sets up; it reports whether it did.
	extra  func(w http.ResponseWriter, r *http.Request, path string) bool
	refuse int
	// nickname is what the person is called once renamed.
	nickname string
	// notifications is what the person chose, nil while they chose
	// nothing.
	notifications map[string]bool
	// language is what the person chose, empty while they chose nothing.
	language string
	// records are the identifiers of the bot records.
	records []string
	// unlisted leaves the person out of an organization's members.
	unlisted bool
	// changes records the member writes the platform took, as
	// "METHOD path body".
	changes []string
	// userGRN is who /me names, "grn:user:u-1" where empty.
	userGRN string
	// placed are the declarations the person placed on their own
	// default-cluster instance, by id.
	placed map[string]json.RawMessage
	order  []string
	// generation is how many times each placed declaration was written.
	generation map[string]int
	// refusePersonal answers the person's declaration routes with a
	// status for a method ("GET", "POST", "PUT", "DELETE"), by method.
	refusePersonal map[string]int
}

func newFake() *fake {
	return &fake{
		orgs:    []string{"acme", "zeta"},
		places:  map[string][]string{"acme/connector": {"b2", "a1"}, "zeta/connector": {"c3"}},
		version: 1, status: "True", changed: make(chan struct{}),
	}
}

// bump moves the availability to status, as a report or a sweep does.
func (f *fake) bump(status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.version++
	f.status = status
	close(f.changed)
	f.changed = make(chan struct{})
}

func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	switch path {
	case "/v1/auth/device":
		send(w, map[string]any{"device_code": "secret-device-code", "user_code": "ABCD-EFGH",
			"verification_uri": "/device", "verification_uri_complete": "/device?code=ABCD-EFGH",
			"expires_in": 600, "interval": 0})
		return
	case "/v1/auth/device/token":
		send(w, map[string]any{"access_token": "access-1", "token_type": "Bearer", "expires_in": 3600,
			"refresh_token": "refresh-1", "refresh_token_expires_in": 86400})
		return
	case "/v1/auth/logout":
		w.WriteHeader(http.StatusNoContent)
		return
	}
	f.mu.Lock()
	f.queries = append(f.queries, path+"?"+r.URL.RawQuery)
	refuse := f.refuse
	f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer access-1" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if refuse != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(refuse)
		_ = json.NewEncoder(w).Encode(map[string]string{"kind": "x", "detail": "refused " + strconv.Itoa(refuse)})
		return
	}
	if f.extra != nil && f.extra(w, r, path) {
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(path, "/v1"), "/"), "/")
	switch {
	case path == "/v1/me" && r.Method == http.MethodPatch:
		var body struct {
			Nickname string `json:"nickname"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.nickname = strings.TrimSpace(body.Nickname)
		send(w, map[string]any{"grn": "grn:user:u-1", "nickname": f.nickname})
	case path == "/v1/me/preferences" && r.Method == http.MethodPatch:
		var body struct {
			Notifications map[string]bool `json:"notifications"`
			Language      string          `json:"language"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if f.notifications == nil {
			f.notifications = map[string]bool{"chats": true, "faults": true}
		}
		for kind, on := range body.Notifications {
			f.notifications[kind] = on
		}
		if body.Language != "" {
			f.language = body.Language
		}
		send(w, f.preferences())
	case path == "/v1/me/preferences":
		send(w, f.preferences())
	case path == "/v1/me":
		name := "sam"
		if f.nickname != "" {
			name = f.nickname
		}
		who := "grn:user:u-1"
		if f.userGRN != "" {
			who = f.userGRN
		}
		send(w, map[string]any{"grn": who, "nickname": name})
	case parts[0] == "me" && len(parts) >= 3 && parts[1] == "default-cluster" && parts[2] == "declarations":
		f.personal(w, r, parts[3:])
	case path == "/v1/me/installations":
		send(w, []map[string]any{
			{"grn": "grn:user-u1/iam/installation/garam-default-cluster", "botHosting": true},
			{"grn": "grn:user-u1/iam/installation/garam-bot-connector", "botHosting": true},
			{"grn": "grn:user-u1/iam/installation/notes", "botHosting": false},
		})
	case path == "/v1/me/installations/garam-bot-connector/instances":
		send(w, []map[string]any{{"grn": "grn:user-u1/iam/instance/lab1", "name": "home lab"}})
	case parts[0] == "me" && len(parts) >= 6 && parts[1] == "installations" && parts[3] == "instances" && parts[5] == "declarations":
		f.personal(w, r, parts[6:])
	case path == "/v1/orgs":
		from, to, next := fakePage(r, len(f.orgs))
		out := []map[string]any{}
		for i := from; i < to; i++ {
			out = append(out, map[string]any{"grn": grn.Org(f.orgs[i]).String(), "name": f.orgs[i], "createdAt": time.Unix(0, 0)})
		}
		send(w, map[string]any{"organizations": out, "nextPageToken": next})
	case len(parts) == 4 && parts[2] == "members" && r.Method != http.MethodGet:
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.changes = append(f.changes, r.Method+" "+path+" "+strings.TrimSpace(string(body)))
		f.mu.Unlock()
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		send(w, map[string]any{"userGrn": parts[3], "role": "member", "since": time.Unix(0, 0)})
	case len(parts) == 5 && parts[2] == "bots" && parts[4] == "start":
		f.mu.Lock()
		f.changes = append(f.changes, r.Method+" "+path)
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case len(parts) == 3 && parts[2] == "leave":
		f.mu.Lock()
		f.changes = append(f.changes, r.Method+" "+path)
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case len(parts) == 3 && parts[2] == "transfer-ownership":
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.changes = append(f.changes, r.Method+" "+path+" "+strings.TrimSpace(string(body)))
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case len(parts) == 3 && parts[2] == "members":
		members := []map[string]any{{"userGrn": "grn:user:u-9", "role": "owner", "since": time.Unix(0, 0)}}
		if !f.unlisted {
			members = append(members, map[string]any{"userGrn": "grn:user:u-1", "role": "admin", "since": time.Unix(0, 0)})
		}
		send(w, members)
	case len(parts) == 3 && parts[2] == "bot-usage":
		send(w, map[string]any{"period": "2026-12-01", "hours": 85, "limit": 100, "state": "warning",
			"notices": []map[string]any{{"kind": "warning", "at": time.Unix(0, 0).UTC()},
				{"kind": "egress-limit", "at": time.Unix(60, 0).UTC(), "bot": "grn:acme/iam/bot/rev"}}})
	case len(parts) == 3 && parts[2] == "iam-policies":
		send(w, []map[string]any{{"id": "p1", "name": "admins", "kind": "permit", "status": "active", "defaultVersion": 3}})
	case len(parts) == 3 && parts[2] == "permission-checks" && r.Method == http.MethodPost:
		var body struct {
			Checks []struct {
				Action string `json:"action"`
			} `json:"checks"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		results := []map[string]any{}
		for _, c := range body.Checks {
			decision := "allow"
			if strings.HasSuffix(c.Action, ".delete") {
				decision = "deny"
			}
			results = append(results, map[string]any{"action": c.Action, "decision": decision})
		}
		send(w, map[string]any{"results": results})
	case len(parts) == 3 && parts[2] == "bots":
		from, to, next := fakePage(r, len(f.records))
		out := []map[string]any{}
		for i := from; i < to; i++ {
			out = append(out, map[string]any{"grn": grn.New(parts[1], "bot", f.records[i]).String(), "name": "bot " + f.records[i],
				"orgGrn": grn.Org(parts[1]).String(), "provisioningState": "ready", "runtimeState": "connected",
				"provisioningSince": time.Unix(0, 0), "runtimeSince": time.Unix(0, 0), "createdAt": time.Unix(0, 0), "updatedAt": time.Unix(0, 0)})
		}
		send(w, map[string]any{"bots": out, "nextPageToken": next})
	case len(parts) == 3 && parts[2] == "operators":
		send(w, []map[string]any{{"grn": grn.New(parts[1], "operator", "k1").String(), "name": "k1", "description": "main cluster",
			"orgGrn": grn.Org(parts[1]).String(), "registeredBy": "grn:user:u-1", "createdAt": time.Unix(0, 0),
			"controlEndpoint": "https://k1.example"}})
	case len(parts) == 3 && parts[2] == "installations":
		out := []map[string]any{}
		if len(f.places[parts[1]+"/connector"]) > 0 {
			out = append(out, map[string]any{"grn": grn.New(parts[1], "installation", "connector").String()})
		}
		send(w, out)
	case len(parts) == 5 && parts[4] == "instances":
		out := []map[string]any{}
		for _, id := range f.places[parts[1]+"/"+parts[3]] {
			out = append(out, map[string]any{"grn": grn.New(parts[1], "instance", id).String(), "name": "place " + id})
		}
		send(w, out)
	case len(parts) == 7 && parts[6] == "declarations":
		send(w, map[string]any{"declarations": f.decls})
	case len(parts) == 5 && parts[2] == "bots" && parts[4] == "availability":
		f.availability(w, r)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// personal is the person's own default-cluster declarations (ADR-0250).
func (f *fake) personal(w http.ResponseWriter, r *http.Request, rest []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	var write struct {
		Object json.RawMessage `json:"object"`
	}
	_ = json.Unmarshal(body, &write)
	f.changes = append(f.changes, r.Method+" "+r.URL.Path+" "+strings.TrimSpace(string(body)))
	if status := f.refusePersonal[r.Method]; status != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"kind": "x", "detail": "refused " + strconv.Itoa(status)})
		return
	}
	if f.generation == nil {
		f.generation = map[string]int{}
	}
	one := func(id string, _ int) map[string]any {
		return map[string]any{"id": id, "instance": "grn:user-u1/iam/instance/i", "generation": f.generation[id],
			"object": f.placed[id], "createdAt": time.Unix(0, 0), "updatedAt": time.Unix(0, 0)}
	}
	if f.placed == nil {
		f.placed = map[string]json.RawMessage{}
	}
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		list := []map[string]any{}
		for _, id := range f.order {
			list = append(list, one(id, 0))
		}
		send(w, map[string]any{"declarations": list})
	case len(rest) == 0 && r.Method == http.MethodPost:
		id := "decl-" + strconv.Itoa(len(f.order)+1)
		f.placed[id] = write.Object
		f.generation[id] = 1
		f.order = append(f.order, id)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(one(id, 0))
	case len(rest) == 1 && r.Method == http.MethodPut:
		f.placed[rest[0]] = write.Object
		f.generation[rest[0]]++
		send(w, one(rest[0], 0))
	case len(rest) == 1 && r.Method == http.MethodDelete:
		delete(f.placed, rest[0])
		f.order = slices.DeleteFunc(f.order, func(id string) bool { return id == rest[0] })
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// availability holds a request that names the current version until
// the version moves or the request ends.
func (f *fake) availability(w http.ResponseWriter, r *http.Request) {
	after, held := r.URL.Query().Get("after"), false
	for {
		f.mu.Lock()
		current, changed := f.version, f.changed
		f.mu.Unlock()
		if after == "" || after != strconv.FormatInt(current, 10) || held {
			break
		}
		select {
		case <-changed:
		case <-r.Context().Done():
			return
		}
		held = true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	send(w, map[string]any{"bot": "grn:acme/app/bot/x", "place": "p", "status": f.status, "reason": "Why",
		"observedGeneration": nil, "since": time.Unix(100, 0), "version": f.version,
		"lastContactAt": nil, "observedAt": nil, "reported": nil})
}

func declaration(id, kind, namespace, name string) map[string]any {
	return map[string]any{"id": id, "instance": "p", "generation": 1, "createdAt": time.Unix(0, 0), "updatedAt": time.Unix(0, 0),
		"object": map[string]any{"apiVersion": "bot.garam.sh/v1alpha1", "kind": kind,
			"metadata": map[string]string{"namespace": namespace, "name": name}}}
}

// signedIn is a client of f that has finished the device sign-in, and
// the credentials file it kept.
// preferences is the person's, with every notification on and the
// system's language until they chose.
func (f *fake) preferences() map[string]any {
	on := map[string]bool{"chats": true, "faults": true}
	if f.notifications != nil {
		on = f.notifications
	}
	language := "system"
	if f.language != "" {
		language = f.language
	}
	return map[string]any{"notifications": on, "language": language}
}

func signedIn(t *testing.T, f *fake) (*account.Client, string) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	c := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	_, err = c.StartSignIn(context.Background())
	require.NoError(t, err)
	require.NoError(t, c.FinishSignIn(context.Background()))
	return c, path
}

func TestMe_NamesThePersonAndTheirOrganizations(t *testing.T) {
	c, _ := signedIn(t, newFake())

	got, err := c.Me(t.Context())

	require.NoError(t, err)
	assert.Equal(t, account.Person{Name: "sam", Orgs: []account.Org{{ID: "acme", Name: "acme"}, {ID: "zeta", Name: "zeta"}}}, got)
}

func TestOrgs_ListsThePersonsOrganizations(t *testing.T) {
	c, _ := signedIn(t, newFake())

	got, err := c.Orgs(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []account.Org{{ID: "acme", Name: "acme"}, {ID: "zeta", Name: "zeta"}}, got)
}

func TestRole_IsTheOneTheOrganizationListsForThePerson(t *testing.T) {
	c, _ := signedIn(t, newFake())

	got, err := c.Role(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, "admin", got)
}

func TestRole_IsEmptyWhileTheOrganizationDoesNotListThePerson(t *testing.T) {
	f := newFake()
	f.unlisted = true
	c, _ := signedIn(t, f)

	got, err := c.Role(t.Context(), "acme")

	require.NoError(t, err)
	assert.Empty(t, got, "no role is made up")
}

func TestRole_AnswersARefusalOfTheMembersAndNeverARole(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)
	f.mu.Lock()
	f.refuse = http.StatusForbidden
	f.mu.Unlock()

	got, err := c.Role(t.Context(), "acme")

	require.Error(t, err)
	assert.Equal(t, errorx.KindPermissionDenied, errorx.KindOf(err))
	assert.Empty(t, got)
}

func TestMembers_ListTheOrganizationsPeopleAndMarkThePerson(t *testing.T) {
	c, _ := signedIn(t, newFake())

	got, err := c.Members(t.Context(), "acme")

	require.NoError(t, err)
	for i := range got {
		got[i].Since = got[i].Since.UTC() // Parse answers Local where the offset matches, UTC elsewhere
	}
	assert.Equal(t, []account.Member{
		{ID: "grn:user:u-9", Role: "owner", Since: time.Unix(0, 0).UTC()},
		{ID: "grn:user:u-1", Role: "admin", Since: time.Unix(0, 0).UTC(), You: true},
	}, got)
}

func TestMemberChanges_AreSentToTheOrganizationsMemberRoutes(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)

	require.NoError(t, c.SetMemberRole(t.Context(), "acme", "grn:user:u-9", "member"))
	require.NoError(t, c.RemoveMember(t.Context(), "acme", "grn:user:u-9"))
	require.NoError(t, c.TransferOwnership(t.Context(), "acme", "grn:user:u-9"))
	require.NoError(t, c.LeaveOrg(t.Context(), "acme"))

	f.mu.Lock()
	defer f.mu.Unlock()
	assert.Equal(t, []string{
		`PATCH /v1/orgs/acme/members/grn:user:u-9 {"role":"member"}`,
		"DELETE /v1/orgs/acme/members/grn:user:u-9 ",
		`POST /v1/orgs/acme/transfer-ownership {"to":"grn:user:u-9"}`,
		"POST /v1/orgs/acme/leave",
	}, f.changes)
}

func TestMemberChanges_AnswerARefusalWithItsKind(t *testing.T) {
	for status, kind := range map[int]errorx.Kind{
		http.StatusForbidden: errorx.KindPermissionDenied,
		http.StatusConflict:  errorx.KindFailedPrecondition,
	} {
		f := newFake()
		c, _ := signedIn(t, f)
		f.mu.Lock()
		f.refuse = status
		f.mu.Unlock()

		for name, err := range map[string]error{
			"role":     c.SetMemberRole(t.Context(), "acme", "grn:user:u-9", "member"),
			"remove":   c.RemoveMember(t.Context(), "acme", "grn:user:u-9"),
			"transfer": c.TransferOwnership(t.Context(), "acme", "grn:user:u-9"),
			"leave":    c.LeaveOrg(t.Context(), "acme"),
		} {
			require.Error(t, err, name)
			assert.Equal(t, kind, errorx.KindOf(err), name)
		}
	}
}

func TestStartWorkspace_PostsTheWordToTheBotsStartRoute(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)

	require.NoError(t, c.StartWorkspace(t.Context(), "acme", "rev"))

	f.mu.Lock()
	defer f.mu.Unlock()
	assert.Equal(t, []string{"POST /v1/orgs/acme/bots/rev/start"}, f.changes)
}

func TestStartWorkspace_AnswersARefusalWithItsKind(t *testing.T) {
	for status, kind := range map[int]errorx.Kind{
		http.StatusForbidden: errorx.KindPermissionDenied,
		http.StatusConflict:  errorx.KindFailedPrecondition,
	} {
		f := newFake()
		c, _ := signedIn(t, f)
		f.mu.Lock()
		f.refuse = status
		f.mu.Unlock()

		err := c.StartWorkspace(t.Context(), "acme", "rev")

		require.Error(t, err)
		assert.Equal(t, kind, errorx.KindOf(err))
	}
}

func TestBotUsage_IsTheMonthsHoursAgainstTheLimit(t *testing.T) {
	c, _ := signedIn(t, newFake())

	got, err := c.BotUsage(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, account.BotUsage{
		Period: "2026-12-01", Hours: 85, Limit: 100, State: "warning",
		Notices: []account.Notice{{Kind: "warning", At: time.Unix(0, 0).UTC()},
			{Kind: "egress-limit", At: time.Unix(60, 0).UTC(), Bot: "rev"}},
	}, got, "an egress-limit notice names its bot by the identifier its GRN carries")
}

func TestBotUsage_AnswersARefusalAndNeverNumbers(t *testing.T) {
	for status, kind := range map[int]errorx.Kind{
		http.StatusForbidden:          errorx.KindPermissionDenied,
		http.StatusNotFound:           errorx.KindNotFound,
		http.StatusServiceUnavailable: errorx.KindUnavailable,
	} {
		f := newFake()
		c, _ := signedIn(t, f)
		f.refuse = status

		got, err := c.BotUsage(t.Context(), "acme")

		require.Error(t, err, status)
		assert.Equal(t, kind, errorx.KindOf(err), status)
		assert.Zero(t, got.Limit)
	}
}

func TestPlaces_WalkEveryOrganizationAndInstallationAsThePerson(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)

	places, err := c.Places(context.Background())

	require.NoError(t, err)
	var got []string
	for _, p := range places {
		got = append(got, p.Org+"/"+p.Installation+"/"+p.Instance+" "+p.Name)
	}
	assert.Equal(t, []string{
		"acme/connector/a1 place a1", "acme/connector/b2 place b2", "zeta/connector/c3 place c3",
	}, got, "sorted by organization and installation, then name")
}

func TestPlaces_PageThroughOrganizationsBeyondOnePage(t *testing.T) {
	f := newFake()
	f.orgs, f.places = nil, map[string][]string{}
	for i := 0; i < 250; i++ {
		f.orgs = append(f.orgs, "org"+strconv.Itoa(i))
	}
	f.places["org249/connector"] = []string{"z9"}
	c, _ := signedIn(t, f)

	places, err := c.Places(context.Background())

	require.NoError(t, err)
	require.Len(t, places, 1, "the last organization, on the third page, is reached")
	assert.Equal(t, "org249", places[0].Org)
}

func TestBots_ListOnlyDeclaredBotsSortedByNamespaceAndName(t *testing.T) {
	f := newFake()
	f.decls = []map[string]any{
		declaration("decl-2", "Bot", "team-b", "mira"),
		declaration("decl-9", "Secret", "team-a", "key"),
		declaration("decl-1", "Bot", "team-a", "reviewer"),
	}
	c, _ := signedIn(t, f)
	place := account.Place{Org: "acme", Installation: "connector", Instance: "a1"}

	bots, err := c.Bots(context.Background(), place)

	require.NoError(t, err)
	require.Len(t, bots, 2)
	assert.Equal(t, "decl-1", bots[0].ID)
	assert.Equal(t, "team-a", bots[0].Namespace)
	assert.Equal(t, "mira", bots[1].Name)
	assert.Equal(t, place, bots[1].Place)
}

func TestAvailability_ReadsAtOnceThenHoldsForTheNextVersion(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)
	bot := account.Bot{ID: "decl-1", Place: account.Place{Org: "acme"}}

	first, err := c.Availability(context.Background(), bot, nil)
	require.NoError(t, err)
	assert.Equal(t, account.StatusTrue, first.Status)
	assert.Equal(t, int64(1), first.Version)
	f.mu.Lock()
	assert.Equal(t, "/v1/orgs/acme/bots/decl-1/availability?", f.queries[len(f.queries)-1], "a read names no version and no wait")
	f.mu.Unlock()

	type result struct {
		a   account.Availability
		err error
	}
	done := make(chan result)
	go func() {
		a, err := c.Availability(context.Background(), bot, &first.Version)
		done <- result{a, err}
	}()
	select {
	case <-done:
		t.Fatal("the answer came before the version moved")
	case <-time.After(100 * time.Millisecond):
	}
	f.bump("False")
	got := <-done

	require.NoError(t, got.err)
	assert.Equal(t, account.StatusFalse, got.a.Status)
	assert.Equal(t, int64(2), got.a.Version)
	f.mu.Lock()
	assert.Contains(t, f.queries[len(f.queries)-1], "after=1")
	assert.Contains(t, f.queries[len(f.queries)-1], "wait=50")
	f.mu.Unlock()
}

func TestAvailability_ReadsAStatusItDoesNotKnowAsUnknown(t *testing.T) {
	f := newFake()
	f.status = "Degraded"
	c, _ := signedIn(t, f)

	got, err := c.Availability(context.Background(), account.Bot{ID: "decl-1", Place: account.Place{Org: "acme"}}, nil)

	require.NoError(t, err)
	assert.Equal(t, account.StatusUnknown, got.Status)
}

func TestAccount_AnswersARefusalWithItsKind(t *testing.T) {
	for status, kind := range map[int]errorx.Kind{
		http.StatusNotFound:        errorx.KindNotFound,
		http.StatusForbidden:       errorx.KindPermissionDenied,
		http.StatusTooManyRequests: errorx.KindResourceExhausted,
	} {
		f := newFake()
		c, _ := signedIn(t, f)
		f.refuse = status

		_, err := c.Availability(context.Background(), account.Bot{ID: "decl-1", Place: account.Place{Org: "acme"}}, nil)

		require.Error(t, err, status)
		assert.Equal(t, kind, errorx.KindOf(err), status)
		assert.Contains(t, err.Error(), "refused "+strconv.Itoa(status))
	}
}

func TestAccount_WithoutASessionTellsThePersonHowToSignIn(t *testing.T) {
	srv := httptest.NewServer(newFake())
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	c := account.New(session.New(account.App, srv.URL, path, srv.Client()))

	_, err = c.Places(context.Background())

	assert.Equal(t, errorx.KindUnauthenticated, errorx.KindOf(err))
	assert.Contains(t, err.Error(), account.App.SignIn)
	assert.False(t, c.SignedIn(context.Background()))
}

func TestSignIn_ShowsTheCodeAndKeepsTheDeviceCodeInTheCore(t *testing.T) {
	srv := httptest.NewServer(newFake())
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	c := account.New(session.New(account.App, srv.URL, path, srv.Client()))

	assert.Equal(t, errorx.KindFailedPrecondition, errorx.KindOf(c.FinishSignIn(context.Background())), "nothing to finish before one is started")

	shown, err := c.StartSignIn(context.Background())
	require.NoError(t, err)
	assert.Equal(t, srv.URL+"/device?code=ABCD-EFGH", shown.URL)
	assert.Equal(t, "ABCD-EFGH", shown.UserCode)
	page, err := json.Marshal(shown)
	require.NoError(t, err)
	assert.NotContains(t, string(page), "secret-device-code", "what the page receives carries no device code")

	require.NoError(t, c.FinishSignIn(context.Background()))
	assert.True(t, c.SignedIn(context.Background()))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	require.NoError(t, c.SignOut(context.Background()))
	assert.False(t, c.SignedIn(context.Background()))
}

func TestFromEnvironment_KeepsTheSessionUnderTheDesktopFolderOfTheConfigHome(t *testing.T) {
	env := map[string]string{"XDG_CONFIG_HOME": "/cfg", "GARAM_ENDPOINT": "http://127.0.0.1:9"}
	home := func() (string, error) { return "/home/ada", nil }

	_, err := account.FromEnvironment(func(k string) string { return env[k] }, home)
	require.NoError(t, err)
	path, err := account.SessionPath("/cfg")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("/cfg", "garam", "desktop", "credentials"), path)

	_, err = account.FromEnvironment(func(k string) string { return map[string]string{"GARAM_ENDPOINT": "http://example.com"}[k] }, home)
	assert.Equal(t, errorx.KindInvalidArgument, errorx.KindOf(err), "http to a host that is not loopback is refused")
}

func TestRename_KeepsWhatThePlatformKeptAndMeReadsItBack(t *testing.T) {
	c, _ := signedIn(t, newFake())

	got, err := c.Rename(t.Context(), "  Sam L.  ")

	require.NoError(t, err)
	assert.Equal(t, "Sam L.", got)
	me, err := c.Me(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "Sam L.", me.Name)
}

func TestRename_AnswersARefusalAndChangesNothing(t *testing.T) {
	for status, kind := range map[int]errorx.Kind{
		http.StatusBadRequest: errorx.KindInvalidArgument,
		http.StatusForbidden:  errorx.KindPermissionDenied,
	} {
		f := newFake()
		c, _ := signedIn(t, f)
		f.refuse = status

		got, err := c.Rename(t.Context(), "Sam L.")

		require.Error(t, err, status)
		assert.Equal(t, kind, errorx.KindOf(err), status)
		assert.Empty(t, got)
		assert.Empty(t, f.nickname)
	}
}

func TestNotifications_AreKeptWithTheAccountAndReadBack(t *testing.T) {
	c, _ := signedIn(t, newFake())

	before, err := c.Notifications(t.Context())
	require.NoError(t, err)
	_, err = c.SetNotification(t.Context(), account.KindChats, false)
	require.NoError(t, err)
	kept, err := c.SetNotification(t.Context(), account.KindFaults, false)
	require.NoError(t, err)
	after, err := c.Notifications(t.Context())
	require.NoError(t, err)

	assert.Equal(t, account.Notifications{Chats: true, Faults: true}, before, "every kind is on until chosen")
	assert.Equal(t, account.Notifications{Chats: false, Faults: false}, kept, "the second change keeps the first")
	assert.Equal(t, kept, after)
}

func TestNotifications_AnswerARefusalAndKeepNothing(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)
	f.refuse = http.StatusForbidden

	_, err := c.SetNotification(t.Context(), account.KindChats, false)

	require.Error(t, err)
	assert.Equal(t, errorx.KindPermissionDenied, errorx.KindOf(err))
	assert.Nil(t, f.notifications)
}

func TestSetNotification_RefusesAKindThatDoesNotExist(t *testing.T) {
	c, _ := signedIn(t, newFake())

	_, err := c.SetNotification(t.Context(), "weather", true)

	assert.Equal(t, errorx.KindInvalidArgument, errorx.KindOf(err))
}

func TestLanguage_IsKeptWithTheAccountAndReadBack(t *testing.T) {
	c, _ := signedIn(t, newFake())

	before, err := c.Language(t.Context())
	require.NoError(t, err)
	kept, err := c.SetLanguage(t.Context(), "ko")
	require.NoError(t, err)
	after, err := c.Language(t.Context())
	require.NoError(t, err)

	assert.Equal(t, account.Language("system"), before, "the system's until chosen")
	assert.Equal(t, account.Language("ko"), kept)
	assert.Equal(t, kept, after)
}

func TestLanguage_AnswersARefusalAndKeepsNothing(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)
	f.refuse = http.StatusBadRequest

	got, err := c.SetLanguage(t.Context(), "fr")

	require.Error(t, err)
	assert.Equal(t, errorx.KindInvalidArgument, errorx.KindOf(err))
	assert.Empty(t, got)
	assert.Empty(t, f.language)
}

func TestPolicies_AreTheOrganizationsPermissionRules(t *testing.T) {
	c, _ := signedIn(t, newFake())

	got, err := c.Policies(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []account.Policy{{ID: "p1", Name: "admins", Kind: "permit", Status: "active", Version: 3}}, got)
}

func TestCheckPermissions_AnswersEachDecisionInTheOrderAsked(t *testing.T) {
	c, _ := signedIn(t, newFake())
	checks := []account.Check{{Action: "iam:org.invite"}, {Action: "iam:group.delete", ResourceType: "group", Resource: "eng"}}

	got, err := c.CheckPermissions(t.Context(), "acme", checks)

	require.NoError(t, err)
	assert.Equal(t, []account.Decision{
		{Check: checks[0], Decision: "allow"},
		{Check: checks[1], Decision: "deny"},
	}, got)
}

func TestAdministrationReads_AnswerARefusalAndNeverARecord(t *testing.T) {
	for status, kind := range map[int]errorx.Kind{
		http.StatusForbidden: errorx.KindPermissionDenied,
		http.StatusNotFound:  errorx.KindNotFound,
	} {
		f := newFake()
		c, _ := signedIn(t, f)
		f.refuse = status

		policies, err := c.Policies(t.Context(), "acme")
		require.Error(t, err, status)
		assert.Equal(t, kind, errorx.KindOf(err), status)
		assert.Empty(t, policies)
		decisions, err := c.CheckPermissions(t.Context(), "acme", []account.Check{{Action: "iam:org.read"}})
		require.Error(t, err, status)
		assert.Empty(t, decisions)
		agents, err := c.BotRecords(t.Context(), "acme")
		require.Error(t, err, status)
		assert.Empty(t, agents)
		operators, err := c.Operators(t.Context(), "acme")
		require.Error(t, err, status)
		assert.Empty(t, operators)
	}
}

func TestBotRecords_WalkEveryPage(t *testing.T) {
	f := newFake()
	for i := range 101 {
		f.records = append(f.records, "a"+strconv.Itoa(1000+i))
	}
	c, _ := signedIn(t, f)

	got, err := c.BotRecords(t.Context(), "acme")

	require.NoError(t, err)
	require.Len(t, got, 101)
	got[0].Since = got[0].Since.UTC() // Parse answers Local where the offset matches, UTC elsewhere
	assert.Equal(t, account.BotRecord{ID: "a1000", Name: "bot a1000", Provisioning: "ready", Runtime: "connected", Since: time.Unix(0, 0).UTC()}, got[0])
}

func TestOperators_AreTheClustersWithWhetherTheyAreControlled(t *testing.T) {
	c, _ := signedIn(t, newFake())

	got, err := c.Operators(t.Context(), "acme")

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "k1", got[0].ID)
	assert.Equal(t, "main cluster", got[0].Description)
	assert.True(t, got[0].Controlled)
}

// fakePage is the slice of a list of n the request's page names, a
// hundred at a time as the platform answers, and the token of the page
// after it, nil at the end. The fake's token is the index the next page
// starts at; a client only sends back what it was answered.
func fakePage(r *http.Request, n int) (from, to int, next *string) {
	from, _ = strconv.Atoi(r.URL.Query().Get("pageToken"))
	to = min(from+100, n)
	if to < n {
		token := strconv.Itoa(to)
		next = &token
	}
	return from, to, next
}
