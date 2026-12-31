package agenthome

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// sessionsFolder is the folder of the home that records which of the harness's
// sessions each task ran in.
const sessionsFolder = "sessions"

// runSession is the record of one task's session. Its code is made with the
// task's identifier, so a record copied from another task is none.
func runSession(root, task string) Conversation {
	return Conversation{root: root, name: task, key: task}
}

// RunSessionPath is the record of the task's session, from the home's folder.
func RunSessionPath(task string) string { return sessionsFolder + "/" + task + ".json" }

// KeepRunSession records session as the one task ran in, so that forgetting the
// task can name it (bot ADR 0113). It is recorded before the session is given
// any word of the task.
func KeepRunSession(root, task, session string) error {
	c := runSession(root, task)
	raw, err := json.Marshal(record{Session: session, Code: c.code(session)})
	if err != nil {
		return err
	}
	// A link planted at the folder is not followed out of the home.
	if err := replaceDir(filepath.Join(root, sessionsFolder)); err != nil {
		return err
	}

	return replaceFile(filepath.Join(root, filepath.FromSlash(RunSessionPath(task))), string(raw), true)
}

// RunSession is the session task ran in, empty where the home holds no record
// that this task wrote.
func RunSession(root, task string) string {
	if _, err := os.Lstat(filepath.Join(root, sessionsFolder)); err != nil {
		return ""
	}

	return runSession(root, task).sessionAt(filepath.Join(root, filepath.FromSlash(RunSessionPath(task))))
}
