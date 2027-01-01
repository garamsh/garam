package kube_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess/kube"
)

// A Bot is read stopped from its two words, with a process or with none (interface 1 PAUSE-1).
func TestPause_ABotIsReadStoppedWhereItsStopIsNotBeforeItsStart(t *testing.T) {
	at := func(second int) *metav1.Time {
		return &metav1.Time{Time: time.Date(2027, 1, 1, 0, 0, second, 0, time.UTC)}
	}
	for name, tt := range map[string]struct {
		stop, start *metav1.Time
		want        bool
	}{
		"no word": {}, "a start alone": {start: at(1)}, "a stop alone": {stop: at(1), want: true},
		"a stop at the start": {stop: at(1), start: at(1), want: true}, "a later start": {stop: at(1), start: at(2)},
	} {
		t.Run(name, func(t *testing.T) {
			bot := hostedBot()
			bot.Spec.WorkspaceStop, bot.Spec.WorkspaceStart = tt.stop, tt.start
			hosts := hostsOf(t, bot)
			got, err := hosts.Hosts(t.Context(), team)
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, tt.want, got[0].Paused)
			assert.False(t, got[0].Exists)
			declared, exists, err := kube.Bots{Reader: hosts.Reader}.Bot(t.Context(), workspaceaccess.Bot{Namespace: team, Name: mira})
			require.NoError(t, err)
			require.True(t, exists)
			assert.Equal(t, tt.want, declared.Paused)
		})
	}
}
