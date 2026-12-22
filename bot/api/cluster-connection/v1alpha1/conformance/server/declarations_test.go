//go:build conformance

package server

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1/conformance/internal/wire"
)

// bot is a Bot interface 1's schema admits, naming its one secret by reference (DECL-8).
func bot(name string) map[string]any {
	return map[string]any{
		"apiVersion": "bot.garam.sh/v1alpha1", "kind": "Bot",
		"metadata": map[string]any{"namespace": "bots", "name": name},
		"spec": map[string]any{
			"persona": map[string]any{"role": "reviewer"}, "agent": map[string]any{"harness": "claude-code"},
			"permissions": map[string]any{"secrets": []any{"bot-tokens/token"}},
		},
	}
}

func fullSetWithoutCursor(t *testing.T) {
	record, bearer := target.Connect(t)
	other, _ := target.Connect(t)
	want := make([]string, 0, 3)
	for _, name := range []string{"a", "b", "c"} {
		want = append(want, "apply:"+target.MustDeclare(t, record.Cluster, "", bot(name)))
	}
	target.MustDeclare(t, other.Cluster, "", bot("theirs"))

	pages := target.FullSet(t, bearer)

	var got []string
	for _, page := range pages {
		assert.True(t, page.Full, "DECL-1: each page of the full set says full")
		got = append(got, page.Ops()...)
	}
	assert.ElementsMatch(t, want, got, "DECL-1: every live declaration of the record, and no other record's")
}

func changesInWriteOrder(t *testing.T) {
	record, bearer := target.Connect(t)
	a := target.MustDeclare(t, record.Cluster, "", bot("a"))
	cursor := lastCursor(target.FullSet(t, bearer))

	b := target.MustDeclare(t, record.Cluster, "", bot("b"))
	target.MustDeclare(t, record.Cluster, a, bot("a"))
	target.Fix(t, "tombstone", b)
	got := target.Poll(t, bearer, cursor, 0).Page(t)

	assert.False(t, got.Full)
	assert.Equal(t, []string{"apply:" + b, "apply:" + a, "delete:" + b}, got.Ops())
	if assert.Len(t, got.Changes, 3) {
		assert.EqualValues(t, 2, got.Changes[1].Generation, "a's second write is its next generation")
	}
}

func answersAtOnceWhenPending(t *testing.T) {
	record, bearer := target.Connect(t)
	cursor := lastCursor(target.FullSet(t, bearer))
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))
	start := time.Now()

	got := target.Poll(t, bearer, cursor, 50).Page(t)

	assert.Less(t, time.Since(start), 5*time.Second, "DECL-3: a pending change is answered at once")
	assert.Equal(t, []string{"apply:" + id}, got.Ops())
}

func wakesHeldPollOnWrite(t *testing.T) {
	record, bearer := target.Connect(t)
	cursor := lastCursor(target.FullSet(t, bearer))
	answered := make(chan wire.Answer, 1)
	go func() { answered <- target.Poll(t, bearer, cursor, 50) }()
	time.Sleep(time.Second)
	select {
	case got := <-answered:
		require.FailNow(t, "setup: the poll was answered before any change was written", string(got.Body))
	default:
	}

	id := target.MustDeclare(t, record.Cluster, "", bot("a"))
	written := time.Now()

	select {
	case got := <-answered:
		assert.Less(t, time.Since(written), 5*time.Second, "DECL-3: answered as soon as a change is written")
		assert.Equal(t, []string{"apply:" + id}, got.Page(t).Ops())
	case <-time.After(55 * time.Second):
		t.Fatal("DECL-3: the held poll was not answered when the change was written")
	}
}

func emptyAnswerKeepsCursor(t *testing.T) {
	record, bearer := target.Connect(t)
	target.MustDeclare(t, record.Cluster, "", bot("a"))
	cursor := lastCursor(target.FullSet(t, bearer))

	got := target.Poll(t, bearer, cursor, 0).Page(t)

	assert.Equal(t, cursor, got.Cursor, "DECL-4")
	assert.NotNil(t, got.Changes, "DECL-4: changes is present and empty")
	assert.Empty(t, got.Changes)
}

func tombstoneCarriesID(t *testing.T) {
	record, bearer := target.Connect(t)
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))
	cursor := lastCursor(target.FullSet(t, bearer))

	target.Fix(t, "tombstone", id)
	got := target.Poll(t, bearer, cursor, 0).Page(t)

	assert.Equal(t, []string{"delete:" + id}, got.Ops())
}

