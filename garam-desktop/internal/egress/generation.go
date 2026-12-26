package egress

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/garamsh/sluice/egressapi"

	"github.com/garamsh/garam/bot/api/egresssocket"
)

// A generation is one release of the gateway's program with the folder
// its sockets are in, below the one that holds every generation
// (desktop-update.md §What a bot is served while something is
// replaced). Two run beside each other while the app changes to a
// release of the program that is another, since its control API holds
// within one alone. The bots come to the one that the link
// egresssocket.Sockets names.

// keeperProtocol is the number of what an app and a keeper say to each
// other (keeper.go). It is part of a generation's name, so that an app
// meets a keeper of its own number alone in its own generation.
const keeperProtocol = "1"

// The files of a generation's folder beside its sockets' folder.
const (
	// keeperSocket is the one its keeper listens on.
	keeperSocket = "keeper"
	// versionFile names the version of garam whose program the launcher
	// runs as the keeper.
	versionFile = "version"
	// grantedFile lists what the table lets the bots use.
	grantedFile = "granted"
)

// generationName is what the folder of a generation is called: short,
// since the path of a socket has room for about 100 bytes.
var generationName = regexp.MustCompile(`^[0-9a-f]{6}$`)

// GenerationOf is the name of the generation of the gateway's program
// that r reads.
func GenerationOf(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.WriteString(h, "garam egress "+keeperProtocol+"\x00"); err != nil {
		return "", err
	}
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)[:3]), nil
}

// generations are the folders of the generations in home.
func generations(home string) []string {
	entries, err := os.ReadDir(home)
	if err != nil {
		return nil
	}
	var all []string
	for _, e := range entries {
		if e.IsDir() && generationName.MatchString(e.Name()) {
			all = append(all, filepath.Join(home, e.Name()))
		}
	}
	return all
}

// makeFolders makes the folders of the generation dir in home, each the
// owner's and mode 0700. One made before with a wider mode is narrowed:
// the mode is what keeps another of the PC's people off the sockets.
func makeFolders(home, dir string) error {
	for _, d := range []string{home, filepath.Join(home, "keys"), dir, egresssocket.Sockets(dir)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return errorOf("make the gateway's folder", err)
		}
		if err := os.Chmod(d, 0o700); err != nil {
			return errorOf("narrow the gateway's folder", err)
		}
	}
	return nil
}

// current is the generation the bots come to, "" where none is linked.
func current(home string) string {
	to, err := os.Readlink(egresssocket.Sockets(home))
	if err != nil {
		return ""
	}
	return filepath.Join(home, filepath.Dir(to))
}

// useGeneration has every connection from now on come to the generation
// dir. One that is open stays where it is.
func useGeneration(home, dir string) error {
	link := egresssocket.Sockets(home)
	if current(home) == dir {
		return nil
	}
	if info, err := os.Lstat(link); err == nil && info.IsDir() {
		// The folder of a release that had no generations.
		if err := os.RemoveAll(link); err != nil {
			return errorOf("remove the gateway's folder of before", err)
		}
	}
	made := link + ".new"
	if err := os.Remove(made); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errorOf("name the gateway in use", err)
	}
	if err := os.Symlink(filepath.Join(filepath.Base(dir), filepath.Base(link)), made); err != nil {
		return errorOf("name the gateway in use", err)
	}
	if err := os.Rename(made, link); err != nil {
		return errorOf("name the gateway in use", err)
	}
	return nil
}

// grantsOf are what a table lets each workspace use, and where. Which
// value a secret has is not among them: one that is replaced goes on
// being put in on a connection that was open.
func grantsOf(table egressapi.Table) []string {
	hosts := map[egressapi.SecretRef][]string{}
	for _, s := range table.Secrets {
		hosts[s.SecretRef] = s.Hosts
	}
	grants := []string{}
	for _, w := range table.Workspaces {
		for _, b := range w.Bindings {
			for _, host := range hosts[b.Secret] {
				grants = append(grants, w.ID+" "+b.Secret.Name+" "+host)
			}
		}
	}
	slices.Sort(grants)
	return slices.Compact(grants)
}

// narrow writes down what the generation dir grants, and ends each
// other that grants something it does not: what was taken back from a
// bot is not left to it on a connection that is still open.
func narrow(dir string, table egressapi.Table) error {
	if !generationName.MatchString(filepath.Base(dir)) {
		return nil
	}
	grants := grantsOf(table)
	raw, err := json.Marshal(grants)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, grantedFile), raw, 0o600); err != nil {
		return errorOf("write what the gateway grants", err)
	}
	for _, other := range generations(filepath.Dir(dir)) {
		if other == dir || within(other, grants) {
			continue
		}
		if err := end(other); err != nil {
			return errorOf("end the gateway of before", err)
		}
		slog.Info("the egress gateway of before ends: it granted a bot more")
	}
	return nil
}

// within says whether everything the generation dir grants is in
// grants. What cannot be read is not.
func within(dir string, grants []string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, grantedFile)) //nolint:gosec // a generation's folder
	if errors.Is(err, fs.ErrNotExist) {
		return true // It was given no table.
	}
	var had []string
	if err != nil || json.Unmarshal(raw, &had) != nil {
		return false
	}
	return !slices.ContainsFunc(had, func(g string) bool { _, has := slices.BinarySearch(grants, g); return !has })
}
