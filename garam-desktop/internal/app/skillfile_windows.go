package app

import "os"

// openPicked opens the file the person picked. No link is followed: what
// is opened is to be the file of that name.
func openPicked(file string) (*os.File, error) {
	named, err := os.Lstat(file)
	if err != nil || !named.Mode().IsRegular() {
		return nil, errFileRead
	}
	f, err := os.Open(file) //nolint:gosec // the person picked it
	if err != nil {
		return nil, errFileRead
	}
	if opened, err := f.Stat(); err != nil || !os.SameFile(named, opened) {
		_ = f.Close()
		return nil, errFileRead
	}
	return f, nil
}
