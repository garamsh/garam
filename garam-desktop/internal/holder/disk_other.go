//go:build !darwin

package holder

// noBackup does nothing: garam's Linux has no such disk but on macOS.
func noBackup(string) error { return nil }
