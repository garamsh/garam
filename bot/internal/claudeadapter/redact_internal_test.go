package claudeadapter

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The end of what the harness printed goes into a task's reason: it holds no part of the proxy's word, where
// the cut falls among it too.
func TestTail_HoldsNoPartOfTheProxysWord(t *testing.T) {
	const word = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	t.Setenv("HTTPS_PROXY", "http://garam:"+word+"@127.0.0.1:40000")
	t.Setenv("GARAM_BOT_PROXY_ASKS", "1")
	var printed tail

	_, _ = printed.Write([]byte(strings.Repeat("x", 100) + word + strings.Repeat("y", tailSize-10)))

	assert.NotContains(t, printed.String(), word[len(word)-10:])
	assert.Len(t, printed.String(), tailSize)
}
