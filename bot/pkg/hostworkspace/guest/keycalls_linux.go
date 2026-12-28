package guest

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"golang.org/x/net/bpf"
	"golang.org/x/sys/unix"
)

// keyCalls are add_key, request_key and keyctl, which have numbers in a row in that order, as each
// architecture an amd64 or arm64 kernel runs programs of counts them. first is add_key's.
var keyCalls = []struct{ arch, first uint32 }{
	{unix.AUDIT_ARCH_X86_64, 248},
	{unix.AUDIT_ARCH_I386, 286},
	{unix.AUDIT_ARCH_AARCH64, 217},
	{unix.AUDIT_ARCH_ARM, 309},
}

// ioUringCall is io_uring_setup, which io_uring_enter and io_uring_register follow, with the same numbers on
// each of those architectures. What a ring is asked for, such as a socket, is no system call a filter sees.
const ioUringCall = unix.SYS_IO_URING_SETUP

// x32Call is the bit that marks a system call of the x32 ABI, whose architecture is x86-64's.
const x32Call = 0x40000000

// Where the kernel puts a call's number and architecture in what it gives a filter (struct seccomp_data).
const (
	callNumber = 0
	callArch   = 4
)

// refusedCalls is the seccomp filter that answers a workspace's calls to io_uring, and to the kernel's key
// service unless openKeyCalls, with EPERM, whichever ABI they are made through, and lets every other call pass.
// A call of an architecture it does not know is refused.
func refusedCalls(openKeyCalls bool) ([]bpf.RawInstruction, error) {
	refuse := bpf.RetConstant{Val: unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)}
	var program []bpf.Instruction
	for _, calls := range keyCalls {
		block := []bpf.Instruction{bpf.LoadAbsolute{Off: callNumber, Size: 4}}
		if calls.arch == unix.AUDIT_ARCH_X86_64 {
			block = append(block, bpf.ALUOpConstant{Op: bpf.ALUOpAnd, Val: ^uint32(x32Call)})
		}
		firsts := []uint32{ioUringCall}
		if !openKeyCalls {
			firsts = append(firsts, calls.first)
		}
		for _, first := range firsts {
			block = append(block,
				bpf.JumpIf{Cond: bpf.JumpLessThan, Val: first, SkipTrue: 2},
				bpf.JumpIf{Cond: bpf.JumpGreaterThan, Val: first + 2, SkipTrue: 1},
				refuse,
			)
		}
		block = append(block, bpf.RetConstant{Val: unix.SECCOMP_RET_ALLOW})
		program = append(program,
			bpf.LoadAbsolute{Off: callArch, Size: 4},
			bpf.JumpIf{Cond: bpf.JumpNotEqual, Val: calls.arch, SkipTrue: uint8(len(block))}, //nolint:gosec // a block is a few instructions
		)
		program = append(program, block...)
	}

	return bpf.Assemble(append(program, refuse))
}

// callFilter is a file in memory of the filter as bubblewrap's --seccomp reads it, which the program the
// helper replaces itself with inherits.
func callFilter(openKeyCalls bool) (int, error) {
	filter, err := refusedCalls(openKeyCalls)
	if err != nil {
		return 0, err
	}
	raw, err := binary.Append(nil, binary.NativeEndian, filter)
	if err != nil {
		return 0, err
	}
	fd, err := unix.MemfdCreate("seccomp", 0)
	if err != nil {
		return 0, fmt.Errorf("make the filter's file: %w", err)
	}
	if _, err := unix.Write(fd, raw); err != nil {
		return 0, fmt.Errorf("write the filter: %w", err)
	}
	if _, err := unix.Seek(fd, 0, io.SeekStart); err != nil {
		return 0, fmt.Errorf("write the filter: %w", err)
	}

	return fd, nil
}

// newSessionKeyring gives the calling thread an empty session keyring of its own, which what it runs has too.
func newSessionKeyring() error {
	_, err := unix.KeyctlInt(unix.KEYCTL_JOIN_SESSION_KEYRING, 0, 0, 0, 0)

	return withoutSessionKeyring(err)
}

// withoutSessionKeyring answers what stops a sandbox whose session keyring could not be made for err, nil where it
// starts without: a kernel without the key service has none to give, and an account at its limit of keys, which many
// Bots at once may reach, gets no more. The filter refuses the key calls in each.
func withoutSessionKeyring(err error) error {
	if err == nil || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EDQUOT) {
		return nil
	}

	return fmt.Errorf("make a session keyring: %w", err)
}
