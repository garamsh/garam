package account_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/errorx"
)

// personalHost answers the personal bots routes and keeps what it was
// asked, as garam keeps the person's bots.
type personalHost struct {
	seen []string
	off  bool
}

func (h *personalHost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.seen = append(h.seen, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/api"))
	w.Header().Set("Content-Type", "application/json")
	bot := map[string]any{"grn": "grn:root/iam/bot/b1", "name": "ada", "createdAt": time.Unix(0, 0).UTC()}
	if h.off {
		bot["switchedOffAt"] = time.Unix(1, 0).UTC()
	}
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/me/bots"):
		_ = json.NewEncoder(w).Encode(map[string]any{"bots": []any{bot}})
	case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/switch-off"):
		h.off = true
		bot["switchedOffAt"] = time.Unix(1, 0).UTC()
		_ = json.NewEncoder(w).Encode(bot)
	case r.Method == http.MethodDelete && strings.HasSuffix(r.URL.Path, "/switch-off"):
		h.off = false
		delete(bot, "switchedOffAt")
		_ = json.NewEncoder(w).Encode(bot)
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// unstamped is bots without when each was registered.
func unstamped(bots []account.PersonalBot) []account.PersonalBot {
	for i := range bots {
		bots[i].Registered = time.Time{}
	}
	return bots
}

// personalAPI is a fake garam whose personal bots routes are host's.
func personalAPI(t *testing.T, host http.Handler) (account.RegisteredBots, *httptest.Server) {
	t.Helper()
	garam := newFake()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/me/bots") {
			host.ServeHTTP(w, r)
			return
		}
		garam.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	getenv, _ := sessionEnvironment(t, srv.URL)
	client := fromEnvironment(t, getenv, newRing(true))
	return account.RegisteredBots{Client: client}, srv
}

func TestPersonalBots_AreReadSwitchedAndDeletedByTheIDOfTheirGRN(t *testing.T) {
	host := &personalHost{}
	bots, srv := personalAPI(t, host)

	_, err := bots.PersonalBots(t.Context())
	assert.True(t, errorx.IsKind(err, errorx.KindUnauthenticated), "signed out: nothing is asked of garam")
	assert.Empty(t, host.seen)

	signIn(t, bots.Client, srv)
	listed, err := bots.PersonalBots(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []account.PersonalBot{{Name: "ada", GRN: "grn:root/iam/bot/b1"}}, unstamped(listed))

	off, err := bots.SwitchPersonalBot(t.Context(), "grn:root/iam/bot/b1", false)
	require.NoError(t, err)
	assert.True(t, off.Off)
	on, err := bots.SwitchPersonalBot(t.Context(), "grn:root/iam/bot/b1", true)
	require.NoError(t, err)
	assert.False(t, on.Off)

	require.NoError(t, bots.DeletePersonalBot(t.Context(), "grn:root/iam/bot/b1"))
	assert.Equal(t, []string{
		"GET /v1/me/bots",
		"PUT /v1/me/bots/b1/switch-off",
		"DELETE /v1/me/bots/b1/switch-off",
		"DELETE /v1/me/bots/b1",
	}, host.seen)
}

func TestPersonalBots_RefuseAGRNThatIsNoPersonalBots(t *testing.T) {
	host := &personalHost{}
	bots, srv := personalAPI(t, host)
	signIn(t, bots.Client, srv)

	for _, grn := range []string{"grn:acme/iam/bot/b1", "grn:root/iam/bot/", "grn:root/iam/bot/b1/x", "b1"} {
		err := bots.DeletePersonalBot(t.Context(), grn)
		assert.True(t, errorx.IsKind(err, errorx.KindInvalidArgument), grn)
	}
	assert.Empty(t, host.seen, "nothing reached garam")
}

// recordHost is garam's records of the person's bots, as
// declarePersonalBot and deletePersonalBot say it keeps them. before
// makes it a garam that reads no PC.
type recordHost struct {
	bots   []map[string]any
	before bool
	serial int
	// declared counts the declarations and stuck deletes nothing.
	declared int
	stuck    bool
	// shown is the display name each declaration carried, nil for one
	// that carried none.
	shown []*string
	looks []map[string]string
	ais   []map[string]string
}

func (h *recordHost) add(name, pc string) string {
	h.serial++
	grn := fmt.Sprintf("grn:root/iam/bot/b%d", h.serial)
	bot := map[string]any{"grn": grn, "name": name, "createdAt": time.Unix(int64(h.serial), 0).UTC()}
	if pc != "" {
		bot["pc"] = pc
	}
	h.bots = append(h.bots, bot)
	return grn
}

func (h *recordHost) grns() []string {
	grns := []string{}
	for _, b := range h.bots {
		grns = append(grns, b["grn"].(string))
	}
	return grns
}

func (h *recordHost) declare(name, pc string) (map[string]any, int) {
	h.declared++
	if h.before {
		h.add(name, "")
		return h.bots[len(h.bots)-1], http.StatusCreated
	}
	for _, want := range []any{pc, nil} {
		for _, b := range h.bots {
			if b["name"] == name && b["pc"] == want {
				b["pc"] = pc
				return b, http.StatusOK
			}
		}
	}
	h.add(name, pc)
	return h.bots[len(h.bots)-1], http.StatusCreated
}

func (h *recordHost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(map[string]any{"bots": h.bots})
	case http.MethodPost:
		var said struct {
			Name, PC    string
			DisplayName *string
			Look        map[string]string
			AI          map[string]string
		}
		_ = json.NewDecoder(r.Body).Decode(&said)
		h.shown = append(h.shown, said.DisplayName)
		h.looks = append(h.looks, said.Look)
		h.ais = append(h.ais, said.AI)
		bot, status := h.declare(said.Name, said.PC)
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(bot)
	case http.MethodDelete:
		slug := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		i := slices.IndexFunc(h.bots, func(b map[string]any) bool { return b["grn"] == "grn:root/iam/bot/"+slug })
		if h.stuck {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if pc := h.bots[i]["pc"]; pc != nil && pc != r.URL.Query().Get("pc") {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"code":"bot.other_pc","message":"the bot is of another PC"}`))
			return
		}
		h.bots = slices.Delete(h.bots, i, i+1)
		w.WriteHeader(http.StatusNoContent)
	}
}

const (
	thisPC  = "this-0123456789abcdef"
	otherPC = "other-0123456789abcdef"
)

func recordsOf(t *testing.T, host *recordHost) account.RegisteredBots {
	t.Helper()
	bots, srv := personalAPI(t, host)
	signIn(t, bots.Client, srv)
	bots.PC = thisPC
	return bots
}

func TestPersonalBots_AreThoseOfThisPCAndOnesThatNameNone(t *testing.T) {
	host := &recordHost{}
	others := host.add("pat", otherPC)
	host.add("pat", "")
	own := host.add("pat", thisPC)
	free := host.add("kim", "")
	host.add("lee", otherPC)
	bots := recordsOf(t, host)

	listed, err := bots.PersonalBots(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []account.PersonalBot{
		{Name: "pat", GRN: own, PC: thisPC}, {Name: "kim", GRN: free},
	}, unstamped(listed), "one that names no PC is not this PC's where it has its own of the name")

	require.NoError(t, bots.DeletePersonalBot(t.Context(), own))
	assert.Error(t, bots.DeletePersonalBot(t.Context(), others), "another PC's is refused")
	assert.Contains(t, host.grns(), others)
}

func TestDeclarePersonalBot_CarriesTheTypedNameAsGaramTakesIt(t *testing.T) {
	long := strings.Repeat("가", 99) + " 나"
	for typed, want := range map[string]string{
		"검토 봇":                   "검토 봇",
		"  Sam's reviewer ":      "Sam's reviewer",
		"a\tb\nc":                "a b c",
		"a\x00b\u202ec\u200f":    "abc",
		long:                     strings.Repeat("가", 99),
		strings.Repeat("a", 101): strings.Repeat("a", 100),
		" \u2066 \x7f ":          "",
		"":                       "",
	} {
		host := &recordHost{}
		_, err := recordsOf(t, host).DeclarePersonalBot(t.Context(), "bot", account.Shown{Typed: typed})

		require.NoError(t, err)
		require.Len(t, host.shown, 1)
		if want == "" {
			assert.Nil(t, host.shown[0], "%q", typed)
			continue
		}
		require.NotNil(t, host.shown[0], "%q", typed)
		assert.Equal(t, want, *host.shown[0], "%q", typed)
	}
}

func TestDeclarePersonalBot_CarriesTheLookAndReadsItBack(t *testing.T) {
	host := &recordHost{}
	bots := recordsOf(t, host)

	_, err := bots.DeclarePersonalBot(t.Context(), "bot", account.Shown{Look: account.Look{Color: "rose", Tool: "pencil"}})
	require.NoError(t, err)
	_, err = bots.DeclarePersonalBot(t.Context(), "bot", account.Shown{})
	require.NoError(t, err)
	assert.Equal(t, []map[string]string{{"color": "rose", "tool": "pencil"}, nil}, host.looks, "a part it does not have is not sent")

	host.bots[0]["look"] = map[string]any{"color": "teal", "head": "cap"}
	held, err := bots.PersonalBots(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)
	assert.Equal(t, account.Look{Color: "teal", Head: "cap"}, held[0].Look)
}

func TestDeclarePersonalBot_CarriesWhatTheBotRunsOnAndReadsItBack(t *testing.T) {
	host := &recordHost{}
	bots := recordsOf(t, host)

	_, err := bots.DeclarePersonalBot(t.Context(), "bot", account.Shown{AI: account.PersonalAI{Engine: "claude-code"}})
	require.NoError(t, err)
	_, err = bots.DeclarePersonalBot(t.Context(), "bot", account.Shown{})
	require.NoError(t, err)
	assert.Equal(t, []map[string]string{{"engine": "claude-code"}, nil}, host.ais, "a model that is not set is not sent")

	host.bots[0]["ai"] = map[string]any{"engine": "claude-code", "model": "claude-opus-5-5"}
	held, err := bots.PersonalBots(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)
	assert.Equal(t, account.PersonalAI{Engine: "claude-code", Model: "claude-opus-5-5"}, held[0].AI)
}

func TestDeclarePersonalBot_IsOneRecordForThisPCAndTakesOneThatNamesNone(t *testing.T) {
	host := &recordHost{}
	others, free := host.add("pat", otherPC), host.add("kim", "")
	bots := recordsOf(t, host)

	first, err := bots.DeclarePersonalBot(t.Context(), "pat", account.Shown{})
	require.NoError(t, err)
	assert.NotEqual(t, others, first, "a bot of the name on another PC is another bot")
	again, err := bots.DeclarePersonalBot(t.Context(), "pat", account.Shown{})
	require.NoError(t, err)
	assert.Equal(t, first, again)
	taken, err := bots.DeclarePersonalBot(t.Context(), "kim", account.Shown{})
	require.NoError(t, err)
	assert.Equal(t, free, taken)
	assert.Equal(t, []string{others, free, first}, host.grns())
}

func TestDeclarePersonalBot_LeavesNoSecondRecordAtAGaramThatReadsNoPC(t *testing.T) {
	host := &recordHost{before: true}
	bots := recordsOf(t, host)

	first, err := bots.DeclarePersonalBot(t.Context(), "pat", account.Shown{})
	require.NoError(t, err)
	again, err := bots.DeclarePersonalBot(t.Context(), "pat", account.Shown{})
	require.NoError(t, err)

	assert.Equal(t, first, again)
	assert.Equal(t, []string{first}, host.grns())
}

func TestDeclarePersonalBot_KeepsTheOldestAtAGaramThatReadsNoPCThoughTheSecondIsNotDeleted(t *testing.T) {
	host := &recordHost{before: true, stuck: true}
	old, kim := host.add("pat", ""), host.add("kim", "")
	bots := recordsOf(t, host)
	assert.False(t, bots.ReadsNoPC(), "not known before an answer")

	_, err := bots.DeclarePersonalBot(t.Context(), "pat", account.Shown{})
	require.Error(t, err, "the second record is still there")
	assert.True(t, bots.ReadsNoPC())
	for range 3 {
		got, err := bots.DeclarePersonalBot(t.Context(), "pat", account.Shown{})
		require.NoError(t, err)
		assert.Equal(t, old, got)
	}
	got, err := bots.DeclarePersonalBot(t.Context(), "kim", account.Shown{})
	require.NoError(t, err)
	assert.Equal(t, kim, got)

	assert.Equal(t, 1, host.declared, "what it holds is declared no second time")
	listed, err := bots.PersonalBots(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []account.PersonalBot{{Name: "pat", GRN: old}, {Name: "kim", GRN: kim}}, unstamped(listed), "the bot keeps the GRN its grants are of")
	records, err := bots.PersonalBotRecords(t.Context())
	require.NoError(t, err)
	assert.Len(t, records, 3, "a deletion reaches the second one too")
}

func TestDeclarePersonalBot_AnswersNoRecordOfAnotherPCWhereOneAnswerNamesNone(t *testing.T) {
	host := &recordHost{before: true}
	others := host.add("pat", otherPC)
	bots := recordsOf(t, host)

	got, err := bots.DeclarePersonalBot(t.Context(), "pat", account.Shown{})
	require.NoError(t, err)

	assert.NotEqual(t, others, got, "what is switched by this GRN is not another PC's bot")
	assert.Equal(t, []string{others, got}, host.grns())
}

func TestReadsNoPC_EndsWithTheFirstRecordThatNamesAPC(t *testing.T) {
	host := &recordHost{before: true}
	free := host.add("pat", "")
	bots := recordsOf(t, host)
	_, err := bots.DeclarePersonalBot(t.Context(), "pat", account.Shown{})
	require.NoError(t, err)
	require.True(t, bots.ReadsNoPC())

	host.before = false
	host.add("far", otherPC)
	_, err = bots.PersonalBots(t.Context())
	require.NoError(t, err)
	assert.False(t, bots.ReadsNoPC())
	got, err := bots.DeclarePersonalBot(t.Context(), "pat", account.Shown{})
	require.NoError(t, err)
	assert.Equal(t, free, got)
	assert.Equal(t, thisPC, host.bots[0]["pc"], "the record takes this PC")
}

// otherPCs keeps the records of several PCs. lost has a deletion end
// with no answer.
type otherPCs struct {
	records []map[string]any
	deleted []string
	lost    bool
}

func (h *otherPCs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode(map[string]any{"bots": h.records})
		return
	}
	h.deleted = append(h.deleted, strings.TrimPrefix(r.URL.Path, "/api/v1/me/bots/")+" pc="+r.URL.Query().Get("pc"))
	if h.lost {
		panic(http.ErrAbortHandler)
	}
	w.WriteHeader(http.StatusNoContent)
}

func recordOn(id, pc, status string) map[string]any {
	record := map[string]any{
		"grn": "grn:root/iam/bot/" + id, "name": id, "createdAt": time.Unix(0, 0).UTC(), "pcName": pc + "'s",
	}
	if pc != "" {
		record["pc"] = pc
	}
	if status != "" {
		record["status"] = status
	}
	return record
}

func ofOtherPCs(t *testing.T) (account.RegisteredBots, *otherPCs) {
	t.Helper()
	host := &otherPCs{records: []map[string]any{
		recordOn("here", "this-pc", "online"), recordOn("unplaced", "", ""),
		recordOn("far", "old-pc", "working"), recordOn("gone", "old-pc", "offline"),
	}}
	bots, srv := personalAPI(t, host)
	bots.PC = "this-pc"
	signIn(t, bots.Client, srv)
	return bots, host
}

func TestOtherPCBots_AreTheRecordsThatNameAnotherPC(t *testing.T) {
	bots, _ := ofOtherPCs(t)

	listed, err := bots.OtherPCBots(t.Context())

	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, "far", listed[0].Name)
	assert.Equal(t, "old-pc's", listed[0].PCName)
	assert.True(t, listed[0].On)
	assert.False(t, listed[1].On)
}

func TestDeleteOtherPCBot_NamesTheRecordsPCAndRefusesThisPCs(t *testing.T) {
	bots, host := ofOtherPCs(t)

	for _, id := range []string{"here", "unplaced"} {
		err := bots.DeleteOtherPCBot(t.Context(), "grn:root/iam/bot/"+id)
		assert.True(t, errorx.IsKind(err, errorx.KindFailedPrecondition), id)
	}
	assert.Empty(t, host.deleted)

	require.NoError(t, bots.DeleteOtherPCBot(t.Context(), "grn:root/iam/bot/gone"))
	require.NoError(t, bots.DeleteOtherPCBot(t.Context(), "grn:root/iam/bot/never"))
	assert.Equal(t, []string{"gone pc=old-pc"}, host.deleted)
}

func TestDeleteOtherPCBot_WithNoAnswerSaysItIsUnknown(t *testing.T) {
	bots, host := ofOtherPCs(t)
	host.lost = true

	err := bots.DeleteOtherPCBot(t.Context(), "grn:root/iam/bot/gone")

	assert.ErrorIs(t, err, account.ErrDeletionUnknown)
}
