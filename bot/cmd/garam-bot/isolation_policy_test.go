package main_test

import (
	"encoding/xml"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Turning off asks for an administrator's password each time, of the active session at the PC alone,
// and turning on asks that session nothing (garam ADR-0451 decisions 3 and 4). No message holds the
// command, whose words the caller chooses.
func TestPolicy_AsksAsTheSwitchSays(t *testing.T) {
	policy, err := os.ReadFile("../../packaging/sh.garam.bot.admit.policy")
	require.NoError(t, err)
	var read struct {
		Actions []struct {
			ID       string   `xml:"id,attr"`
			Messages []string `xml:"message"`
			Defaults struct {
				Any      string `xml:"allow_any"`
				Inactive string `xml:"allow_inactive"`
				Active   string `xml:"allow_active"`
			} `xml:"defaults"`
		} `xml:"action"`
	}
	require.NoError(t, xml.Unmarshal(policy, &read))

	asks := map[string][3]string{}
	for _, action := range read.Actions {
		asks[action.ID] = [3]string{action.Defaults.Any, action.Defaults.Inactive, action.Defaults.Active}
		for _, message := range action.Messages {
			assert.NotContains(t, message, "$(", action.ID)
		}
	}

	assert.Equal(t, [3]string{"no", "no", "auth_admin"}, asks["sh.garam.bot.isolation-off"])
	assert.Equal(t, [3]string{"auth_admin", "auth_admin", "yes"}, asks["sh.garam.bot.isolation-on"])
}
