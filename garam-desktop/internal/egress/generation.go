package egress

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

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
	// addressesFile lists the addresses inside a network that the table
	// lets the bots reach. It is a file of its own, since a version of
	// garam before ADR-0454 ends a gateway that grants what it cannot
	// read.
	addressesFile = "addresses"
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

// grantsOf are what a table lets each workspace use, where, and of a
// model key which models: a line each, of the workspace, the secret's
// name and what of it. Which value a secret has is not among them: one
// that is replaced goes on being put in on a connection that was open.
// A model key's limits line says that its gateway holds none, for a
// version before ADR-0444 that takes over: where the owner set one, it
// ends this gateway. What a paused binding lets a workspace use once its
// pause is over is a grant that says until when.
func grantsOf(table egressapi.Table) []string {
	of := map[egressapi.SecretRef][]string{}
	for _, s := range table.Secrets {
		// One held to a header is granted there alone, so that a copy
		// from before it was, or of another path, is more than it.
		at := ""
		if h := s.Header; h != nil {
			at = " header " + strings.ToLower(h.Name) + " " + h.Scheme + " below " + s.PathPrefix
		}
		for _, host := range s.Hosts {
			of[s.SecretRef] = append(of[s.SecretRef], "host "+host+at)
		}
		if s.LLM == nil {
			continue
		}
		for _, model := range s.LLM.AllowedModels {
			of[s.SecretRef] = append(of[s.SecretRef], "model "+model)
		}
		of[s.SecretRef] = append(of[s.SecretRef],
			fmt.Sprintf("limits %s 0 0", s.LLM.Provider))
	}
	grants := []string{}
	for _, w := range table.Workspaces {
		for _, b := range w.Bindings {
			for _, what := range of[b.Secret] {
				if b.Paused != nil {
					what = pausedWord(b.Paused.Until) + what
				}
				grants = append(grants, w.ID+" "+b.Secret.Name+" "+what)
			}
		}
	}
	slices.Sort(grants)
	return slices.Compact(grants)
}

// addressesOf are the addresses inside a network that a table lets the
// bots reach: a line each, of the host and the address.
func addressesOf(table egressapi.Table) []string {
	lines := []string{}
	add := func(site string, addresses []string) {
		host, _, _ := strings.Cut(site, ":")
		for _, a := range addresses {
			lines = append(lines, host+" "+a)
		}
	}
	for _, s := range table.Secrets {
		for _, host := range s.Hosts {
			add(host, s.Addresses)
		}
	}
	for _, w := range table.Workspaces {
		for site, addresses := range w.InternalAddresses {
			add(site, addresses)
		}
	}
	slices.Sort(lines)
	return slices.Compact(lines)
}

// pausedWord begins what a grant is of where it holds only from until on.
func pausedWord(until time.Time) string {
	return "paused " + until.UTC().Format(time.RFC3339) + " "
}

// pausedUntil says whether grant is one that holds only from until on.
func pausedUntil(grant string, until time.Time) bool {
	_, rest, _ := strings.Cut(grant, " ")
	_, what, _ := strings.Cut(rest, " ")
	return !until.IsZero() && strings.HasPrefix(what, pausedWord(until))
}

// unpaused is grant without its pause.
func unpaused(grant string) string {
	at := strings.SplitN(grant, " ", 5)
	if len(at) < 5 || at[2] != "paused" {
		return grant
	}
	return strings.Join([]string{at[0], at[1], at[4]}, " ")
}

// held reads the lines of file of the generation dir, grantedFile or
// addressesFile: none where it was given no table. known is false where
// they cannot be read.
func held(dir, file string) (lines []string, known bool) {
	raw, err := os.ReadFile(filepath.Join(dir, file)) //nolint:gosec // a generation's folder
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true
	}
	if err != nil || json.Unmarshal(raw, &lines) != nil {
		return nil, false
	}
	return lines, true
}

func writeHeld(dir, file string, lines []string) error {
	raw, err := json.Marshal(lines)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, file), raw, 0o600); err != nil {
		return errorOf("write what the gateway grants", err)
	}
	return nil
}

// willHold writes down that dir may hold these lines too, before its
// gateway takes them: one that is cut off between the two is not taken
// for a gateway that grants less.
func willHold(dir, file string, lines []string) error {
	had, known := held(dir, file)
	if !known {
		return nil // It counts as granting anything.
	}
	all := append(slices.Clone(had), lines...)
	slices.Sort(all)
	return writeHeld(dir, file, slices.Compact(all))
}

// endOthers ends each generation beside dir that has a line in file
// that kept does not hold: what was taken back from a bot is not left
// to it on a connection that is still open.
func endOthers(dir, file string, kept func(line string) bool) error {
	if !generationName.MatchString(filepath.Base(dir)) {
		return nil
	}
	for _, other := range generations(filepath.Dir(dir)) {
		if other == dir || holdsOnly(other, file, kept) {
			continue
		}
		if err := end(other); err != nil {
			return errorOf("end the gateway of before", err)
		}
		slog.Info("the egress gateway of before ends: it granted a bot more")
	}
	return nil
}

// holdsOnly says whether every line of file of the generation dir is
// kept. What cannot be read is not.
func holdsOnly(dir, file string, kept func(line string) bool) bool {
	had, known := held(dir, file)
	return known && !slices.ContainsFunc(had, func(g string) bool { return !kept(g) })
}

// among says of a grant whether it is one of grants. The limits a
// gateway of before holds itself are narrower than none, so they are
// grants of any model key that is still granted. So is one that is
// paused there alone.
func among(grants []string) func(string) bool {
	of := map[string]bool{}
	for _, g := range grants {
		of[g] = true
		if key, _, is := strings.Cut(g, " limits "); is {
			of[key] = true
		}
	}
	return func(g string) bool {
		if of[g] {
			return true
		}
		g = unpaused(g)
		key, _, is := strings.Cut(g, " limits ")
		return of[g] || is && of[key]
	}
}

func nothing(string) bool { return false }

// secretOf is the gateway's name of the secret that a grant is of.
func secretOf(grant string) string {
	_, rest, _ := strings.Cut(grant, " ")
	name, _, _ := strings.Cut(rest, " ")
	return name
}
