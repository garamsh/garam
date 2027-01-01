package guest

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"golang.org/x/net/bpf"
	"golang.org/x/sys/unix"
)

// abis are each architecture an amd64 or arm64 kernel runs programs of, with the numbers it counts some calls
// by. addKey is add_key's, which request_key and keyctl follow. socketcall is i386's, zero where there is none.
var abis = []struct{ arch, addKey, socket, socketcall, seccomp uint32 }{
	{arch: unix.AUDIT_ARCH_X86_64, addKey: 248, socket: 41, seccomp: 317},
	{arch: unix.AUDIT_ARCH_I386, addKey: 286, socket: 359, socketcall: 102, seccomp: 354},
	{arch: unix.AUDIT_ARCH_AARCH64, addKey: 217, socket: 198, seccomp: 277},
	{arch: unix.AUDIT_ARCH_ARM, addKey: 309, socket: 281, seccomp: 383},
}

// ioUringCall is io_uring_setup, which io_uring_enter and io_uring_register follow, with the same numbers on
// each of those architectures.
const ioUringCall = unix.SYS_IO_URING_SETUP

// x32Call is the bit that marks a system call of the x32 ABI, whose architecture is x86-64's.
const x32Call = 0x40000000

// Where the kernel puts a call's number, architecture and first two arguments' low halves, on a little-endian
// machine, in what it gives a filter (struct seccomp_data).
const (
	callNumber         = 0
	callArch           = 4
	callArgument       = 16
	callSecondArgument = 24
)

// refusedCalls is the seccomp filter of a workspace, the same through every ABI: it refuses io_uring and, unless
// openKeyCalls, the kernel's key service with EPERM, and a vsock with EAFNOSUPPORT, and lets every other call
// pass. It refuses every i386 socketcall with EPERM. A call of an architecture it does not know is refused.
//
// A workspace may install no wait that keeps the PC from suspending: seccomp with
// SECCOMP_FILTER_FLAG_WAIT_KILLABLE_RECV, a wait the kernel cannot freeze, is answered EINVAL, as a kernel
// without the flag answers it.
func refusedCalls(openKeyCalls bool) ([]bpf.RawInstruction, error) {
	refuse := bpf.RetConstant{Val: unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)}
	noFamily := bpf.RetConstant{Val: unix.SECCOMP_RET_ERRNO | uint32(unix.EAFNOSUPPORT)}
	allow := bpf.RetConstant{Val: unix.SECCOMP_RET_ALLOW}
	noFlag := bpf.RetConstant{Val: unix.SECCOMP_RET_ERRNO | uint32(unix.EINVAL)}
	argument := bpf.LoadAbsolute{Off: callArgument, Size: 4}
	flags := bpf.LoadAbsolute{Off: callSecondArgument, Size: 4}
	var program []bpf.Instruction
	for _, abi := range abis {
		block := []bpf.Instruction{bpf.LoadAbsolute{Off: callNumber, Size: 4}}
		if abi.arch == unix.AUDIT_ARCH_X86_64 {
			block = append(block, bpf.ALUOpConstant{Op: bpf.ALUOpAnd, Val: ^uint32(x32Call)})
		}
		firsts := []uint32{ioUringCall}
		if !openKeyCalls {
			firsts = append(firsts, abi.addKey)
		}
		for _, first := range firsts {
			block = append(block,
				bpf.JumpIf{Cond: bpf.JumpLessThan, Val: first, SkipTrue: 2},
				bpf.JumpIf{Cond: bpf.JumpGreaterThan, Val: first + 2, SkipTrue: 1},
				refuse,
			)
		}
		if abi.socketcall != 0 {
			block = append(block,
				bpf.JumpIf{Cond: bpf.JumpNotEqual, Val: abi.socketcall, SkipTrue: 1},
				refuse,
			)
		}
		block = append(block,
			bpf.JumpIf{Cond: bpf.JumpNotEqual, Val: abi.seccomp, SkipTrue: 4},
			flags,
			bpf.JumpIf{Cond: bpf.JumpBitsNotSet, Val: unix.SECCOMP_FILTER_FLAG_WAIT_KILLABLE_RECV, SkipTrue: 1},
			noFlag,
			allow,
			bpf.JumpIf{Cond: bpf.JumpNotEqual, Val: abi.socket, SkipTrue: 3},
			argument,
			bpf.JumpIf{Cond: bpf.JumpNotEqual, Val: unix.AF_VSOCK, SkipTrue: 1},
			noFamily,
			allow,
		)
		program = append(program,
			bpf.LoadAbsolute{Off: callArch, Size: 4},
			bpf.JumpIf{Cond: bpf.JumpNotEqual, Val: abi.arch, SkipTrue: uint8(len(block))}, //nolint:gosec // a block is a few instructions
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
