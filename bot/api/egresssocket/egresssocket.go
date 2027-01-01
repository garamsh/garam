// Package egresssocket names the files of a PC's egress gateway, sluice run on its own as the
// person's process by the desktop app (bot ADR 0096 decision 5): its control socket, each bot's
// proxy and LLM sockets, the list of destinations the desktop routes through a bot's proxy socket,
// the CA the gateway makes for the bot, the model keys the bot reaches its model with, and the
// socket the desktop answers the gateway's app connection token requests on (garam ADR-0346). The
// desktop, which sets the gateway's table, and the daemon, whose host sandbox forwards a bot's
// traffic to its sockets, both name them here, so they name the same files.
//
// Every path is in Dir's sock folder, which the desktop makes mode 0700: a socket's mode alone does
// not keep another of the person's processes out of it. No workspace's sandbox binds the folder: a
// Bot reaches its own two sockets through its sandbox's proxy alone, and no other Bot's, the control
// socket or the token broker (package hostworkspace).
//
// The sock folder may be a link to the one of the gateway's release that serves the Bots now: the
// desktop runs another release beside the one before until that one's last connection ended. A
// reader opens each path anew rather than keep what it opened.
//
// The desktop may make a Bot's LLM socket a link to another Bot's: the gateway counts a model key's
// limits by the socket a request comes to, so what the one uses is then held to the other's limits
// (garam ADR-0419). Such a Bot has no proxy socket.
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

// TokenBroker is the path of the socket in dir the desktop serves the gateway's token broker on
// (garam ADR-0346): no workspace's sandbox binds the folder, so no bot reaches it.
func TokenBroker(dir string) string { return filepath.Join(dir, sockDir, "token-broker") }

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

// CAFile is the path of the PEM of the CA the gateway makes for bot, which the bot trusts for the
// destinations the gateway opens TLS for, in dir.
func CAFile(dir, bot string) string { return filepath.Join(dir, sockDir, ID(bot)+".ca") }

// ModelsFile is the path of the list of bot's model keys the gateway's LLM listener puts in, in dir.
func ModelsFile(dir, bot string) string { return filepath.Join(dir, sockDir, ID(bot)+".models") }

// ModelsListedFile is the path of the mark that every bot's list of model keys in dir is written: where
// it is absent, a bot with no list may have a key the desktop has not listed yet.
func ModelsListedFile(dir string) string { return filepath.Join(dir, sockDir, "models-listed") }

// LLMHost is the host name a bot's model client names in an absolute http URL, through its proxy,
// to reach its LLM socket: http://egress/llm/<secret>/ (sluice docs/egress-gateway.md).
const LLMHost = "egress"

// maxHostsFile bounds a destination list read: 256 destinations of 259 bytes and their JSON.
const maxHostsFile = 1 << 17

// maxCAFile bounds a CA read: one certificate's PEM is a few kilobytes.
const maxCAFile = 1 << 16

// maxModelsFile bounds a model key list read.
const maxModelsFile = 1 << 16

// LLMURL is the base URL of a model API at bot's LLM listener for the gateway's secret named
// secret, which a bot's model client reaches through its proxy: http://egress/llm/<secret>/.
func LLMURL(secret string) string { return "http://" + LLMHost + "/llm/" + secret + "/" }

// Model is one model key the gateway's LLM listener puts in for a bot: the model API it is a key
// of (sluice's llm provider, "anthropic" or "openai"), the gateway's name of the bot's copy of it,
// and the placeholder the bot sends as its key. A placeholder is no secret: the gateway answers it
// only from the bot's own LLM socket.
type Model struct {
	Provider    string `json:"provider"`
	Secret      string `json:"secret"`
	Placeholder string `json:"placeholder"`
	// Missing says why the bot has no use of a key it was given, one of the reasons below; Secret and
	// Placeholder are then empty. The bot runs on no login in the key's place.
	Missing string `json:"missing,omitempty"`
	// Runs are the models the key is for, where they go by names the bot's declaration does not know,
	// as a cloud's deployments do. The bot's engine runs its own model where that is one of them, and
	// the first otherwise. Empty, it runs its own.
	Runs []string `json:"runs,omitempty"`
	// Cloud is set for a key of a cloud the Bot's engine asks in the
	// cloud's own form. The gateway puts it in the Bot's requests to
	// that host through its proxy socket, not its LLM socket.
	Cloud *Cloud `json:"cloud,omitempty"`
}

