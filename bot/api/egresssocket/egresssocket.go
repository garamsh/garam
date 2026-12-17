// Package egresssocket names the files of a PC's egress gateway, sluice run on its own as the
// person's process by the desktop app (bot ADR 0096 decision 5): its control socket, each bot's
// proxy and LLM sockets, and the list of destinations the desktop routes through a bot's proxy
// socket. The desktop, which sets the gateway's table, and the daemon, whose host sandbox forwards
// a bot's traffic to its sockets, both name them here, so they name the same files.
//
// Every path is in Dir's sock folder, which the desktop makes mode 0700: a socket's mode alone does
// not keep another of the person's processes out of it.
package egresssocket

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// sockDir is the folder under a gateway's Dir that holds every socket and destination list.
const sockDir = "sock"

// DefaultDir is the gateway's folder for the person running the program: $XDG_STATE_HOME/garam/egress,
// or $HOME/.local/state/garam/egress where XDG_STATE_HOME names no absolute path, and "" where
// neither names one.
func DefaultDir() string {
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return ""
		}
		state = filepath.Join(home, ".local", "state")
	}

	return filepath.Join(state, "garam", "egress")
}

// Sockets is the folder of dir that holds the sockets and destination lists.
func Sockets(dir string) string { return filepath.Join(dir, sockDir) }

// Control is the path of the gateway's control socket in dir.
func Control(dir string) string { return filepath.Join(dir, sockDir, "control") }

// ID is the gateway's id of bot's workspace: a DNS label of 25 characters, the same for a bot
// whatever its name holds, so that no name makes a path the gateway refuses.
func ID(bot string) string {
	sum := sha256.Sum256([]byte("garam egress workspace\x00" + bot))

	return "w" + hex.EncodeToString(sum[:12])
}

// Proxy is the path of bot's proxy socket in dir.
func Proxy(dir, bot string) string { return filepath.Join(dir, sockDir, ID(bot)+".proxy") }

// LLM is the path of bot's LLM socket in dir.
func LLM(dir, bot string) string { return filepath.Join(dir, sockDir, ID(bot)+".llm") }

// HostsFile is the path of the list of bot's destinations the gateway serves, in dir.
func HostsFile(dir, bot string) string { return filepath.Join(dir, sockDir, ID(bot)+".hosts") }

// LLMHost is the host name a bot's model client names in an absolute http URL, through its proxy,
// to reach its LLM socket: http://egress/llm/<secret>/ (sluice docs/egress-gateway.md).
const LLMHost = "egress"

// maxHostsFile bounds a destination list read: 256 destinations of 259 bytes and their JSON.
const maxHostsFile = 1 << 17

// WriteHosts writes hosts, each a destination in sluice's grammar (a lowercase name, or "*." and a
// domain, with an optional port, 443 by default), as bot's destination list in dir, mode 0600, in
// place of the one there: a reader sees the whole of the old list or of the new one.
func WriteHosts(dir, bot string, hosts []string) error {
	if hosts == nil {
		hosts = []string{}
	}
	data, err := json.Marshal(hosts)
	if err != nil {
		return err
	}
	path := HostsFile(dir, bot)
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}

	return err
}

// RemoveHosts removes bot's destination list in dir; one that is not there is no error.
func RemoveHosts(dir, bot string) error {
	if err := os.Remove(HostsFile(dir, bot)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return nil
}

// ReadHosts reads bot's destination list in dir: none where the gateway serves no destination of
// the bot's.
func ReadHosts(dir, bot string) ([]string, error) {
	f, err := os.Open(HostsFile(dir, bot))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxHostsFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxHostsFile {
		return nil, fmt.Errorf("%s is above %d bytes", f.Name(), maxHostsFile)
	}
	var hosts []string
	if err := json.Unmarshal(data, &hosts); err != nil {
		return nil, fmt.Errorf("%s: %w", f.Name(), err)
	}

	return hosts, nil
}
