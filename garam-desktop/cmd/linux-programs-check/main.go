// Command linux-programs-check holds an image of garam's programs for
// garam's Linux to its release's signed list, with the code the app
// holds it with (ADR-0501), and prints the words the holder adds to the
// kernel's command line. The build and the tests of garam's Linux run it,
// and it is no part of a release.
//
//	linux-programs-check <folder> <version> <architecture> <keys>
package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/garamsh/garam/lib/versions"
)

func main() {
	log.SetFlags(0)
	if err := run(os.Args[1:], os.Stdout); err != nil {
		log.Fatal("linux-programs-check: ", err)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) != 4 {
		return fmt.Errorf("takes <folder> <version> <architecture> <keys>")
	}
	folder, version, architecture := args[0], args[1], args[2]
	keys, err := versions.ReadKeys(args[3])
	if err != nil {
		return err
	}
	list, signed := versions.ProgramsList(architecture)
	raw, err := os.ReadFile(filepath.Join(folder, list)) //nolint:gosec // the caller names the folder
	if err != nil {
		return err
	}
	signatures, err := os.ReadFile(filepath.Join(folder, signed)) //nolint:gosec // the caller names the folder
	if err != nil {
		return err
	}
	if err := versions.CheckNew(raw, signatures, keys, time.Now()); err != nil {
		return err
	}
	programs, err := versions.ParsePrograms(raw, version, architecture)
	if err != nil {
		return err
	}
	image, err := os.Open(filepath.Join(folder, programs.Image.Name)) //nolint:gosec // its name is the version's
	if err != nil {
		return err
	}
	defer func() { _ = image.Close() }()
	if err := programs.CheckImage(image); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, programs.KernelWords())
	return err
}
