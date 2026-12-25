//go:build !(linux && (amd64 || arm64))

package execonce

// Exec is ErrUnsupported.
func Exec(string, []string, []string) error { return ErrUnsupported }
