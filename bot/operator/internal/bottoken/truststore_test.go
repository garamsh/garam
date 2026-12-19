package bottoken_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/bottoken"
)

func TestTrustStores_PublishesTheBundleToEachStore(t *testing.T) {
	first, second := &trust{}, &trust{}
	stores := bottoken.TrustStores{first, second}

	require.NoError(t, stores.Publish(t.Context(), []byte("one")))
	require.NoError(t, stores.Publish(t.Context(), []byte("two")))

	want := [][]byte{[]byte("one"), []byte("two")}
	assert.Equal(t, want, first.published())
	assert.Equal(t, want, second.published(), "every store follows the bundle as it changes")
}

func TestTrustStores_AnswersTheFirstRefusalAndPublishesNoFurther(t *testing.T) {
	first, second := &trust{}, &trust{}
	first.fail(1)
	stores := bottoken.TrustStores{first, second}

	require.Error(t, stores.Publish(t.Context(), []byte("one")))
	assert.Empty(t, second.published(), "a store after a refusing one is not published to")

	require.NoError(t, stores.Publish(t.Context(), []byte("one")), "the publish made again reaches every store")
	assert.Equal(t, [][]byte{[]byte("one")}, second.published())
}
