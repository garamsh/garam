package diskusage_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/pkg/diskusage"
)

func TestMeasure_ReadsTheVolumeOfAPathAndParseReadsItBack(t *testing.T) {
	usage, err := diskusage.Measure(t.TempDir())
	require.NoError(t, err)
	assert.Positive(t, usage.SizeBytes)
	assert.LessOrEqual(t, usage.AvailableBytes, usage.SizeBytes)

	out, err := json.Marshal(usage)
	require.NoError(t, err)
	back, err := diskusage.Parse(out)
	require.NoError(t, err)
	assert.Equal(t, usage, back)
}

func TestParse_RefusesWhatNamesNoVolume(t *testing.T) {
	_, err := diskusage.Parse([]byte(`{"availableBytes":0}`))
	assert.Error(t, err)
	_, err = diskusage.Parse([]byte(`not json`))
	assert.Error(t, err)
}

func TestUsage_IsFullWhenNoRoomIsLeft(t *testing.T) {
	assert.True(t, diskusage.Usage{SizeBytes: 10, AvailableBytes: 0}.Full())
	assert.False(t, diskusage.Usage{SizeBytes: 10, AvailableBytes: 1}.Full())
}
