package account

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNoSuchChat_IsTheServersOwnAnswerAndNotAServerWithoutTheRoute(t *testing.T) {
	assert.True(t, noSuchChat(http.StatusNotFound, []byte(`{"title":"Not Found","status":404,"detail":"no such chat"}`)))
	assert.False(t, noSuchChat(http.StatusNotFound, []byte("404 page not found\n")))
	assert.False(t, noSuchChat(http.StatusInternalServerError, []byte(`{"detail":"no"}`)))
}
