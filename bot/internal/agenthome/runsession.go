package agenthome

import (
	"bytes"
	"crypto/hmac"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"github.com/garamsh/garam/bot/pkg/guestfile"
)

// sessionsFolder is the folder of the home that records which of the harness's
// sessions each task ran in.
const sessionsFolder = "sessions"

// maxRunRecords bounds the read of a task's record, which holds one entry for
// each time the task began from the start.
const maxRunRecords = 64 << 10

// runSession is the record of one task's sessions. Its codes are made with the
// task's identifier, so a record copied from another task is none.
func runSession(root, task string) Conversation {
	return Conversation{root: root, name: task, key: task}
}

// RunSessionPath is the record of the task's sessions, from the home's folder.
func RunSessionPath(task string) string { return sessionsFolder + "/" + task + ".json" }

// KeepRunSession adds session to those task ran in, so that forgetting the task
// can name them (bot ADR 0113). It is recorded before the session is given any
// word of the task. A task that begins from the start again, as after the PC
// went off, has a session more, and the earlier one still holds its words.
func KeepRunSession(root, task, session string) error {
	c := runSession(root, task)
	sessions := RunSessions(root, task)
	if !slices.Contains(sessions, session) {
		sessions = append(sessions, session)
	}
	records := make([]record, 0, len(sessions))
	for _, id := range sessions {
		records = append(records, record{Session: id, Code: c.code(id)})
	}
	raw, err := json.Marshal(records)
	if err != nil {
		return err
	}
	// A link planted at the folder is not followed out of the home.
	if err := replaceDir(filepath.Join(root, sessionsFolder)); err != nil {
		return err
	}

	return replaceFile(filepath.Join(root, filepath.FromSlash(RunSessionPath(task))), string(raw), true)
}

// RunSessions are the sessions task ran in, none where the home holds no record
// that this task wrote.
func RunSessions(root, task string) []string {
	if _, err := os.Lstat(filepath.Join(root, sessionsFolder)); err != nil {
		return nil
	}
	var raw bytes.Buffer
	if err := guestfile.Read(filepath.Join(root, filepath.FromSlash(RunSessionPath(task))), maxRunRecords, &raw); err != nil {
		return nil
	}
	var records []record
	if err := json.Unmarshal(raw.Bytes(), &records); err != nil {
		return nil
	}
	c := runSession(root, task)
	var sessions []string
	for _, r := range records {
		if sessionPattern.MatchString(r.Session) && hmac.Equal([]byte(r.Code), []byte(c.code(r.Session))) {
			sessions = append(sessions, r.Session)
		}
	}

	return sessions
}
