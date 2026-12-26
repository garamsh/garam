package hostworkspace

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// ErrShown is a folder that a workspace of before the login folders still has as its engine's.
var ErrShown = errors.New("a workspace still runs on the folder")

// Shown answers ErrShown where a process of this account's still runs in a workspace that was started
// with folder as its engine's whole folder, as a place without Config.Logins starts one, by whichever
// daemon. Such a workspace writes there until it ends, after a rename too. It answers another error
// where a process of the account cannot be asked, and what runs there is then not known. folder is no
// link; one it lies in may be, and is followed as the kernel names a mount.
func Shown(harness, folder string) error {
	login := Profiles[harness].Login
	if login == "" {
		return nil
	}
	if there, err := isFolder(folder); err != nil || !there {
		return err
	}
	folder, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return err
	}
	own, err := mounts("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	wanted, ok := origin(own, folder)
	if !ok {
		return fmt.Errorf("%s is on no mount of this process's", folder)
	}
	wanted.at = filepath.Join(homePath, login)
	all, err := os.ReadDir("/proc")
	if err != nil {
		return err
	}
	for _, entry := range all {
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		shown, err := mounts(filepath.Join("/proc", entry.Name(), "mountinfo"))
		if err != nil {
			if gone(err) || !ours(entry) {
				continue
			}
			return fmt.Errorf("what process %s sees: %w", entry.Name(), err)
		}
		for _, m := range shown {
			if m == wanted {
				return fmt.Errorf("%w: %s, in process %s", ErrShown, folder, entry.Name())
			}
		}
	}

	return nil
}

// gone reports whether err is of a process that has ended.
func gone(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) || errors.Is(err, syscall.EINVAL)
}

// ours reports whether the process is this account's, as every one of a workspace's is.
func ours(entry fs.DirEntry) bool {
	info, err := entry.Info()
	if err != nil {
		return !gone(err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)

	return !ok || int(stat.Uid) == os.Getuid()
}

// mount is a mount of a process: the file system's device, the folder of it that is mounted, and
// where the process sees it.
type mount struct{ device, root, at string }

// mounts reads a mountinfo file, as proc_pid_mountinfo(5) describes it.
func mounts(path string) ([]mount, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var all []mount
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		if fields := strings.Fields(lines.Text()); len(fields) > 4 {
			all = append(all, mount{device: fields[2], root: unescape(fields[3]), at: unescape(fields[4])})
		}
	}

	return all, lines.Err()
}

// unescape is a path of mountinfo as it is, whose spaces, tabs, newlines and backslashes are written
// as three octal digits.
func unescape(path string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(path)
}

// origin is the device and the folder in it that path is, seen through the mounts: the last mount at
// the longest path it lies in. A mount's path has no link in it, and nor has path.
func origin(all []mount, path string) (mount, bool) {
	var in mount
	for _, m := range all {
		if (m.at == "/" || path == m.at || strings.HasPrefix(path, m.at+"/")) && len(m.at) >= len(in.at) {
			in = m
		}
	}
	rel, err := filepath.Rel(in.at, path)
	if in.at == "" || err != nil {
		return mount{}, false
	}

	return mount{device: in.device, root: filepath.Join(in.root, rel)}, true
}
