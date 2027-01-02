package linuxsetup

import "golang.org/x/sys/windows"

// FreeAt is the room that is free for this person where path is, for
// Setup.Free.
func FreeAt(path string) (int64, error) {
	at, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var free uint64
	if err := windows.GetDiskFreeSpaceEx(at, &free, nil, nil); err != nil {
		return 0, err
	}
	return int64(free), nil //nolint:gosec // no disk is that large
}
