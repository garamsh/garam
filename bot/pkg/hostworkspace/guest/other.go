//go:build !linux

package guest

import "errors"

var errLinuxOnly = errors.New("the host sandbox runs on Linux alone")

func network([]string) error { return errLinuxOnly }

func serve([]string) error { return errLinuxOnly }

func run([]string) error { return errLinuxOnly }
