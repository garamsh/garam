//go:build !(darwin && cgo)

// Command garam-linux-holder runs on a Mac alone.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "garam-linux-holder: it runs on a Mac alone")
	os.Exit(1)
}
