package wsl_test

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

// hung is a wsl.exe that answers no run that has what says.
type hung struct {
	*fake
	says string
}

func (h hung) Run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	if slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, h.says) }) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Second):
			return nil, nil
		}
	}
	return h.fake.Run(ctx, stdin, args...)
}

// A WSL that hangs would leave the holder waiting without a word.
func TestDistributions_WaitForNoRunOfWSLPastItsLimit(t *testing.T) {
	for _, c := range []struct {
		name, says string
		limit      *time.Duration
		run        func(context.Context, wsl.Distributions, string) error
	}{
		{"list", "--list", wsl.ListLimit, func(ctx context.Context, d wsl.Distributions, _ string) error {
			_, err := d.Made(ctx)
			return err
		}},
		{"read", "--distribution", wsl.ReadLimit, func(ctx context.Context, d wsl.Distributions, _ string) error {
			_, err := d.Made(ctx)
			return err
		}},
		{"import", "--import", wsl.ImportLimit, func(ctx context.Context, d wsl.Distributions, _ string) error {
			_, err := d.Import(ctx, "20270102T000000Z", system(t, "./a"))
			return err
		}},
		{"programs", "cat >", wsl.ProgramsLimit, func(ctx context.Context, d wsl.Distributions, name string) error {
			return d.PutPrograms(ctx, name, strings.NewReader("image"), strings.Repeat("a", 64))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFake()
			d := distributions(t, f)
			name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
			require.NoError(t, err)
			d.WSL = hung{f, c.says}
			was := *c.limit
			*c.limit = 100 * time.Millisecond
			t.Cleanup(func() { *c.limit = was })
			at := time.Now()

			require.ErrorIs(t, c.run(t.Context(), d, name), context.DeadlineExceeded)

			assert.Less(t, time.Since(at), 5*time.Second)
		})
	}
}
