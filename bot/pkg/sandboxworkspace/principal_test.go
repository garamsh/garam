package sandboxworkspace

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

const testPrincipal = "grn:acme/iam/bot/b-1"

func TestSetPrincipal_WritesThePrincipalOnTheSandboxBesideItsSpec(t *testing.T) {
	p, f := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)

	require.NoError(t, p.SetPrincipal(ctx, "ws", testPrincipal))
	annotations := annotationsOf(t, f, "ws")
	assert.Equal(t, testPrincipal, annotations["sandbox.garam.sh/principal"], "mvmd's annotation, as mvmd names it")
	assert.NotEmpty(t, annotations[annotationSpec])
}

func TestSetPrincipal_TheSamePrincipalIsNotWrittenAgain(t *testing.T) {
	p, f := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)
	require.NoError(t, p.SetPrincipal(ctx, "ws", testPrincipal))
	before := len(f.dynamic.Actions())

	require.NoError(t, p.SetPrincipal(ctx, "ws", testPrincipal))
	for _, action := range f.dynamic.Actions()[before:] {
		assert.NotEqual(t, "patch", action.GetVerb(), "the same principal wrote the Sandbox again")
	}
}

func TestSetPrincipal_AnEmptyPrincipalRemovesTheAnnotation(t *testing.T) {
	p, f := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)
	require.NoError(t, p.SetPrincipal(ctx, "ws", testPrincipal))

	require.NoError(t, p.SetPrincipal(ctx, "ws", ""))
	_, held := annotationsOf(t, f, "ws")[annotationPrincipal]
	assert.False(t, held, "a Sandbox with no principal gets no broker secret")
}

func TestSetPrincipal_AWorkspaceItDoesNotHoldIsNotFound(t *testing.T) {
	p, _ := newTestProvider(t)
	err := p.SetPrincipal(context.Background(), "ws", testPrincipal)
	assert.ErrorIs(t, err, v1alpha1.ErrNotFound)
}
