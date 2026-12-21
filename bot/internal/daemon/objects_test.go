package daemon_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

func TestTheGenerationMovesWithTheSpec(t *testing.T) {
	svc := newFixture(t).start(t)
	assert.Equal(t, int64(1), objectOf(t, putBot(t, svc, "mira", "", "Game Lead")).Metadata.Generation)
	assert.Equal(t, int64(1), objectOf(t, putBot(t, svc, "mira", "", "Game Lead")).Metadata.Generation,
		"a PUT of the same spec keeps the generation (DMN-1)")
	assert.Equal(t, int64(2), objectOf(t, putBot(t, svc, "mira", "", "Art Director")).Metadata.Generation,
		"a PUT of another spec moves it (DMN-1)")
}

func TestABotsAvailableIsWrittenForItsGeneration(t *testing.T) {
	svc := newFixture(t).start(t)
	putBot(t, svc, "mira", "", "Game Lead")
	object := objectOf(t, putBot(t, svc, "mira", "", "Art Director"))
	require.Len(t, object.Status.Conditions, 1)
	available := object.Status.Conditions[0]
	assert.Equal(t, "Available", available.Type)
	assert.Equal(t, "False", available.Status, "no host child runs the Bot yet")
	assert.Equal(t, int64(2), available.ObservedGeneration, "the condition is written for the spec it read (STA-1)")
	assert.Equal(t, int64(2), object.Status.ObservedGeneration, "STA-1")

	stopped, err := svc.SetStopped("mira", true)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.ReasonStopped, objectOf(t, stopped).Status.Conditions[0].Reason, "STOP-3")
	started, err := svc.SetStopped("mira", false)
	require.NoError(t, err)
	assert.NotEqual(t, v1alpha1.ReasonStopped, objectOf(t, started).Status.Conditions[0].Reason, "STOP-4")
}

func TestABotsScreenTargetsAreHeldAndReturnedAndAnUnknownKindIsRefused(t *testing.T) {
	svc := newFixture(t).start(t)
	declare := func(targets string) ([]byte, error) {
		_, _, err := svc.PutObject(v1alpha1.KindBot, "mira", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"mira"},`+
			`"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"},"screenTargets":`+targets+`}}`), daemon.Precondition{})
		if err != nil {
			return nil, err
		}
		e, err := svc.Object(v1alpha1.KindBot, "mira")
		return e.Object, err
	}

	held, err := declare(`[{"kind":"browser","hosts":[{"host":"news.example"}],"enabled":true},{"kind":"desktop","placement":"virtual","enabled":false}]`)
	require.NoError(t, err)
	var read struct {
		Spec struct {
			ScreenTargets []struct {
				Kind      string
				Placement string
				Hosts     []struct{ Host string }
				Enabled   bool
			}
		}
	}
	require.NoError(t, json.Unmarshal(held, &read))
	require.Len(t, read.Spec.ScreenTargets, 2, "the daemon returns the field it was given")
	assert.Equal(t, "news.example", read.Spec.ScreenTargets[0].Hosts[0].Host)
	assert.Equal(t, "virtual", read.Spec.ScreenTargets[1].Placement)

	_, err = declare(`[{"kind":"watch","enabled":true}]`)
	require.Error(t, err, "SCREEN-1: a kind the release does not name is refused")
	_, err = declare(`[{"kind":"browser","hosts":[{"host":"*"}],"enabled":true}]`)
	require.Error(t, err, "SCREEN-1: no bare star host")
}
