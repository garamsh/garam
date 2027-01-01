// Command workspacefile is the guest helper of the Pod and container workspace providers:
// "workspacefile read <path>" writes the file to stdout, "workspacefile read <path> <limit>" does so
// following no link and failing past limit bytes (interface 3's READ-1), "workspacefile write <path>" replaces the
// file with stdin, "workspacefile install <dir>" copies the helper into dir, and "workspacefile dial
// <port>" joins stdin and stdout to a TCP port on the workspace's loopback. The provider runs it in
// the workspace through exec, so no image has to carry a shell or cat for the file calls
// (interface 3, FILE-1), and a workspace with no network is still dialled (DIAL-1). "workspacefile
// guard <policy> ..." and "workspacefile block <policy> ..." install a filter in the network
// namespace they run in, which needs CAP_NET_ADMIN there and so is never the workspace itself: guard
// then holds the namespace open, and block ends. A policy is "refuse <prefix>...", which refuses
// those IPv4 prefixes, or "permit <resolvers> <rule>...", which permits each rule's prefix over its
// protocol and ports, and a DNS query to the resolvers on port 53, and refuses everything else
// (interface 3's NET-1). A rule is "<prefix>/<protocol>[/<ports>]". "workspacefile end" ends every
// process of the computer but its first (ADR 0153 decision 12).
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/garamsh/garam/bot/internal/runleft"
	"github.com/garamsh/garam/bot/pkg/guestfile"
)

// The exit codes a caller reads. Any other failure exits 1.
const (
	exitFailure      = 1
	exitFileNotFound = 3
	exitLink         = 4
	exitUnsupported  = 5
	exitTooLarge     = 6
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, in io.Reader, out, errOut io.Writer) int {
	filters := len(args) > 0 && (args[0] == "guard" || args[0] == "block")
	bounded := len(args) == 3 && args[0] == "read"
	if len(args) == 1 && args[0] == "end" {
		if err := runleft.EndOthers(); err != nil {
			fmt.Fprintln(errOut, err)
			return exitFailure
		}
		return 0
	}
	if len(args) != 2 && !filters && !bounded {
		fmt.Fprintln(errOut, "usage: workspacefile read <path> [<limit>] | write <path> | install <dir> | end | dial <port> | guard <policy> ... | block <policy> ...")
		return exitFailure
	}
	var err error
	switch args[0] {
	case "guard":
		err = guard(args[1:])
	case "block":
		err = block(args[1:])
	case "read":
		err = readFile(args[1:], out)
	case "write":
		err = guestfile.Write(args[1], in)
	case "install":
		err = install(args[1])
	case "dial":
		err = dial(args[1], in, out)
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}
	if err == nil {
		return 0
	}
	fmt.Fprintln(errOut, err)
	if errors.Is(err, fs.ErrNotExist) && args[0] == "read" {
		return exitFileNotFound
	}
	if errors.Is(err, guestfile.ErrLink) {
		return exitLink
	}
	if errors.Is(err, guestfile.ErrTooLarge) {
		return exitTooLarge
	}
	if errors.Is(err, guestfile.ErrUnsupported) {
		return exitUnsupported
	}

	return exitFailure
}

// readFile reads args[0], whole, or with a limit args[1], at most that many bytes and through no link.
func readFile(args []string, out io.Writer) error {
	path := args[0]
	if len(args) == 2 {
		limit, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || limit <= 0 {
			return fmt.Errorf("limit %q is not a number above zero", args[1])
		}

		return guestfile.Read(path, limit, out)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(out, f)

	return err
}

// install copies this executable into dir under its own name.
func install(dir string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	src, err := os.Open(self)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(filepath.Join(dir, filepath.Base(self)), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return err
	}

	return dst.Close()
}
