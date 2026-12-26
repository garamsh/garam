package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/handover"
)

// changing is an app whose parts write down what is done to them, in
// order.
type changing struct {
	did     []string
	views   []app.HandedView
	closing *app.ClosingService
	// comeUp says for each start whether that app shows itself.
	comeUp []bool
	// refuses is why the launcher turns nothing on.
	refuses error
}

type follower struct {
	c     *changing
	shows bool
}

func (f follower) Shown(time.Duration) error {
	f.c.did = append(f.c.did, "waits")
	if !f.c.closing.Hold() {
		f.c.did = append(f.c.did, "lets the window go")
	}
	if !f.shows {
		return handover.ErrNotShown
	}
	return nil
}

func (follower) Launched([]string) {}

func (follower) Begun() <-chan struct{} { return nil }

func (c *changing) service() *app.ChangeService {
	note := func(what string) func() { return func() { c.did = append(c.did, what) } }
	run := &closingRun{}
	c.closing = app.NewClosingService(func(bool) { c.did = append(c.did, "asks the page") }, func() {}, app.WithRun(run))
	c.closing.Watch()
	return app.NewChangeService(app.Change{
		TurnOn: func(_ context.Context, version string) error {
			c.did = append(c.did, "turns on "+version)
			return c.refuses
		},
		Settle: func(context.Context) { c.did = append(c.did, "settles") },
		HandOver: func(context.Context, time.Duration) error {
			c.did = append(c.did, "hands over")
			return errors.New("no daemon")
		},
		TakeBack: note("takes back"),
		Window:   func() app.WindowView { return app.WindowView{X: 1, Y: 2, Width: 1000, Height: 700} },
		LetGo:    func() { c.did = append(c.did, "lets go", (*run)[len(*run)-1]) },
		Start: func(view handover.View, undoes string) (app.Follower, error) {
			var v app.HandedView
			if err := json.Unmarshal(view, &v); err != nil {
				return nil, err
			}
			c.views = append(c.views, v)
			c.did = append(c.did, "starts, undoing "+undoes)
			shows := c.comeUp[0]
			c.comeUp = c.comeUp[1:]
			return follower{c, shows}, nil
		},
		Forward: func(func([]string)) { c.did = append(c.did, "forwards") },
		Quit:    note("quits"),
	}, c.closing, nil)
}

func TestChangeService_APressEndsThisAppOnlyOnceTheNextIsShown(t *testing.T) {
	c := &changing{comeUp: []bool{true}}
	s := c.service()
	require.NoError(t, s.Prepare(t.Context(), "1.2.0"), "a daemon that is away holds no update")
	require.NoError(t, s.Change("1.2.0", `{"typed":"half a wo"}`))

	assert.Equal(t, []string{"turns on 1.2.0", "settles", "hands over", "lets go", "ends", "starts, undoing ", "forwards", "waits", "quits"}, c.did)
	assert.Equal(t, []app.HandedView{{Page: `{"typed":"half a wo"}`, Version: "1.2.0", Window: app.WindowView{X: 1, Y: 2, Width: 1000, Height: 700}}}, c.views)
	assert.False(t, c.closing.Hold())
	require.NoError(t, s.Change("1.2.0", ""))
	assert.Len(t, c.views, 1, "a second press changes nothing")
}

func TestChangeService_AVersionThatDoesNotShowItselfIsUndoneOnTheSameView(t *testing.T) {
	c := &changing{comeUp: []bool{false, true}}
	require.NoError(t, c.service().Change("1.2.0", "x"))

	assert.Equal(t, []string{"lets go", "ends", "starts, undoing ", "forwards", "waits",
		"starts, undoing 1.2.0", "forwards", "waits", "quits"}, c.did)
	require.Len(t, c.views, 2)
	assert.Equal(t, c.views[0], c.views[1])
}

func TestChangeService_WhereNoneComesUpTheWindowSaysSoAndCanBeClosed(t *testing.T) {
	c := &changing{comeUp: []bool{false, false}}
	require.ErrorIs(t, c.service().Change("1.2.0", "x"), app.ErrReopen)
	assert.NotContains(t, c.did, "quits")
	assert.False(t, c.closing.Hold())
}

func TestChangeService_AVersionThatIsNotTurnedOnChangesNothing(t *testing.T) {
	c := &changing{refuses: errors.New("gone")}
	s := c.service()
	require.Error(t, s.Prepare(t.Context(), "1.2.0"))
	assert.Equal(t, []string{"turns on 1.2.0"}, c.did)

	c = &changing{}
	s = c.service()
	require.NoError(t, s.Prepare(t.Context(), "1.2.0"))
	s.Stay()
	assert.Equal(t, []string{"turns on 1.2.0", "settles", "hands over", "takes back"}, c.did)
}

func TestChangeService_ThePageTakesWhatItWasHandedOnce(t *testing.T) {
	assert.Equal(t, app.Handed{}, app.NewChangeService(app.Change{}, nil, nil).TakeHanded())

	s := app.NewChangeService(app.Change{}, nil, &app.HandedView{Page: "p", Version: app.Version})
	assert.Equal(t, app.Handed{Page: "p"}, s.TakeHanded())
	assert.Equal(t, app.Handed{}, s.TakeHanded(), "a page that is loaded again begins anew")

	s = app.NewChangeService(app.Change{}, nil, &app.HandedView{Page: "p", Version: "9.9.9"})
	assert.Equal(t, app.Handed{Page: "p", Missed: "9.9.9"}, s.TakeHanded(), "another version than the pressed one runs")
}

func TestHandedView_OneThatCannotBeReadIsNone(t *testing.T) {
	var v app.HandedView
	v.Read(nil)
	v.Read(handover.View(`[1]`))
	assert.Equal(t, app.HandedView{}, v)
	v.Read(handover.View(`{"page":"p","later":true}`))
	assert.Equal(t, app.HandedView{Page: "p"}, v)
}

// slow is a follower whose data takes until the window is told of it.
type slow struct{ told, begun chan struct{} }

func (f slow) Shown(time.Duration) error {
	<-f.told
	close(f.begun)
	return nil
}

func (f slow) Begun() <-chan struct{} { return f.begun }

func (slow) Launched([]string) {}

func TestChangeService_ACopyThatTakesLongIsSaidUntilTheNextBegins(t *testing.T) {
	f := slow{told: make(chan struct{}), begun: make(chan struct{})}
	var said []bool
	closing := app.NewClosingService(func(bool) {}, func() {}, app.WithRun(&closingRun{}))
	s := app.NewChangeService(app.Change{
		Window:  func() app.WindowView { return app.WindowView{} },
		LetGo:   func() {},
		Start:   func(handover.View, string) (app.Follower, error) { return f, nil },
		Forward: func(func([]string)) {},
		Quit:    func() {},
		Copying: func(on bool) {
			said = append(said, on)
			if on {
				close(f.told)
			}
		},
		CopyingAfter: time.Millisecond,
	}, closing, nil)

	require.NoError(t, s.Change("1.2.0", ""))

	assert.Equal(t, []bool{true, false}, said)
}
