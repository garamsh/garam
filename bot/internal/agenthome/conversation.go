package agenthome

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/garamsh/garam/bot/pkg/guestfile"
)

// conversationsFolder is the folder of the home that holds each conversation's worktree and, beside
// it, its record.
const conversationsFolder = "conversations"

// Conversation is one conversation the caller named (interface 2's CONV-1), as the home keeps it: a
// worktree every task of it works in, and the record of which of the harness's own sessions it is.
//
// The Bot can read and change both, as it can everything of its volume. Neither carries the name: the
// paths hold a hash of it, and the record a code only a holder of the name can make, so a record the
// Bot changed or copied from another conversation is no record.
type Conversation struct {
	root, name, key string
}

// NewConversation is the conversation name in the home at root. The name has passed
// v1alpha1.CheckConversation.
func NewConversation(root, name string) Conversation {
	sum := sha256.Sum256([]byte(name))

	return Conversation{root: root, name: name, key: hex.EncodeToString(sum[:16])}
}

// Folder is the name of the conversation's worktree among the home's, a hash that names it to no one.
func (c Conversation) Folder() string { return c.key }

// Dir is the conversation's worktree.
func (c Conversation) Dir() string { return filepath.Join(c.root, conversationsFolder, c.key) }

func (c Conversation) branch() string { return "conversation/" + c.key }

func (c Conversation) recordPath() string { return c.Dir() + ".json" }

// record is the file beside the worktree.
type record struct {
	// Session is the harness's own identifier of the conversation.
	Session string `json:"session"`
	// Code is the HMAC of Session under the conversation's name.
	Code string `json:"code"`
}

// maxRecord bounds the read of a record.
const maxRecord = 4 << 10

// sessionPattern is what a harness's identifier may be: it is given to the harness as an argument, so
// it never starts as an option does.
var sessionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func (c Conversation) code(session string) string {
	mac := hmac.New(sha256.New, []byte(c.name))
	mac.Write([]byte(session))

	return hex.EncodeToString(mac.Sum(nil))
}

// Session is the harness's session the conversation continues, empty where the home holds no record of
// one or one this conversation did not write.
func (c Conversation) Session() string { return c.sessionAt(c.recordPath()) }

func (c Conversation) sessionAt(path string) string {
	var raw bytes.Buffer
	if err := guestfile.Read(path, maxRecord, &raw); err != nil {
		return ""
	}
	var r record
	if err := json.Unmarshal(raw.Bytes(), &r); err != nil || !sessionPattern.MatchString(r.Session) {
		return ""
	}
	if !hmac.Equal([]byte(r.Code), []byte(c.code(r.Session))) {
		return ""
	}

	return r.Session
}

// Keep records session as the one the conversation's next task continues.
func (c Conversation) Keep(session string) error {
	raw, err := json.Marshal(record{Session: session, Code: c.code(session)})
	if err != nil {
		return err
	}

	return replaceFile(c.recordPath(), string(raw), true)
}

// Drop removes the record alone, so the next task starts the conversation anew in the same worktree.
func (c Conversation) Drop() error { return replaceFile(c.recordPath(), "", false) }

// Forget removes the conversation's worktree, its branch and its record. The harness's own records are
// the adapter's to remove first, as the record names them.
func (c Conversation) Forget() error {
	folder := filepath.Join(c.root, conversationsFolder)
	if _, err := os.Lstat(folder); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	// A link planted at the folder is not followed out of the home.
	if err := replaceDir(folder); err != nil {
		return err
	}
	if err := os.RemoveAll(c.Dir()); err != nil {
		return err
	}
	repo := filepath.Join(c.root, "repo")
	if _, err := os.Lstat(filepath.Join(repo, ".git")); err == nil {
		if err := git(repo, "worktree", "prune"); err != nil {
			return err
		}
		// Not `git branch -D`, which refuses a branch another worktree has checked out, as one the Bot made
		// may. The branch may be a symbolic ref the Bot made too, and what it names is not followed. A branch
		// that is not there is no error.
		if err := git(repo, "update-ref", "--no-deref", "-d", "refs/heads/"+c.branch()); err != nil {
			return err
		}
	}

	return c.Drop()
}
