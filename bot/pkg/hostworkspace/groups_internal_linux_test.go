package hostworkspace

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// peerSocket names to TestConnectsAndWaits the socket to connect to.
const peerSocket = "GARAM_BOT_TEST_PEER_SOCKET"

// TestConnectsAndWaits is the other process of TestMove_*: it connects,
// and ends once its input does.
func TestConnectsAndWaits(t *testing.T) {
	socket := os.Getenv(peerSocket)
	if socket == "" {
		t.Skip("run by TestMove_AProcessThatEndedIsNotMoved")
	}
	conn, err := net.Dial("unix", socket)
	require.NoError(t, err)
	defer conn.Close()
	_, _ = os.Stdin.Read(make([]byte, 1))
}

// A process that ended has a number that may be another's next.
func TestMove_AProcessThatEndedIsNotMoved(t *testing.T) {
	for _, ends := range []bool{false, true} {
		t.Run("ends="+strconv.FormatBool(ends), func(t *testing.T) {
			socket := filepath.Join(t.TempDir(), "s")
			listener, err := net.Listen("unix", socket)
			require.NoError(t, err)
			defer listener.Close()
			child := exec.Command(os.Args[0], "-test.run=^TestConnectsAndWaits$") //nolint:gosec // this test
			child.Env = append(os.Environ(), peerSocket+"="+socket)
			input, err := child.StdinPipe()
			require.NoError(t, err)
			require.NoError(t, child.Start())
			t.Cleanup(func() {
				_ = input.Close()
				_ = child.Wait()
			})
			conn, err := listener.Accept()
			require.NoError(t, err)
			defer conn.Close()
			found, err := peerOf(conn)
			require.NoError(t, err)
			defer unix.Close(found.pidfd)
			require.Equal(t, child.Process.Pid, found.pid)
			if ends {
				require.NoError(t, input.Close())
				// It has ended and is not waited for, so its number and its
				// group still read as they did.
				require.NoError(t, unix.Waitid(unix.P_PID, found.pid, nil, unix.WEXITED|unix.WNOWAIT, nil))
			}
			// A tree of files stands for the unit's group.
			g := &groups{dir: t.TempDir()}
			g.conversation, err = groupOf(os.Getpid())
			require.NoError(t, err)
			procs := filepath.Join(g.dir, commandGroup+"1", "cgroup.procs")
			require.NoError(t, os.Mkdir(filepath.Dir(procs), 0o700))
			require.NoError(t, os.WriteFile(procs, nil, 0o600))

			_, err = g.move(found, false)
			require.NoError(t, err)

			written, err := os.ReadFile(procs)
			require.NoError(t, err)
			if ends {
				assert.Empty(t, string(written))
			} else {
				assert.Equal(t, strconv.Itoa(found.pid), string(written), "control: a process that runs is moved")
			}
		})
	}
}

// failsOnce is a listener whose first accept fails, whose second gives conn
// and which is closed from then on.
type failsOnce struct {
	net.Listener
	conn  net.Conn
	calls int
}

func (l *failsOnce) Accept() (net.Conn, error) {
	l.calls++
	switch l.calls {
	case 1:
		return nil, errors.New("too many open files")
	case 2:
		return l.conn, nil
	}

	return nil, net.ErrClosed
}

func TestServe_GoesOnAfterAnAcceptThatFailed(t *testing.T) {
	ours, theirs := net.Pipe()
	defer theirs.Close()
	g := &groups{log: slog.New(slog.DiscardHandler), listener: &failsOnce{conn: ours}}
	answered := make(chan error, 1)
	go func() {
		_, _ = io.WriteString(theirs, guest.AskNow+"\n")
		_, err := io.ReadFull(theirs, make([]byte, len(guest.SayGo)+1))
		answered <- err
	}()

	g.serve()
	// What serve did not answer is read as closed.
	_ = ours.Close()

	assert.NoError(t, <-answered, "the command after the failure is answered")
}
