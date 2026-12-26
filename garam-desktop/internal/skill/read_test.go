package skill_test

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/skill"
)

// deaf is an organization that does not heed its context, as a session
// renewing its token does not, and answers once released.
type deaf struct{ released chan struct{} }

func (d deaf) SignedIn(context.Context) (skill.Reader, error) {
	<-d.released
	return d, nil
}

func (d deaf) Account() string { return me }

func (d deaf) Current(context.Context, string, string, int) (skill.Applied, error) {
	<-d.released
	return skill.Applied{}, nil
}

func TestRead_GivesUpOnWhatDoesNotHeedItsContext(t *testing.T) {
	from := deaf{released: make(chan struct{})}
	defer close(from.released)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	done := make(chan []error, 1)

	go func() {
		_, err := skill.SignedIn(ctx, from)
		done <- []error{err, skill.Read(ctx, from, []skill.Reference{reference("a")})[0].Err}
	}()

	select {
	case errs := <-done:
		require.Len(t, errs, 2)
		assert.Error(t, errs[0])
		assert.Error(t, errs[1])
	case <-time.After(3 * time.Second):
		t.Fatal("still waiting past the context")
	}
}

// counting counts how many are asked of it at once.
type counting struct {
	mu        sync.Mutex
	now, most int
}

func (c *counting) Account() string { return me }

func (c *counting) Current(context.Context, string, string, int) (skill.Applied, error) {
	c.mu.Lock()
	c.now++
	c.most = max(c.most, c.now)
	c.mu.Unlock()
	time.Sleep(10 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now--
	return skill.Applied{}, nil
}

func TestRead_AsksOnlySoManyAtOnceAndReadsThemAll(t *testing.T) {
	from := &counting{}
	refs := make([]skill.Reference, 100)
	for i := range refs {
		refs[i] = reference(strconv.Itoa(i))
	}

	for _, r := range skill.Read(t.Context(), from, refs) {
		require.NoError(t, r.Err)
	}

	assert.LessOrEqual(t, from.most, 16)
	assert.Greater(t, from.most, 1)
}
