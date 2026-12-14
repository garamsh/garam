package main_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	garambot "github.com/garamsh/garam/bot/cmd/garam-bot"
	"github.com/garamsh/garam/bot/pkg/diskusage"
)

func TestDisk_PrintsTheRoomOnTheVolumeTheManagerReads(t *testing.T) {
	root := garambot.NewRootCommand()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"disk", t.TempDir()})

	require.NoError(t, root.Execute())

	usage, err := diskusage.Parse(out.Bytes())
	require.NoError(t, err, "the manager parses what it prints")
	assert.Positive(t, usage.SizeBytes)
}