// Cloud is how a Bot's engine asks a cloud itself: the form it speaks,
// "bedrock" or "vertex", where its requests go, the region, and the
// project of "vertex".
type Cloud struct {
	API     string `json:"api"`
	BaseURL string `json:"baseUrl"`
	Region  string `json:"region"`
	Project string `json:"project,omitempty"`
}

// The reasons of Model.Missing. A reader takes one it does not know for MissingRefused.
const (
	// MissingValue is a key whose value the owner's keyring no longer holds.
	MissingValue = "value"
	// MissingRefused is a key that names no model, or that the bot may not use now.
	MissingRefused = "refused"
)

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

	return replace(HostsFile(dir, bot), data)
}

// WriteCA writes certificate, the PEM of the CA the gateway makes for bot, as bot's CA in dir, in
// place of the one there.
func WriteCA(dir, bot, certificate string) error {
	return replace(CAFile(dir, bot), []byte(certificate))
}

// WriteModels writes models as the list of bot's model keys in dir, in place of the one there.
func WriteModels(dir, bot string, models []Model) error {
	if models == nil {
		models = []Model{}
	}
	data, err := json.Marshal(models)
	if err != nil {
		return err
	}

	return replace(ModelsFile(dir, bot), data)
}

// MarkModelsListed records in dir that every bot's list of model keys is written, so a bot with none
// has no model key.
func MarkModelsListed(dir string) error { return replace(ModelsListedFile(dir), nil) }

// UnmarkModelsListed takes the mark of MarkModelsListed back; one that is not there is no error.
func UnmarkModelsListed(dir string) error { return remove(ModelsListedFile(dir)) }

// ModelsListed reports whether every bot's list of model keys in dir is written.
func ModelsListed(dir string) (bool, error) {
	_, err := os.Stat(ModelsListedFile(dir))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	return err == nil, err
}

// replace writes data as the file path, mode 0600, by a rename, so that a reader sees the whole of
// the old file or of the new one.
func replace(path string, data []byte) error {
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
func RemoveHosts(dir, bot string) error { return remove(HostsFile(dir, bot)) }

// remove removes the file path; one that is not there is no error.
func remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return nil
}

// ReadHosts reads bot's destination list in dir: none where the gateway serves no destination of
// the bot's.
func ReadHosts(dir, bot string) ([]string, error) {
	var hosts []string
	if err := readJSON(HostsFile(dir, bot), maxHostsFile, &hosts); err != nil {
		return nil, err
	}

	return hosts, nil
}

// ReadCA reads the PEM of the CA the gateway makes for bot in dir: "" where the desktop wrote none,
// as for a bot the gateway binds no secret of.
func ReadCA(dir, bot string) (string, error) {
	data, err := read(CAFile(dir, bot), maxCAFile)
	if err != nil {
		return "", err
	}

	return string(data), nil
}

// ReadModels reads the list of bot's model keys in dir: none where the gateway puts in none for it.
func ReadModels(dir, bot string) ([]Model, error) {
	var models []Model
	if err := readJSON(ModelsFile(dir, bot), maxModelsFile, &models); err != nil {
		return nil, err
	}

	return models, nil
}

// readJSON reads the JSON of the file path, at most limit bytes, into v, and leaves v as it is
// where there is no such file.
func readJSON(path string, limit int64, v any) error {
	data, err := read(path, limit)
	if err != nil || data == nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	return nil
}

// read reads the file path, at most limit bytes, and answers nil where there is no such file.
func read(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is above %d bytes", path, limit)
	}
	if data == nil {
		data = []byte{}
	}

	return data, nil
}
