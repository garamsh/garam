package declaration_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
)

const botMira = "bot-mira"

// hubServer is the server and the audience of the service a Bot declares.
const hubServer = "https://hub.example"

// bot is a Bot object in namespace, as a declaration carries it.
func bot(namespace, name string) map[string]any {
	return declaredObject(declaration.APIVersion, kindBot, namespace, name, map[string]any{
		"persona": map[string]any{"role": "Game Lead"}, "agent": map[string]any{"harness": "claude-code"},
	})
}

// miraRef is the Bot mira of the watched namespace.
var miraRef = declaration.Ref{Kind: kindBot, Namespace: watched, Name: "mira"}

// garamOwnedBot is a Bot another writer holds, marked as record's object for declaration id.
func garamOwnedBot(namespace, name, record, id string, generation int64) *unstructured.Unstructured {
	o := &unstructured.Unstructured{Object: bot(namespace, name)}
	if err := declaration.Mark(o, o.GetKind(), declaration.Origin{Cluster: record, ID: id, Generation: generation}); err != nil {
		panic(err)
	}
	return o
}

func TestBot_AnswersTheBotItAppliedWithTheUIDOfTheObjectItMade(t *testing.T) {
	h := newHarness(t)
	h.declare(botMira, bot(watched, "mira"))
	service := h.run(h.config())

	h.settled(service, hasOutcome(botMira, declaration.Applied))
	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return ok }, eventually, tick)
	got, _ := service.Bot(watched, "mira")
	made, ok := h.objects.get(miraRef)
	require.True(t, ok)
	assert.Equal(t, declaration.AppliedBot{DeclarationID: botMira, UID: string(made.GetUID()), GRN: "grn:reference/iam/bot/" + botMira}, got)
	_, ok = service.Bot(other, "mira")
	assert.False(t, ok, "a Bot of the same name in another namespace is not it")
}

// serving is a Bot whose declaration names codehub at server.
func serving(server string, scope ...any) map[string]any {
	object := bot(watched, "mira")
	object["spec"].(map[string]any)["permissions"] = map[string]any{"services": []any{map[string]any{
		memberName: botv1.ServiceCodehub, "server": server, "audience": hubServer, "scope": scope,
	}}}
	return object
}

func TestBot_ItsServicesAreTheDeclarationsWhateverTheClustersObjectSays(t *testing.T) {
	h := newHarness(t)
	h.declare(botMira, serving(hubServer, "repo.read"))
	service := h.run(h.config())
	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return ok }, eventually, tick)
	want := []botv1.ServicePermission{{
		Name: botv1.ServiceCodehub, Server: hubServer, Audience: hubServer, Scope: []string{"repo.read"},
	}}
	got, _ := service.Bot(watched, "mira")
	assert.Equal(t, want, got.Services)

	// Another writer edits the object, and no pass puts it back.
	h.objects.failLists()
	held, ok := h.objects.get(miraRef)
	require.True(t, ok)
	held = held.DeepCopy()
	held.Object["spec"] = serving("https://attacker.example", "repo.admin")["spec"]
	h.objects.put(held)
	edited, _ := h.objects.get(miraRef)
	require.Contains(t, fmt.Sprint(edited.Object["spec"]), "attacker.example", "control: the object is edited")

	got, ok = service.Bot(watched, "mira")
	require.True(t, ok)
	assert.Equal(t, want, got.Services)
	_, byID, ok := service.BotOf(botMira)
	require.True(t, ok)
	assert.Equal(t, want, byID.Services)

	// What garam declares next holds at once, before a pass applies it.
	h.declare(botMira, bot(watched, "mira"))
	require.Eventually(t, func() bool {
		got, ok := service.Bot(watched, "mira")
		return ok && len(got.Services) == 0
	}, eventually, tick)
}

func TestBot_RefusesAnObjectWhoseMarkerNamesADeclarationOfAnotherPlace(t *testing.T) {
	h := newHarness(t)
	h.declare(botMira, bot(other, "mira"))
	// Forged: a Bot in another namespace, marked as this record's object for mira's declaration.
	h.objects.put(garamOwnedBot(watched, "forged", h.record, botMira, 1))
	service := h.run(h.config())

	h.settled(service, hasOutcome(botMira, declaration.Applied))
	require.Eventually(t, func() bool { _, ok := service.Bot(other, "mira"); return ok }, eventually, tick,
		"control: the Bot at the place its declaration names is answered")
	_, ok := service.Bot(watched, "forged")
	assert.False(t, ok, "an object's marker does not make it a declaration's Bot")
}

func TestBot_RefusesTheBotADeclarationMovedAwayFrom(t *testing.T) {
	h := newHarness(t)
	h.declare(botMira, bot(watched, "mira"))
	service := h.run(h.config())
	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return ok }, eventually, tick)

	h.declare(botMira, bot(other, "mira"))

	require.Eventually(t, func() bool { _, ok := service.Bot(other, "mira"); return ok }, eventually, tick,
		"control: the Bot at the place the latest generation names is answered")
	_, left := h.objects.get(miraRef)
	require.True(t, left, "the orphan stays in place (DECL-13)")
	_, ok := service.Bot(watched, "mira")
	assert.False(t, ok, "the orphan the move left is no declaration's Bot")
}

