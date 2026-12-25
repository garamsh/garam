// Package execonce runs a program that can start no other: the kernel refuses every later execution
// in the process it runs in and in all of that one's children, whatever they are told to start.
//
// The refusal is a seccomp filter, which the process sets on itself just before it runs the program.
// A filter cannot count, so it lets one execution through by its argument: the address of the
// program's path, drawn at random for this one call. The address is gone with the memory the program
// replaces, and an unprivileged process reads no filter back.
package execonce

import "errors"

// ErrUnsupported is a system where a program cannot be kept from starting others.
var ErrUnsupported = errors.New("this system does not keep a program from starting others")
