package sandboxworkspace

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

const pluginRef = "ghcr.io/garamsh/plugins/node@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// annotationsOf reads the Sandbox's annotations as the API server holds them.
func annotationsOf(t *testing.T, f *fakeCluster, name v1alpha1.Name) map[string]string {
	t.Helper()
	sandbox, err := f.dynamic.Resource(sandboxes).Namespace(testNamespace).Get(context.Background(), string(name), metav1.GetOptions{})
	require.NoError(t, err)

	return sandbox.GetAnnotations()
}

func TestSetPlugins_WritesTheWholeListToTheSandbox(t *testing.T) {
	p, f := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)

	plugins := []Plugin{
		{Name: "node", Ref: pluginRef, Options: map[string]string{"version": "lts"}, Enabled: true},
		{Name: "go", Ref: pluginRef, Enabled: false},
	}
	require.NoError(t, p.SetPlugins(ctx, "ws", plugins))

	var written []map[string]any
	require.NoError(t, json.Unmarshal([]byte(annotationsOf(t, f, "ws")[annotationPlugins]), &written))
	require.Len(t, written, 2)
	assert.Equal(t, "node", written[0]["name"])
	assert.Equal(t, pluginRef, written[0]["ref"])
	assert.Equal(t, map[string]any{"version": "lts"}, written[0]["options"])
	assert.Equal(t, true, written[0]["enabled"])
	assert.Equal(t, false, written[1]["enabled"], "an entry that is off stays in the list, as mvmd reads it")

	// The workspace's spec record is kept beside it.
	assert.NotEmpty(t, annotationsOf(t, f, "ws")[annotationSpec])
}

func TestSetPlugins_AnEmptyListIsWrittenSoTheTemplatesTurnOff(t *testing.T) {
	p, f := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)

	require.NoError(t, p.SetPlugins(ctx, "ws", nil))
	assert.Equal(t, "[]", annotationsOf(t, f, "ws")[annotationPlugins])
}

func TestSetPlugins_ASameListIsNotWrittenAgain(t *testing.T) {
	p, f := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)
	plugins := []Plugin{{Name: "node", Ref: pluginRef, Enabled: true}}
	require.NoError(t, p.SetPlugins(ctx, "ws", plugins))
	before := len(f.dynamic.Actions())

	require.NoError(t, p.SetPlugins(ctx, "ws", plugins))
	for _, action := range f.dynamic.Actions()[before:] {
		assert.NotEqual(t, "patch", action.GetVerb(), "the same list wrote the Sandbox again")
	}
}

func TestPlugins_ReadsTheNodeAgentsStates(t *testing.T) {
	p, _ := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)
	require.NoError(t, p.mergePatch(ctx, "ws", map[string]any{"metadata": map[string]any{"annotations": map[string]any{
		annotationPluginsStatus:   `[{"name":"node","digest":"sha256:01","state":"RestartRequired","reason":"NestedVirtualization","message":"needs a restart","since":"2026-12-17T10:00:00Z"}]`,
		annotationRestartObserved: "2026-12-17T09:00:00Z",
	}}}))

	read, err := p.Plugins(ctx, "ws")
	require.NoError(t, err)
	require.Len(t, read.States, 1)
	assert.Equal(t, "RestartRequired", read.States[0].State)
	assert.Equal(t, "NestedVirtualization", read.States[0].Reason)
	assert.Equal(t, 2026, read.States[0].Since.Year())
	assert.Equal(t, "2026-12-17T09:00:00Z", read.RestartObserved)
	assert.False(t, read.Known, "no list was written")
}

func TestPlugins_AStateItCannotReadIsNoState(t *testing.T) {
	p, _ := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)
	require.NoError(t, p.mergePatch(ctx, "ws", map[string]any{"metadata": map[string]any{"annotations": map[string]any{
		annotationPluginsStatus: `{"not":"a list"}`,
	}}}))

	read, err := p.Plugins(ctx, "ws")
	require.NoError(t, err)
	assert.Empty(t, read.States)
}

func TestRequestRestart_WritesEachValueOnceAndNothingElseRestarts(t *testing.T) {
	p, f := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)

	// Setting plugins, even one that needs a restart, asks for none.
	require.NoError(t, p.SetPlugins(ctx, "ws", []Plugin{{Name: "android", Ref: pluginRef, Enabled: true}}))
	_, asked := annotationsOf(t, f, "ws")[annotationRestartRequested]
	assert.False(t, asked, "a plugin list asked for a restart")

	require.NoError(t, p.RequestRestart(ctx, "ws", "2026-12-17T10:00:00Z"))
	assert.Equal(t, "2026-12-17T10:00:00Z", annotationsOf(t, f, "ws")[annotationRestartRequested])
	before := len(f.dynamic.Actions())
	require.NoError(t, p.RequestRestart(ctx, "ws", "2026-12-17T10:00:00Z"))
	for _, action := range f.dynamic.Actions()[before:] {
		assert.NotEqual(t, "patch", action.GetVerb(), "the same word was written again")
	}

	require.ErrorIs(t, p.RequestRestart(ctx, "ws", ""), v1alpha1.ErrInvalid)
	require.ErrorIs(t, p.RequestRestart(ctx, "gone", "2026-12-17T10:00:00Z"), v1alpha1.ErrNotFound)
}

func TestSetPlugins_WritesOverAListItCannotRead(t *testing.T) {
	p, f := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)
	require.NoError(t, p.mergePatch(ctx, "ws", map[string]any{"metadata": map[string]any{"annotations": map[string]any{
		annotationPlugins: `{"broken":`,
	}}}))

	_, err = p.Plugins(ctx, "ws")
	require.Error(t, err, "a reader is told the list is damaged")
	require.NoError(t, p.SetPlugins(ctx, "ws", []Plugin{{Name: "node", Ref: pluginRef, Enabled: true}}))

	read, err := p.Plugins(ctx, "ws")
	require.NoError(t, err)
	require.Len(t, read.Wanted, 1)
	assert.Equal(t, "node", read.Wanted[0].Name)
	assert.NotEmpty(t, annotationsOf(t, f, "ws")[annotationPlugins])
}

func TestAdoptRestart_TakesTheWordAsServedOnlyWhereTheSandboxHoldsNone(t *testing.T) {
	p, f := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)

	require.NoError(t, p.AdoptRestart(ctx, "ws", "2026-12-17T10:00:00Z"))
	got := annotationsOf(t, f, "ws")
	assert.Equal(t, "2026-12-17T10:00:00Z", got[annotationRestartRequested])
	assert.Equal(t, "2026-12-17T10:00:00Z", got[annotationRestartObserved])

	require.NoError(t, p.AdoptRestart(ctx, "ws", "2026-12-18T10:00:00Z"))
	assert.Equal(t, "2026-12-17T10:00:00Z", annotationsOf(t, f, "ws")[annotationRestartRequested], "a word held is not replaced")
	require.ErrorIs(t, p.AdoptRestart(ctx, "ws", ""), v1alpha1.ErrInvalid)
}