func expiredCursorIs410(t *testing.T) {
	record, bearer := target.Connect(t)
	id := target.MustDeclare(t, record.Cluster, "", bot("a"))
	cursor := lastCursor(target.FullSet(t, bearer))
	target.Fix(t, "tombstone", id)
	require.Equal(t, http.StatusOK, target.Poll(t, bearer, cursor, 0).Status, "control: live before the purge")

	target.Fix(t, "expire-cursors", record.Cluster)
	got := target.Poll(t, bearer, cursor, 0)

	assert.Equal(t, http.StatusGone, got.Status, string(got.Body))
	assert.Equal(t, "cursor_expired", got.ErrorCode(t))
	assert.Equal(t, http.StatusOK, target.Poll(t, bearer, "", 0).Status, "DECL-6: the full set is read instead")
}

func expiredCursorIs410WithNoTombstoneLeft(t *testing.T) {
	record, bearer := target.Connect(t)
	target.MustDeclare(t, record.Cluster, "", bot("a"))
	cursor := lastCursor(target.FullSet(t, bearer))

	target.Fix(t, "expire-cursors", record.Cluster)
	got := target.Poll(t, bearer, cursor, 0)

	assert.Equal(t, http.StatusGone, got.Status, "DECL-6: whether or not any tombstone remains: %s", got.Body)
	assert.Equal(t, "cursor_expired", got.ErrorCode(t))
}

// refusedDeclarations requires the fixture to refuse each object, none of which is then sent, and, as a
// control, a valid one to be stored and sent.
func refusedDeclarations(t *testing.T, cases map[string]map[string]any) {
	t.Helper()
	record, bearer := target.Connect(t)
	for name, object := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := target.Declare(t, record.Cluster, "", object)
			assert.Error(t, err, "the fixture refuses it")
		})
	}
	valid := target.MustDeclare(t, record.Cluster, "", bot("valid"))
	var sent []string
	for _, page := range target.FullSet(t, bearer) {
		sent = append(sent, page.Ops()...)
	}
	assert.Equal(t, []string{"apply:" + valid}, sent, "control: the valid object is stored and sent, and no refused one")
}

func withBot(change func(object, spec map[string]any)) map[string]any {
	object := bot("x")
	change(object, object["spec"].(map[string]any))
	return object
}

func refusesUndeclaredKind(t *testing.T) {
	refusedDeclarations(t, map[string]map[string]any{
		"Secret": withBot(func(o, _ map[string]any) {
			o["apiVersion"], o["kind"] = "v1", "Secret"
		}),
		"ConfigMap": withBot(func(o, _ map[string]any) {
			o["apiVersion"], o["kind"] = "v1", "ConfigMap"
		}),
		"Deployment": withBot(func(o, _ map[string]any) {
			o["apiVersion"], o["kind"] = "apps/v1", "Deployment"
		}),
		"a declared kind in another group": withBot(func(o, _ map[string]any) {
			o["apiVersion"] = "example.com/v1alpha1"
		}),
	})
}

func refusesSecretValue(t *testing.T) {
	secrets := func(refs ...any) map[string]any {
		return withBot(func(_, spec map[string]any) { spec["permissions"] = map[string]any{"secrets": refs} })
	}
	refusedDeclarations(t, map[string]map[string]any{
		"a bare secret value":            secrets("sk-live-0123456789abcdef"),
		"a value under a known name":     secrets(map[string]any{"value": "sk-live-0123456789abcdef"}),
		"a reference with no key":        secrets("bot-tokens"),
		"a key of dots":                  secrets("bot-tokens/.."),
		"a reference naming a namespace": secrets("other/bot-tokens/token"),
	})
}

func refusesImage(t *testing.T) {
	refusedDeclarations(t, map[string]map[string]any{
		"on the agent": withBot(func(_, spec map[string]any) {
			spec["agent"].(map[string]any)["image"] = "registry.example/bot:1"
		}),
		"on the spec": withBot(func(_, spec map[string]any) { spec["image"] = "registry.example/bot:1" }),
	})
}

func lastCursor(pages []wire.Page) string {
	return pages[len(pages)-1].Cursor
}

func carriesOrganizationsTrustPolicy(t *testing.T) {
	record, bearer := target.Connect(t)
	target.MustDeclare(t, record.Cluster, "", bot("a"))
	cursor := lastCursor(target.FullSet(t, bearer))
	assert.Nil(t, target.Poll(t, bearer, cursor, 0).Page(t).TrustPolicy,
		"DECL-17: no trustPolicy where the organization keeps none")

	target.SetTrustPolicy(t, record.Cluster, trustPolicy)

	for _, page := range target.FullSet(t, bearer) {
		assert.Equal(t, trustPolicy, page.TrustPolicy, "DECL-17: each page of the full set carries it")
	}
	assert.Equal(t, trustPolicy, target.Poll(t, bearer, cursor, 0).Page(t).TrustPolicy,
		"DECL-17: an answer with no change carries it")
	target.SetTrustPolicy(t, record.Cluster, nil)
	assert.Nil(t, target.Poll(t, bearer, cursor, 0).Page(t).TrustPolicy,
		"DECL-17: left out once the organization keeps none")
}

