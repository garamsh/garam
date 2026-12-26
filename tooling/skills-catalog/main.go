// Command skills-catalog builds and checks garam's list of public
// skills (ADR-0431 decision 6).
//
//	skills-catalog build <folder> <file>
//	skills-catalog check <folder> <the folder as it was>
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/garamsh/garam/tooling/skills-catalog/catalog"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "skills-catalog:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	usage := errors.New("takes build <folder> <file>, or check <folder> <folder as it was>")
	if len(args) != 3 {
		return usage
	}
	switch args[0] {
	case "build":
		built, err := catalog.Build(args[1])
		if err != nil {
			return err
		}
		return os.WriteFile(args[2], built, 0o644)
	case "check":
		return catalog.Check(args[1], args[2])
	}
	return usage
}
