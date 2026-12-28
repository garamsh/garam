package harnessproxy

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRedact_StarsOutTheRunsOwnWordAndKeepsTheLength(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://garam:aword@127.0.0.1:40000")
	header := base64.StdEncoding.EncodeToString([]byte("garam:aword"))
	said := "connect http://garam:aword@127.0.0.1:40000 with Basic " + header

	t.Setenv("GARAM_BOT_PROXY_ASKS", "")
	assert.Equal(t, said, Redact(said), "control: no word of the run's own")
	t.Setenv("GARAM_BOT_PROXY_ASKS", "1")
	got := Redact(said)

	assert.NotContains(t, got, "aword")
	assert.NotContains(t, got, header)
	assert.Len(t, got, len(said))
}
