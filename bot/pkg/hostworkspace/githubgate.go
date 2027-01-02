package hostworkspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/bot/api/publicaddr"
)

// The files of one Bot's turn folder: the task that runs now, and a file for each task that reached GitHub.
const (
	turnFile      = "turn.json"
	reachedFolder = "reached"
)

// turnsFolder is the folder, beside the places' under a provider's state, of every Bot's turn folder.
const turnsFolder = "turns"

// errTurnChanged ends a connection to GitHub that a byte of another task would pass.
var errTurnChanged = errors.New("the task it was opened for is over")

// TurnDir is the turn folder of the Bot botUID under a provider's state folder (Config.StateDir), empty for a
// Bot with no identity. Every workspace of the Bot and its browser share it, and no sandbox is shown it.
func TurnDir(stateDir, botUID string) string {
	if botUID == "" {
		return ""
	}

	return filepath.Join(stateDir, turnsFolder, digestName(botUID))
}

// digestName is a file name for text, whatever it holds.
func digestName(text string) string {
	sum := sha256.Sum256([]byte(text))

	return hex.EncodeToString(sum[:])
}

// botTurn is the turn file: the task that runs now, and whether it is kept from GitHub.
type botTurn struct {
	Task   string `json:"task"`
	Refuse bool   `json:"refuse,omitempty"`
	// Ended is set once the task has ended: no task has the turn until another begins.
	Ended bool `json:"ended,omitempty"`
}

// githubHosts are the names of GitHub's that a task reaches it by, as hostIn reads them.
var githubHosts = []string{
	"github.com", "*.github.com", "ghcr.io", "api.githubcopilot.com", "*.githubusercontent.com", "*.github.io",
}

// toGitHub reports whether a connection to host is one to GitHub (interface 12's MSG-20): one of its names, or
// a public address named by the address alone, behind which it may be. A name whose last label is a number is
// an address a resolver reads in another form. A name with a character outside ASCII is taken for one too.
func toGitHub(host string) bool {
	if strings.IndexFunc(host, func(r rune) bool { return r >= utf8.RuneSelf }) >= 0 {
		return true
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if addr, err := netip.ParseAddr(host); err == nil {
		return publicaddr.Is(addr.Unmap())
	}
	if hostIn(githubHosts, host) {
		return true
	}
	return isAddress(host)
}

// isAddress reports whether host, in lower case and with no dot at its end, names an address and no name: a
// name whose last label is a number is an address a resolver reads in another form.
func isAddress(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	last := host[strings.LastIndexByte(host, '.')+1:]

	return strings.HasPrefix(last, "0x") || last != "" && strings.Trim(last, "0123456789") == ""
}

// readTurn is the turn file of dir as it reads now, nil where there is none.
func readTurn(dir string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, turnFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	return raw, err
}

// writeTurn makes turn the turn of dir. A turn that is there already is left as it is, so that the connections
// of a task that runs again go on.
func writeTurn(dir string, turn botTurn) error {
	raw, err := json.Marshal(turn)
	if err != nil {
		return err
	}
	if held, err := readTurn(dir); err == nil && bytes.Equal(held, raw) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	return writeSynced(filepath.Join(dir, turnFile), raw)
}

// writeSynced puts data at path so that it is there, whole, once it returns.
func writeSynced(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}

	return syncDir(filepath.Dir(path))
}

func syncDir(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}

	return errors.Join(dir.Sync(), dir.Close())
}

// passage is one connection or request to GitHub that was let through for a task. A nil one is to somewhere
// else, or of a proxy that keeps no turns, and passes everything.
type passage struct {
	dir  string
	turn []byte
	// hold names the person's hold of the browser it was let through for, in place of a turn.
	hold string
	// browser is the browser's own turn folder, and screen its screen file as it was let through: another
	// turn at the browser ends it.
	browser string
	screen  []byte
}

// enterGitHub lets a connection to host through, held as enter holds it where it is one to GitHub.
func (r egressRules) enterGitHub(host string) (*passage, error) {
	if r.turns == "" || !toGitHub(host) {
		return nil, nil //nolint:nilnil // nothing holds it
	}

	return r.enter()
}