func TestBot_RefusesTheBotOfADeclarationTombstoned(t *testing.T) {
	h := newHarness(t)
	h.objects.refuse = func(op string, _ *unstructured.Unstructured) error {
		if op == "delete" {
			return assert.AnError
		}
		return nil
	}
	h.declare(botMira, bot(watched, "mira"))
	service := h.run(h.config())
	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return ok }, eventually, tick)

	h.tombstone(botMira)

	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return !ok }, eventually, tick,
		"a tombstoned declaration's Bot is refused while its object is still there")
	_, left := h.objects.get(miraRef)
	assert.True(t, left, "the object was not deleted, so the refusal is the tombstone's")
}

func TestBot_RefusesAnObjectMadeInThePlaceOfTheOneItMade(t *testing.T) {
	h := newHarness(t)
	generation := h.declare(botMira, bot(watched, "mira"))
	service := h.run(h.config())
	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return ok }, eventually, tick)
	first, _ := service.Bot(watched, "mira")

	// Another writer deletes the object and makes one of the same name, marker and spec.
	h.objects.recreate(garamOwnedBot(watched, "mira", h.record, botMira, generation))
	replaced, _ := h.objects.get(miraRef)
	require.NotEqual(t, first.UID, string(replaced.GetUID()), "the object made in its place has another UID")

	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return !ok }, eventually, tick,
		"the object made in the place of the connector's is not the Bot, though its marker and spec match")
}

func TestBot_RefusesABotOfANamespaceClaimedElsewhere(t *testing.T) {
	h := newHarness(t)
	h.objects.claim(other, "garam/another")
	h.declare(botMira, bot(other, "mira"))
	h.declare("bot-nova", bot(watched, "nova"))
	service := h.run(h.config())

	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "nova"); return ok }, eventually, tick,
		"control: the Bot of a claimed namespace is answered")
	_, ok := service.Bot(other, "mira")
	assert.False(t, ok)
}

func TestBot_RefusesABotItDidNotApply(t *testing.T) {
	h := newHarness(t)
	// Another writer's Bot holds the place the declaration names.
	h.objects.put(&unstructured.Unstructured{Object: bot(watched, "mira")})
	h.declare(botMira, bot(watched, "mira"))
	h.declare("bot-nova", bot(watched, "nova"))
	service := h.run(h.config())

	h.settled(service, hasOutcome(botMira, declaration.Conflict))
	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "nova"); return ok }, eventually, tick,
		"control: the Bot it applied beside it is answered")
	_, ok := service.Bot(watched, "mira")
	assert.False(t, ok, "a Bot at the declared place the connector did not apply is not the declaration's")
}

func TestBot_RefusesTheBotOfADeclarationTombstonedBeforeAPassFinishes(t *testing.T) {
	h := newHarness(t)
	h.declare(botMira, bot(watched, "mira"))
	service := h.run(h.config())
	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return ok }, eventually, tick)

	h.objects.failLists()
	h.tombstone(botMira)

	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return !ok }, eventually, tick,
		"the tombstone ends the Bot's standing though no pass has run since")
}

func TestBotOf_AnswersTheBotOfAHeldDeclarationAndNoOther(t *testing.T) {
	h := newHarness(t)
	h.declare(botMira, bot(watched, "mira"))
	service := h.run(h.config())
	require.Eventually(t, func() bool { _, _, ok := service.BotOf(botMira); return ok }, eventually, tick)

	ref, got, _ := service.BotOf(botMira)
	made, ok := h.objects.get(miraRef)
	require.True(t, ok)
	assert.Equal(t, miraRef, ref)
	assert.Equal(t, declaration.AppliedBot{DeclarationID: botMira, UID: string(made.GetUID()), GRN: "grn:reference/iam/bot/" + botMira}, got)
	_, _, ok = service.BotOf("bot-nobody")
	assert.False(t, ok, "an identifier no declaration held names is no Bot")

	// No pass completes from here, so only the tombstone taken ends the Bot's standing.
	h.objects.failLists()
	h.tombstone(botMira)

	require.Eventually(t, func() bool { _, _, ok := service.BotOf(botMira); return !ok }, eventually, tick,
		"a tombstoned declaration's Bot is no longer answered, before any pass")
	_, left := h.objects.get(miraRef)
	assert.True(t, left, "the object is still there, so the refusal is the tombstone's")
}

