package bridge_test

import (
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// echoes says this test binary is the program at the other end, which
// answers what it hears and never ends by itself.
const echoes = "GARAM_TEST_BRIDGE_ECHOES"

func TestMain(m *testing.M) {
	if os.Getenv(echoes) != "" {
		_, _ = io.Copy(os.Stdout, os.Stdin)
		select {
		case <-time.After(time.Hour):
		}
		return
	}
	os.Exit(m.Run())
}

func TestProgram_IsAStreamWhoseCloseEndsTheProgramAndAReadThatWaits(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), echoes+"=1")
	stream, err := bridge.Program(cmd)
	require.NoError(t, err)

	_, err = io.WriteString(stream, "hello")
	require.NoError(t, err)
	heard := make([]byte, 5)
	_, err = io.ReadFull(stream, heard)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(heard))

	read := make(chan error, 1)
	go func() {
		_, err := stream.Read(heard)
		read <- err
	}()
	require.NoError(t, stream.Close())
	select {
	case err := <-read:
		assert.Error(t, err)
	case <-time.After(20 * time.Second):
		t.Fatal("the read still waits")
	}
	require.NotNil(t, cmd.ProcessState, "the program was not waited for")
}

func TestProgram_ClosesTwiceAndKeepsADeadline(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), echoes+"=1")
	stream, err := bridge.Program(cmd)
	require.NoError(t, err)

	require.NoError(t, stream.SetDeadline(time.Now().Add(10*time.Millisecond)))
	_, err = stream.Read(make([]byte, 1))
	require.ErrorIs(t, err, os.ErrDeadlineExceeded)

	require.NoError(t, stream.Close())
	assert.NoError(t, stream.Close())
}
