package bridge_test

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// Each end that a program of the tests or this one holds: its close comes
// as a read or a write begins, where a synchronous pipe of Windows kept
// it for ever now and then.
func TestPipe_ClosesAsAReadOrAWriteBegins(t *testing.T) {
	read := func(f *os.File) { _, _ = f.Read(make([]byte, 1)) }
	write := func(f *os.File) { _, _ = f.Write(make([]byte, 1<<20)) }
	for name, c := range map[string]struct {
		toUs, both, theirs bool
		begin              func(*os.File)
	}{
		"a read of ours":    {toUs: true, begin: read},
		"a write of ours":   {begin: write},
		"a read of theirs":  {both: true, theirs: true, begin: read},
		"a write of theirs": {toUs: true, both: true, theirs: true, begin: write},
	} {
		t.Run(name, func(t *testing.T) {
			for range 2000 {
				end, other, err := bridge.Pipe(c.toUs, c.both)
				require.NoError(t, err)
				if c.theirs {
					end, other = other, end
				}
				// A file that Go cannot wait for takes no deadline, and
				// its close cancels nothing that began after it.
				require.NoError(t, end.SetDeadline(time.Time{}))
				go c.begin(end)
				closed := make(chan error, 1)
				go func() { closed <- end.Close() }()
				select {
				case err := <-closed:
					require.NoError(t, err)
				case <-time.After(10 * time.Second):
					t.Fatal("the close waits")
				}
				require.NoError(t, other.Close())
			}
		})
	}
}
