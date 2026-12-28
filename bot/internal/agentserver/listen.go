package agentserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// TakeSocket is the socket the environment names to the adapter (T-2), empty where it names none. The
// name is taken out of the environment, so that an adapter it starts, as one in a Bot's own work, does
// not take the socket from it.
func TakeSocket() string {
	socket := os.Getenv(v1alpha1.SocketVariable)
	_ = os.Unsetenv(v1alpha1.SocketVariable)

	return socket
}

// Listen is where an adapter serves: the unix socket at socket, which its own account alone opens, and
// the interface's port where socket is empty.
func Listen(ctx context.Context, socket string) (net.Listener, error) {
	var listen net.ListenConfig
	if socket == "" {
		return listen.Listen(ctx, "tcp", fmt.Sprintf(":%d", v1alpha1.Port))
	}
	if err := os.MkdirAll(filepath.Dir(socket), 0o700); err != nil {
		return nil, fmt.Errorf("the socket's folder: %w", err)
	}
	if err := os.Remove(socket); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("what is left at the socket's path: %w", err)
	}
	listener, err := listen.Listen(ctx, "unix", socket)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(socket, 0o600); err != nil {
		return nil, errors.Join(fmt.Errorf("close the socket to other accounts: %w", err), listener.Close())
	}

	return listener, nil
}
