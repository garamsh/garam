package folders

import (
	"path/filepath"
	"runtime"
)

// Run is the folder of the locks and sockets of one run of the app, on
// macOS and Windows. Linux keeps its one app by the session bus and has
// no such folder.
func Run(env Env) (string, error) {
	lock, err := sessionLock(runtime.GOOS, env)
	if err != nil {
		return "", err
	}
	return filepath.Dir(lock), nil
}
