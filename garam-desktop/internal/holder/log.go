package holder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
)

// logSize is how large the log of a holder gets before it begins anew, and
// the one before it is kept beside it. The Linux has a line written for much
// of what it does.
const logSize = 1 << 20

// Log is the file a holder logs to.
type Log struct {
	path string
	size int64

	mu   sync.Mutex
	file *os.File
	has  int64
}

// OpenLog goes on with the log at path.
func OpenLog(path string) (*Log, error) {
	l := &Log{path: path, size: logSize}
	return l, l.open()
}

func (l *Log) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open the holder's log: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		return errors.Join(fmt.Errorf("open the holder's log: %w", err), f.Close())
	}
	l.file, l.has = f, info.Size()
	return nil
}

// Write implements io.Writer.
func (l *Log) Write(line []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return 0, fs.ErrClosed
	}
	if l.has > 0 && l.has+int64(len(line)) > l.size {
		if err := l.anew(); err != nil {
			return 0, err
		}
	}
	n, err := l.file.Write(line)
	l.has += int64(n)
	return n, err
}

func (l *Log) anew() error {
	err := l.file.Close()
	l.file = nil
	if err = errors.Join(err, os.Rename(l.path, l.path+".old")); err != nil {
		return fmt.Errorf("begin the holder's log anew: %w", err)
	}
	return l.open()
}

// Close closes the file.
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}
