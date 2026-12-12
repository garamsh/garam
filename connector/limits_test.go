package connector_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector"
)

const limitsFile = `{
  "workspaceProvider": "mvmd",
  "defaultPlan": "free",
  "plans": {
    "free": {"concurrentBots": 1, "cpu": "1", "memory": "2Gi", "disk": "10Gi"},
    "team": {"concurrentBots": 10, "cpu": "2", "memory": "4Gi", "disk": "20Gi"}
  },
  "organizations": {"grn:acme": "team"}
}`

func TestParseLimits_AnswersEachOrganizationsPlan(t *testing.T) {
	limits, err := connector.ParseLimits(strings.NewReader(limitsFile))

	require.NoError(t, err)
	assert.Equal(t, "mvmd", limits.WorkspaceProvider)
	assert.EqualValues(t, 10, limits.PlanOf("grn:acme").ConcurrentBots)
	assert.EqualValues(t, 1, limits.PlanOf("grn:other").ConcurrentBots)
	memory := limits.PlanOf("grn:acme").Memory
	assert.Equal(t, "4Gi", memory.String())
}

func TestParseLimits_Refuses(t *testing.T) {
	for name, content := range map[string]string{
		"not json":          `[`,
		"unknown member":    strings.Replace(limitsFile, `"defaultPlan"`, `"extra": 1, "defaultPlan"`, 1),
		"no provider":       strings.Replace(limitsFile, `"workspaceProvider": "mvmd",`, "", 1),
		"undefined plan":    strings.Replace(limitsFile, `"defaultPlan": "free"`, `"defaultPlan": "gold"`, 1),
		"organization plan": strings.Replace(limitsFile, `"grn:acme": "team"`, `"grn:acme": "gold"`, 1),
		"no bot":            strings.Replace(limitsFile, `"concurrentBots": 1`, `"concurrentBots": 0`, 1),
		"no memory":         strings.Replace(limitsFile, `"memory": "2Gi"`, `"memory": "0"`, 1),
		"two documents":     limitsFile + limitsFile,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := connector.ParseLimits(strings.NewReader(content))

			assert.Error(t, err)
		})
	}
}

func TestParseLimits_KeysAnOrganizationInEitherFormAndRefusesTwoKeysOfOne(t *testing.T) {
	for _, key := range []string{"grn:acme", "grn:root/iam/org/acme"} {
		limits, err := connector.ParseLimits(strings.NewReader(
			strings.Replace(limitsFile, `"grn:acme"`, `"`+key+`"`, 1)))
		require.NoError(t, err, key)
		for _, org := range []string{"grn:acme", "grn:root/iam/org/acme"} {
			assert.EqualValues(t, 10, limits.PlanOf(org).ConcurrentBots, key+" read as "+org)
		}
		assert.EqualValues(t, 1, limits.PlanOf("grn:other").ConcurrentBots)
	}

	_, err := connector.ParseLimits(strings.NewReader(strings.Replace(limitsFile,
		`"grn:acme": "team"`, `"grn:acme": "team", "grn:root/iam/org/acme": "free"`, 1)))
	assert.ErrorContains(t, err, "more than one key")
	_, err = connector.ParseLimits(strings.NewReader(strings.Replace(limitsFile,
		`"grn:acme"`, `"acme"`, 1)))
	assert.ErrorContains(t, err, "names no organization")
}

func TestParseLimits_APersonHoldsThePersonalPlanFromTheSameTable(t *testing.T) {
	const file = `{
  "workspaceProvider": "mvmd",
  "defaultPlan": "free",
  "plans": {
    "free": {"concurrentBots": 1, "cpu": "1", "memory": "2Gi", "disk": "10Gi"},
    "team": {"concurrentBots": 10, "cpu": "2", "memory": "4Gi", "disk": "20Gi"}
  },
  "personalPlan": "free",
  "people": {"grn:root/iam/user/ada": "team"}
}`
	limits, err := connector.ParseLimits(strings.NewReader(file))

	require.NoError(t, err)
	assert.EqualValues(t, 10, limits.PlanOf("grn:root/iam/user/ada").ConcurrentBots)
	assert.EqualValues(t, 1, limits.PlanOf("grn:root/iam/user/bob").ConcurrentBots)
	assert.EqualValues(t, 1, limits.PlanOf("grn:acme").ConcurrentBots,
		"a person's entry never reaches an organization")
}

func TestParseLimits_APersonWithNoSettingHoldsTheDefaultPlan(t *testing.T) {
	limits, err := connector.ParseLimits(strings.NewReader(limitsFile))

	require.NoError(t, err)
	assert.EqualValues(t, 1, limits.PlanOf("grn:root/iam/user/ada").ConcurrentBots)
}

func TestParseLimits_RefusesAPersonalSettingThatNamesNoPlanOrNoPerson(t *testing.T) {
	for name, edit := range map[string]string{
		"an undefined personal plan": `"personalPlan": "gold"`,
		"an undefined person plan":   `"people": {"grn:root/iam/user/ada": "gold"}`,
		"an organization as person":  `"people": {"grn:acme": "team"}`,
	} {
		file := strings.Replace(limitsFile, `"organizations"`, edit+`, "organizations"`, 1)
		_, err := connector.ParseLimits(strings.NewReader(file))
		assert.Error(t, err, name)
	}
}
