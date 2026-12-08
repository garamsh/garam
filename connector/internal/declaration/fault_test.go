package declaration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/identity"
)

// The records a test registers as.
const (
	one = "grn:acme/iam/cluster/one"
	two = "grn:acme/iam/cluster/two"
)

// registration is an Identity the test moves.
type registration struct {
	grn   string
	count uint64
}

func (r *registration) Token(context.Context) (string, error) {
	return "bearer", nil
}

func (r *registration) Invalidate(string) {}

func (r *registration) Registration() (identity.Record, uint64, bool) {
	return identity.Record{GRN: r.grn}, r.count, r.grn != ""
}

// script is a Feed answering what the test queues, and nothing new
// after that.
type script struct {
	pages  []declaration.Page
	errs   []error
	afters []string
	waits  []time.Duration
}

func (f *script) Declarations(_ context.Context, _, after string,
	wait time.Duration) (declaration.Page, error) {
	f.afters, f.waits = append(f.afters, after), append(f.waits, wait)
	if len(f.errs) > 0 {
		err := f.errs[0]
		f.errs = f.errs[1:]
		return declaration.Page{}, err
	}
	if len(f.pages) == 0 {
		return declaration.Page{Cursor: "same"}, nil
	}
	page := f.pages[0]
	f.pages = f.pages[1:]
	return page, nil
}

// place is a Place refusing what the test says.
type place struct {
	objects           []declaration.Object
	putErr, deleteErr error
	deleted           []string
}

func (p *place) Namespace(context.Context) (string, error) {
	return "ns", nil
}

func (p *place) Objects(context.Context) ([]declaration.Object, error) {
	return p.objects, nil
}

func (p *place) Put(context.Context, string, string, string,
	[]byte) (string, error) {
	return "stamp", p.putErr
}

func (p *place) Delete(_ context.Context, owner, _, name, _ string) error {
	if p.deleteErr != nil {
		return p.deleteErr
	}
	p.deleted = append(p.deleted, owner+"/"+name)
	return nil
}

type fixture struct {
	identity registration
	feed     script
	place    place
	log      bytes.Buffer
	service  declaration.Service
}

func newFixture() *fixture {
	f := &fixture{identity: registration{grn: one, count: 1}}
	f.service = declaration.NewService(declaration.Config{
		Feed: &f.feed, Identity: &f.identity, Place: &f.place,
		Log: slog.New(slog.NewTextHandler(&f.log, nil))})
	return f
}

func (f *fixture) step(t *testing.T) {
	t.Helper()
	require.NoError(t, f.service.Step(context.Background()))
}

func apply(id, name string, generation int64) declaration.Change {
	return declaration.Change{Op: declaration.OpApply, ID: id,
		Generation: generation, Object: json.RawMessage(
			`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",` +
				`"metadata":{"namespace":"ns","name":"` + name + `"},` +
				`"spec":{"persona":{"role":"r"},` +
				`"agent":{"harness":"claude-code"}}}`)}
}

func page(changes ...declaration.Change) declaration.Page {
	return declaration.Page{Cursor: "next", Changes: changes}
}

func object(name, record, id string, generation int64) declaration.Object {
	return declaration.Object{Kind: "Bot", Name: name, Owner: "garam",
		Revision: "1", Marker: &declaration.Marker{
			Record: record, ID: id, Generation: generation}}
}

func TestStep_ReadsEachRefusalOfAWrite(t *testing.T) {
	for _, tt := range []struct {
		refusal error
		want    declaration.Result
		wait    time.Duration
	}{
		{declaration.ErrHeld, declaration.Conflict, 5 * time.Second},
		{declaration.ErrInvalidObject, declaration.Invalid, 50 * time.Second},
		{declaration.ErrNamespace, declaration.NamespaceNotWatched,
			50 * time.Second},
		{declaration.ErrUnbound, "", 5 * time.Second},
		{declaration.ErrChanged, "", 5 * time.Second},
	} {
		t.Run(tt.refusal.Error(), func(t *testing.T) {
			f := newFixture()
			f.feed.pages = []declaration.Page{page(apply("a", "a", 1))}
			f.place.putErr = tt.refusal

			f.step(t)
			f.step(t)

			assert.Equal(t, tt.want, f.service.Outcomes().ByID["a"].Result)
			assert.Equal(t, tt.wait, f.feed.waits[1])
		})
	}
}

