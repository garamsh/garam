package v1alpha1_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

func capability(name string, version int) connection.Capability {
	return connection.Capability{Name: name, Version: version}
}

func TestParseCapabilities_ReadsTheEntriesOfTheFormAndLeavesOutTheRest(t *testing.T) {
	for name, test := range map[string]struct {
		announcement string
		want         []connection.Capability
	}{
		"none":                       {"", nil},
		"only blanks":                {" , ,", nil},
		"one":                        {"node-api/v1", []connection.Capability{capability("node-api", 1)}},
		"space around an entry":      {" node-api/v1 , grow-disk/v1 ", []connection.Capability{capability("node-api", 1), capability("grow-disk", 1)}},
		"several versions":           {"snapshot/v1,snapshot/v2", []connection.Capability{capability("snapshot", 1), capability("snapshot", 2)}},
		"an entry twice":             {"egress/v1,egress/v1", []connection.Capability{capability("egress", 1)}},
		"a name garam does not know": {"time-travel/v3", []connection.Capability{capability("time-travel", 3)}},
		"upper case":                 {"Node-Api/v1", nil},
		"no v":                       {"node-api/1", nil},
		"no version":                 {"node-api", nil},
		"version 0":                  {"node-api/v0", nil},
		"a leading zero":             {"node-api/v01", nil},
		"a sign":                     {"node-api/v+1", nil},
		"a name led by a digit":      {"1node/v1", nil},
		"a name ending in -":         {"node-/v1", nil},
		"a doubled -":                {"node--api/v1", nil},
		"a bad entry between":        {"node-api/v1,???,egress/v1", []connection.Capability{capability("node-api", 1), capability("egress", 1)}},
	} {
		assert.Equal(t, test.want, connection.ParseCapabilities(test.announcement), name)
	}
}

func TestEnabled_TurnsOnWhatGaramKnowsAtTheHighestVersionItKnows(t *testing.T) {
	announced := connection.ParseCapabilities(
		"node-api/v1,multi-container/v1,grow-disk/v2,snapshot/v1,snapshot/v2,time-travel/v1,egress/v1,egress/v7")
	assert.Equal(t, map[string]int{"node-api": 1, "multi-container": 1, "snapshot": 1, "egress": 1}, connection.Enabled(announced),
		"grow-disk at a version garam does not know and time-travel are not turned on")
	assert.Empty(t, connection.Enabled(nil), "no announcement is the basic functions alone")
}

func TestCheckCapabilities_RefusesAnEntryThatDoesNotCheckAndMoreThanTheBound(t *testing.T) {
	for name, entries := range map[string][]string{
		"a bad entry":    {"node-api/v1", "node-api"},
		"an entry twice": {"egress/v1", "egress/v1"},
		"upper case":     {"Egress/v1"},
		"empty":          {""},
	} {
		assert.ErrorIs(t, connection.CheckCapabilities(entries), connection.ErrCapabilities, name)
	}
	over := make([]string, connection.MaxCapabilitiesPerReport+1)
	for i := range over {
		over[i] = fmt.Sprintf("name-%c%c/v1", 'a'+i/26, 'a'+i%26)
	}
	assert.ErrorIs(t, connection.CheckCapabilities(over), connection.ErrCapabilities)
	assert.NoError(t, connection.CheckCapabilities(over[:connection.MaxCapabilitiesPerReport]))
	assert.NoError(t, connection.CheckCapabilities(nil))
	assert.NoError(t, connection.CheckCapabilities([]string{"node-api/v1", "snapshot/v2", "time-travel/v1"}), "an unknown name is ignored, not refused")
}

func TestCapabilityEntries_WritesWhatParseCapabilitiesReads(t *testing.T) {
	entries := []string{"node-api/v1", "snapshot/v2"}
	read := connection.ParseCapabilities("node-api/v1,snapshot/v2")
	assert.Equal(t, entries, connection.CapabilityEntries(read))
	assert.Empty(t, connection.CapabilityEntries(nil))
}
