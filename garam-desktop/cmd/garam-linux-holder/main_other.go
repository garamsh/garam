//go:build !(darwin && cgo) && !windows

// Command garam-linux-holder runs on a Mac or a Windows PC alone.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "garam-linux-holder: it runs on a Mac or a Windows PC alone")
	os.Exit(1)
}