func TestStep_KeepsWhatWasAppliedWhileItsSuccessorWaits(t *testing.T) {
	f := newFixture()
	f.feed.pages = []declaration.Page{page(apply("a", "a", 1))}
	f.step(t)
	f.place.objects = []declaration.Object{object("a", one, "a", 1)}
	f.place.putErr = declaration.ErrChanged
	f.feed.pages = []declaration.Page{page(apply("a", "a", 2))}

	f.step(t)

	assert.Equal(t, int64(1), f.service.Outcomes().ByID["a"].Generation)
	id, _, ok := f.service.Applied("ns", "a")
	assert.True(t, ok)
	assert.Equal(t, "a", id)

	// The write is tried again with no change of the feed.
	f.place.putErr = nil
	f.step(t)
	assert.Equal(t, int64(2), f.service.Outcomes().ByID["a"].Generation)
}

func TestStep_LogsAMissingBindingOncePerChange(t *testing.T) {
	f := newFixture()
	f.feed.pages = []declaration.Page{
		page(apply("a", "a", 1), apply("b", "b", 1))}
	f.place.putErr = declaration.ErrUnbound
	logged := func() int {
		return strings.Count(f.log.String(), "wait to be applied")
	}

	f.step(t)
	f.step(t)
	assert.Equal(t, 1, logged())

	f.place.putErr = nil
	f.step(t)
	f.place.putErr = declaration.ErrUnbound
	f.feed.pages = []declaration.Page{page(apply("c", "c", 1))}
	f.step(t)
	assert.Equal(t, 2, logged())
}

func TestStep_KeepsAPendingTombstoneUntilItsDeleteHolds(t *testing.T) {
	f := newFixture()
	f.feed.pages = []declaration.Page{page(apply("a", "a", 1),
		apply("b", "b", 1))}
	f.step(t)
	f.place.objects = []declaration.Object{object("a", one, "a", 1),
		object("b", one, "b", 1)}
	f.place.deleteErr = declaration.ErrChanged
	f.feed.pages = []declaration.Page{page(declaration.Change{
		Op: declaration.OpDelete, ID: "b"})}
	f.step(t)
	require.Empty(t, f.place.deleted)

	// The same record registers again: the cursor alone is dropped.
	f.identity.count++
	_, _, ok := f.service.Applied("ns", "a")
	assert.True(t, ok)
	f.place.deleteErr = nil
	f.feed.pages = []declaration.Page{page(apply("a", "a", 1))}
	f.step(t)

	assert.Equal(t, "", f.feed.afters[len(f.feed.afters)-1])
	assert.Equal(t, []string{"garam/b"}, f.place.deleted)
}

func TestStep_DeletesOnlyWhatThisRecordApplied(t *testing.T) {
	f := newFixture()
	file := object("file", one, "a", 1)
	file.FromFile = true
	f.place.objects = []declaration.Object{file,
		object("theirs", two, "b", 1), object("ours", one, "c", 1)}
	var changes []declaration.Change
	for _, id := range []string{"a", "b", "c"} {
		changes = append(changes,
			declaration.Change{Op: declaration.OpDelete, ID: id})
	}
	f.feed.pages = []declaration.Page{{Cursor: "1"},
		{Cursor: "2", Changes: changes}}

	f.step(t)
	f.step(t)

	assert.Equal(t, []string{"garam/ours"}, f.place.deleted)
}

func TestRun_BacksOffAndWaitsAsAsked(t *testing.T) {
	who := &registration{}
	feed := &script{errs: []error{errors.New("down"), errors.New("down"),
		&identity.ThrottledError{After: 7 * time.Second}}}
	var slept []time.Duration
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := declaration.NewService(declaration.Config{
		Feed: feed, Identity: who, Place: &place{},
		Log: slog.New(slog.DiscardHandler),
		Sleep: func(ctx context.Context, d time.Duration) error {
			slept = append(slept, d)
			who.grn = one
			if len(slept) == 4 {
				cancel()
			}
			return ctx.Err()
		}})

	require.ErrorIs(t, s.Run(ctx), context.Canceled)

	assert.Equal(t, []time.Duration{2 * time.Second, time.Second,
		2 * time.Second, 7 * time.Second}, slept)
}
