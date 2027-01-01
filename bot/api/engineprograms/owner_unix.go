//go:build unix

package engineprograms

import (
	"io/fs"
	"os"
	"syscall"
)

// personsAlone reports whether only the account that asks, or root,
// could have written the file info describes.
func personsAlone(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || info.Mode()&0o022 != 0 {
		return false
	}
	return stat.Uid == 0 || int(stat.Uid) == os.Geteuid()
}

// personsFolder reports whether only the account that asks, or root,
// could have changed what the folder info describes holds.
func personsFolder(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && onlyTheirs(info.Mode(), int(stat.Uid), int(stat.Gid), os.Geteuid(), os.Getegid())
}

// onlyTheirs reports whether the account of uid and gid, or root, alone
// writes a folder of mode that owner and group have.
//
// The group may write where it is the account's private one, of the
// account's own number: Ubuntu and Fedora give each person such a group
// and a umask of 002, so the folders an installer makes there are
// group-writable and still the person's alone.
func onlyTheirs(mode fs.FileMode, owner, group, uid, gid int) bool {
	if owner != 0 && owner != uid || mode&0o002 != 0 {
		return false
	}
	return mode&0o020 == 0 || owner == uid && group == gid && gid == uid
}
