package capgate_test

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/operator/internal/capgate"
)

// egressV1 is the announcement of the egress policies the gate knows.
const egressV1 = "egress/v1"

func gateOf(entries []string, read bool) (*capgate.Gate, *bytes.Buffer) {
	var out bytes.Buffer
	return capgate.New(func() ([]string, bool) { return entries, read }, slog.New(slog.NewTextHandler(&out, nil))), &out
}

func TestOn_IsOnWhereTheAnnouncementIsNotRead(t *testing.T) {
	gate, out := gateOf(nil, false)

	assert.True(t, gate.On("node-api"))
	assert.True(t, gate.On("plugins"))
	assert.Empty(t, out.String(), "nothing is known to be missing")
}

func TestOn_IsOnForEachCapabilityAnnouncedAtAVersionGaramKnows(t *testing.T) {
	gate, out := gateOf([]string{"node-api/v1", "plugins/v1", "plugins/v2", egressV1}, true)

	assert.True(t, gate.On("node-api"))
	assert.True(t, gate.On("plugins"))
	assert.True(t, gate.On("egress"))
	assert.Empty(t, out.String())
}

func TestOn_IsOffForACapabilityNotAnnouncedAndSaysWhyOnce(t *testing.T) {
	gate, out := gateOf([]string{"node-api/v1", "egress/v9"}, true)

	assert.True(t, gate.On("node-api"))
	assert.False(t, gate.On("plugins"), "not announced")
	assert.False(t, gate.On("plugins"))
	assert.False(t, gate.On("egress"), "announced at a version garam does not know")

	assert.Equal(t, 1, bytes.Count(out.Bytes(), []byte("capability=plugins")), out.String())
	assert.Contains(t, out.String(), "capability=egress")
	assert.Contains(t, out.String(), "node-api/v1,egress/v9")
}

func TestOn_IsOffForEveryCapabilityWhereTheClassAnnouncesNone(t *testing.T) {
	gate, out := gateOf([]string{}, true)

	assert.False(t, gate.On("node-api"))
	assert.Contains(t, out.String(), "announces no capability")
}

func TestOn_LogsWhenACapabilityComesBack(t *testing.T) {
	entries := []string{}
	var out bytes.Buffer
	gate := capgate.New(func() ([]string, bool) { return entries, true }, slog.New(slog.NewTextHandler(&out, nil)))
	assert.False(t, gate.On("plugins"))

	entries = []string{"plugins/v1"}

	assert.True(t, gate.On("plugins"))
	assert.Contains(t, out.String(), "a capability is on")
}

func TestAnnounced_TellsAnAnnouncementNotReadFromOneWithoutTheCapabilityAndLogsOnce(t *testing.T) {
	unread, out := gateOf(nil, false)
	announced, read := unread.Announced("internet-egress")
	assert.False(t, announced, "what is not known to be announced is not turned on")
	assert.False(t, read)
	assert.Empty(t, out.String())

	without, out := gateOf([]string{egressV1}, true)
	for range 2 {
		announced, read = without.Announced("internet-egress")
		assert.False(t, announced)
		assert.True(t, read)
	}
	assert.Equal(t, 1, bytes.Count(out.Bytes(), []byte("capability=internet-egress")), out.String())

	with, _ := gateOf([]string{egressV1, "internet-egress/v1"}, true)
	announced, read = with.Announced("internet-egress")
	assert.True(t, announced)
	assert.True(t, read)
}