func carriesWritingRequestsTraceparent(t *testing.T) {
	const first = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	const second = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	record, bearer := target.Connect(t)
	id, err := target.DeclareTraced(t, record.Cluster, "", first, bot("a"))
	require.NoError(t, err)
	_, err = target.DeclareTraced(t, record.Cluster, "", "not-a-traceparent", bot("b"))
	require.Error(t, err, "DECL-18: a value that is no traceparent is not kept")

	full := target.FullSet(t, bearer)
	require.Len(t, full[0].Changes, 1)
	assert.Equal(t, first, full[0].Changes[0].Traceparent, "DECL-18: the full set carries the writing request's traceparent")

	cursor := lastCursor(full)
	_, err = target.DeclareTraced(t, record.Cluster, id, second, bot("a"))
	require.NoError(t, err)
	page := target.Poll(t, bearer, cursor, 0).Page(t)
	require.Len(t, page.Changes, 1)
	assert.Equal(t, second, page.Changes[0].Traceparent, "DECL-18: a later revision carries its own request's traceparent")

	target.MustDeclare(t, record.Cluster, id, bot("a"))
	untraced := target.Poll(t, bearer, page.Cursor, 0).Page(t)
	require.Len(t, untraced.Changes, 1)
	assert.Empty(t, untraced.Changes[0].Traceparent, "DECL-18: a revision written with none carries none")
}

// carriesResourceGRN requires each apply change to carry the GRN of its declared resource, the one the
// fixture says the server named it by, in the record's organization and of the declared kind, in the full
// set and in a later change (DECL-19).
func carriesResourceGRN(t *testing.T) {
	record, bearer := target.Connect(t)
	id, named := target.DeclareNamed(t, record.Cluster, "", bot("a"))
	org, _, ok := strings.Cut(strings.TrimPrefix(record.Cluster, "grn:"), "/")
	require.True(t, ok, "the record's GRN names its organization")
	require.Regexp(t, "^grn:"+regexp.QuoteMeta(org)+"/iam/bot/[^/]+$", named, "DECL-19: the fixture names the Bot by its GRN")

	full := target.FullSet(t, bearer)
	require.Len(t, full[0].Changes, 1)
	assert.Equal(t, named, full[0].Changes[0].GRN, "DECL-19: the full set carries the resource's GRN")

	cursor := lastCursor(full)
	again, renamed := target.DeclareNamed(t, record.Cluster, id, bot("a"))
	assert.Equal(t, named, renamed, "DECL-19: a next generation keeps the resource's GRN")
	page := target.Poll(t, bearer, cursor, 0).Page(t)
	require.Len(t, page.Changes, 1)
	assert.Equal(t, again, page.Changes[0].ID)
	assert.Equal(t, named, page.Changes[0].GRN, "DECL-19: a later change carries the same GRN")
}

// An answer carries what the server calls the organization and the record, the full set's and the
// changes' alike, and none where neither has a name (DECL-20).
func carriesPlaceNames(t *testing.T) {
	record, bearer := target.Connect(t)
	target.MustDeclare(t, record.Cluster, "", bot("a"))
	cursor := lastCursor(target.FullSet(t, bearer))

	target.SetPlace(t, record.Cluster, "Acme", "seoul")

	want := map[string]any{"organization": "Acme", "cluster": "seoul"}
	for _, page := range target.FullSet(t, bearer) {
		assert.Equal(t, want, page.Place, "DECL-20: the full set carries it")
	}
	assert.Equal(t, want, target.Poll(t, bearer, cursor, 0).Page(t).Place, "DECL-20: a later answer carries it")

	named := target.FullSet(t, bearer)[0].Changes[0].GRN
	target.NameBot(t, record.Cluster, "Acme", "seoul", named, "Mira")
	assert.Equal(t, map[string]any{"organization": "Acme", "cluster": "seoul", "bots": map[string]any{named: "Mira"}},
		target.Poll(t, bearer, cursor, 0).Page(t).Place, "DECL-20: a Bot's name, by its GRN")
	target.SetPlace(t, record.Cluster, "", "")
	assert.Nil(t, target.Poll(t, bearer, cursor, 0).Page(t).Place, "DECL-20: left out where neither has a name")
}