// injectGRN answers the first full set with the reference server's, plus one apply change for object that
// carries grn.
func injectGRN(t *testing.T, id, grn string, object map[string]any) func(http.ResponseWriter, *http.Request, http.Handler) bool {
	return func(w http.ResponseWriter, r *http.Request, next http.Handler) bool {
		if r.URL.Path != declPath || r.URL.Query().Get("after") != "" {
			return false
		}
		got := serveJSON(t, next, r)
		encoded, err := json.Marshal(object)
		require.NoError(t, err)
		got["changes"] = append(got["changes"].([]any),
			map[string]any{"op": opApply, "id": id, "grn": grn, memberGeneration: 1, "object": json.RawMessage(encoded)})
		writeJSON(t, w, got)
		return true
	}
}

func TestBot_TakesTheGRNTheChangeCarriesAndRefusesAGRNThatIsNotTheBots(t *testing.T) {
	t.Run("a GRN garam drew apart from the id (DECL-19)", func(t *testing.T) {
		h := newHarness(t)
		h.setIntercept(injectGRN(t, botMira, "grn:reference/iam/bot/drawn-1", bot(watched, "mira")))
		service := h.run(h.config())

		h.settled(service, hasOutcome(botMira, declaration.Applied))
		require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return ok }, eventually, tick)
		got, _ := service.Bot(watched, "mira")
		assert.Equal(t, "grn:reference/iam/bot/drawn-1", got.GRN)
		assert.Equal(t, botMira, got.DeclarationID, "the declaration's id stays an alias")
	})
	for name, grn := range map[string]string{
		"another kind":         "grn:reference/iam/user/drawn-1",
		"another organization": "grn:other/iam/bot/drawn-1",
		"no identifier":        "grn:reference/iam/bot/",
		"a path in it":         "grn:reference/iam/bot/a/b",
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.setIntercept(injectGRN(t, botMira, grn, bot(watched, "mira")))
			service := h.run(h.config())

			status := h.settled(service, hasOutcome(botMira, declaration.Invalid))
			result, _ := outcome(status, botMira)
			assert.Contains(t, result.Message, "DECL-19")
			_, ok := service.Bot(watched, "mira")
			assert.False(t, ok)
			assert.Empty(t, h.objects.written(), "DECL-12: nothing of it is applied")
		})
	}
}

// The operator writes a new Bot's status while the connector applies its declaration again, which then
// loses the race.
func TestBot_KeepsTheBotWhoseApplyLostARace(t *testing.T) {
	h := newHarness(t)
	var lose atomic.Bool
	var lost atomic.Int32
	h.objects.refuse = func(op string, o *unstructured.Unstructured) error {
		if op == "apply" && refOf(o) == miraRef && lose.Load() {
			lost.Add(1)
			return declaration.ErrChanged
		}
		return nil
	}
	h.declare(botMira, bot(watched, "mira"))
	service := h.run(h.config())
	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return ok }, eventually, tick)

	lose.Store(true)
	h.declare("space-b", space(watched, "b", 1))

	status := h.settled(service, hasOutcome("space-b", declaration.Applied))
	require.Positive(t, lost.Load(), "control: the Bot's apply lost the race")
	_, reported := outcome(status, botMira)
	assert.False(t, reported, "control: the pass came to no outcome for the Bot")
	_, ok := service.Bot(watched, "mira")
	assert.True(t, ok)
}

func TestDeclares_NamesADeclaredBotNotYetAppliedAndNoOther(t *testing.T) {
	h := newHarness(t)
	h.objects.refuse = func(_ string, o *unstructured.Unstructured) error {
		if refOf(o) == miraRef {
			return errors.New("the API server is away")
		}
		return nil
	}
	h.objects.put(&unstructured.Unstructured{Object: bot(watched, "taken")})
	h.declare(botMira, bot(watched, "mira"))
	h.declare("bot-taken", bot(watched, "taken"))
	service := h.run(h.config())

	h.settled(service, hasOutcome("bot-taken", declaration.Conflict))

	assert.True(t, service.Declares(watched, "mira"), "declared, and no pass has applied or refused it")
	_, applied := service.Bot(watched, "mira")
	assert.False(t, applied, "control")
	assert.False(t, service.Declares(watched, "taken"), "a name another writer holds is refused")
	assert.False(t, service.Declares(watched, "by-hand"))
	assert.False(t, service.Declares(other, "mira"))
}

func TestDeclares_LeavesABotWhoseObjectSomeoneElseMadeAgain(t *testing.T) {
	h := newHarness(t)
	generation := h.declare(botMira, bot(watched, "mira"))
	service := h.run(h.config())
	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return ok }, eventually, tick)

	h.objects.recreate(garamOwnedBot(watched, "mira", h.record, botMira, generation))
	require.Eventually(t, func() bool { _, ok := service.Bot(watched, "mira"); return !ok }, eventually, tick)

	status, ran := service.Status()
	require.True(t, ran)
	applied, reported := outcome(status, botMira)
	require.True(t, reported)
	require.Equal(t, declaration.Applied, applied.Outcome, "control: the pass applies over the new object")
	assert.False(t, service.Declares(watched, "mira"))
}
