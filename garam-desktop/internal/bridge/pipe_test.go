package bridge_test

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// The close comes as the read or the write begins, where a synchronous
// pipe of Windows kept it for ever now and then.
func TestPipe_ClosesAsAReadOrAWriteBegins(t *testing.T) {
	for name, begin := range map[string]func(ours *os.File){
		"a read":  func(f *os.File) { _, _ = f.Read(make([]byte, 1)) },
		"a write": func(f *os.File) { _, _ = f.Write(make([]byte, 1<<20)) },
	} {
		t.Run(name, func(t *testing.T) {
			for range 2000 {
				ours, theirs, err := bridge.Pipe(name == "a read", false)
				require.NoError(t, err)
				go begin(ours)
				closed := make(chan error, 1)
				go func() { closed <- ours.Close() }()
				select {
				case err := <-closed:
					require.NoError(t, err)
				case <-time.After(10 * time.Second):
					t.Fatal("the close waits")
				}
				require.NoError(t, theirs.Close())
			}
		})
	}
}