// enter lets a connection that may be to GitHub through: for the person who holds the browser it is of, for a
// browser's between tasks, where it is the person's to use and no task's, until another task begins, and
// otherwise for the task's turn (enterTurn).
func (r egressRules) enter() (*passage, error) {
	if !r.browser {
		return enterTurn(r.turns)
	}
	if hold := heldByPerson(r.turns); hold != "" {
		return &passage{dir: r.turns, hold: hold}, nil
	}
	dir, screen, err := drivenBy(r.turns)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		dir = r.turns // the chat's turn is over, and its connections are the Bot's again
	}
	var p *passage
	if raw, err := readTurn(r.turns); dir == r.turns && err == nil && betweenTasks(raw) {
		p = &passage{dir: r.turns, turn: raw}
	} else if p, err = enterTurn(dir); err != nil {
		return nil, err
	}
	p.browser, p.screen = r.turns, screen

	return p, nil
}

// betweenTasks reports whether the turn file raw says that no task runs.
func betweenTasks(raw []byte) bool {
	var turn botTurn

	return raw == nil || json.Unmarshal(raw, &turn) == nil && turn.Ended
}

// enterTurn lets a connection that may be to GitHub through for the turn of dir, once it is on disk that the
// turn's task reached GitHub. Where no task has a turn, or the turn cannot be read or kept, or is kept from
// GitHub, it lets none through.
func enterTurn(dir string) (*passage, error) {
	raw, err := readTurn(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: the task's turn cannot be read: %w", errRefused, err)
	}
	if raw == nil {
		return nil, fmt.Errorf("%w: no task has a turn", errRefused)
	}
	var turn botTurn
	if err := json.Unmarshal(raw, &turn); err != nil {
		return nil, fmt.Errorf("%w: the task's turn cannot be read: %w", errRefused, err)
	}
	if turn.Refuse {
		return nil, fmt.Errorf("%w: GitHub is not open to this turn", errRefused)
	}
	if err := recordReached(dir, turn.Task); err != nil {
		return nil, fmt.Errorf("%w: that the task reached GitHub cannot be kept: %w", errRefused, err)
	}

	return &passage{dir: dir, turn: raw}, nil
}

// recordReached keeps in dir that task reached GitHub.
func recordReached(dir, task string) error {
	folder := filepath.Join(dir, reachedFolder)
	path := filepath.Join(folder, digestName(task))
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	if err := writeSynced(path, nil); err != nil {
		return err
	}

	return syncDir(dir)
}

// over reports whether what the passage was let through for has ended: the turn is no longer the Bot's, or
// the person holds the browser no more.
func (p *passage) over() bool {
	if p == nil {
		return false
	}
	if p.hold != "" {
		return heldByPerson(p.dir) != p.hold
	}
	if p.browser != "" {
		if screen, err := readScreen(p.browser); err != nil || !bytes.Equal(screen, p.screen) {
			return true
		}
	}
	raw, err := readTurn(p.dir)

	return err != nil || !bytes.Equal(raw, p.turn)
}

// writer passes to w what is written while the passage's turn goes on, and calls end at the first byte after.
func (p *passage) writer(w io.Writer, end func()) io.Writer {
	if p == nil {
		return w
	}

	return &heldWriter{passage: p, to: w, end: end}
}

type heldWriter struct {
	passage *passage
	to      io.Writer
	end     func()
}

// Write looks at the turn once the bytes are read, so that none a server sent in a later task passes.
func (h *heldWriter) Write(b []byte) (int, error) {
	if h.passage.over() {
		h.end()
		return 0, errTurnChanged
	}

	return h.to.Write(b)
}

// request is r held to the passage: its body and its answer pass no byte once the turn is over. It asks for no
// upgrade, whose stream would pass by the answer.
func (p *passage) request(w http.ResponseWriter, r *http.Request) (http.ResponseWriter, *http.Request) {
	if p == nil {
		return w, r
	}
	ctx, end := context.WithCancel(r.Context())
	r = r.Clone(ctx)
	r.Header.Del("Upgrade")
	if r.Body != nil {
		r.Body = &heldBody{passage: p, ReadCloser: r.Body, end: end}
	}

	return &heldAnswer{ResponseWriter: w, to: p.writer(w, end)}, r
}

type heldBody struct {
	io.ReadCloser
	passage *passage
	end     func()
}

func (h *heldBody) Read(b []byte) (int, error) {
	n, err := h.ReadCloser.Read(b)
	if h.passage.over() {
		h.end()
		return 0, errTurnChanged
	}

	return n, err
}

type heldAnswer struct {
	http.ResponseWriter
	to io.Writer
}

func (h *heldAnswer) Write(b []byte) (int, error) { return h.to.Write(b) }

// Unwrap lets the answer be flushed.
func (h *heldAnswer) Unwrap() http.ResponseWriter { return h.ResponseWriter }

// hostOf is the host of a host:port, or text itself where it names no port.
func hostOf(text string) string {
	if host, _, err := net.SplitHostPort(text); err == nil {
		return host
	}

	return text
}
