package boundary_test

import "testing"

// What leaves the PC for its owner's other devices is made in package
// remote. It reaches no package that holds a login, a key of a bot's or
// a way to garam or to the daemon, itself or through another
// (ADR-0447, "What keeps a login on its PC").
func TestRemote_ReachesNoLogin(t *testing.T) {
	read(t, "remote")
	got := deps(t, internal+"/remote")
	for _, f := range []string{
		internal + "/secret", internal + "/secretservice", internal + "/claudesettings", internal + "/egress",
		internal + "/tokenbroker", internal + "/connectors", place, account, bot, wails,
		"github.com/garamsh/garam/lib/session", "os/exec",
	} {
		if d, found := has(got, f); found {
			t.Errorf("remote depends on %s, which it must not (ADR-0447)", d)
		}
	}
}
