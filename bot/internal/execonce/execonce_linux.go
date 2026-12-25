//go:build linux && (amd64 || arm64)

package execonce

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// foreignCalls begins the numbers of the x32 calls, which come with amd64's own architecture and are a
// second way to each of its calls. No other architecture has numbers that high.
const foreignCalls = 0x40000000

// Offsets in the kernel's struct seccomp_data. Both architectures are little-endian.
const (
	dataCall = 0
	dataArch = 4
	dataArgs = 16
)

// filter lets a process run the program whose path is at the address once, and is refused every other
// execution with EPERM. A call of another architecture, whose numbers mean other things, is refused too.
func filter(once uintptr) []unix.SockFilter {
	load := func(at uint32) unix.SockFilter {
		return unix.SockFilter{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: at}
	}
	// is goes on by yes instructions where the loaded word is k, and by no where not.
	is := func(k uint32, yes, no uint8) unix.SockFilter {
		return unix.SockFilter{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, K: k, Jt: yes, Jf: no}
	}
	answer := func(k uint32) unix.SockFilter {
		return unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: k}
	}
	const path = dataArgs + 8 // execveat's second argument

	return []unix.SockFilter{
		load(dataArch),
		is(auditArch, 0, 9),
		load(dataCall),
		{Code: unix.BPF_JMP | unix.BPF_JGE | unix.BPF_K, K: foreignCalls, Jt: 7},
		is(unix.SYS_EXECVE, 6, 0),
		is(unix.SYS_EXECVEAT, 0, 4),
		load(path),
		is(uint32(once), 0, 3), //nolint:gosec // the word's low half
		load(path + 4),
		is(uint32(uint64(once)>>32), 0, 1), //nolint:gosec // its high half
		answer(unix.SECCOMP_RET_ALLOW),
		answer(unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)),
	}
}

// Exec replaces the calling process with the program, looked up on PATH as a command is, with argv and
// env, and keeps it and all it starts from executing anything. It returns only with an error.
func Exec(program string, argv, env []string) error {
	path, err := exec.LookPath(program)
	if err != nil {
		return err
	}
	raw := append([]byte(path), 0)
	at, err := somewhere(raw)
	if err != nil {
		return fmt.Errorf("place the program's path: %w", err)
	}
	args, err := syscall.SlicePtrFromStrings(argv)
	if err != nil {
		return err
	}
	environment, err := syscall.SlicePtrFromStrings(env)
	if err != nil {
		return err
	}
	// The filter is the thread's that sets it, and the program is run by the same.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("give up new privileges: %w", err)
	}
	rules := filter(at)
	set := unix.SockFprog{Len: uint16(len(rules)), Filter: &rules[0]}
	if err := unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&set)), 0, 0); err != nil {
		return fmt.Errorf("set the filter: %w", err)
	}
	cwd := unix.AT_FDCWD
	_, _, errno := unix.RawSyscall6(unix.SYS_EXECVEAT, uintptr(cwd), at, uintptr(unsafe.Pointer(&args[0])), uintptr(unsafe.Pointer(&environment[0])), 0, 0)

	return fmt.Errorf("run %s: %w", path, errno)
}

// somewhere writes raw at an address of its own, drawn at random from those a process may map.
func somewhere(raw []byte) (uintptr, error) {
	page := uint64(unix.Getpagesize()) //nolint:gosec // it is positive
	size := (uint64(len(raw))/page + 1) * page
	for range 16 {
		var drawn [8]byte
		if _, err := rand.Read(drawn[:]); err != nil {
			return 0, err
		}
		n := binary.LittleEndian.Uint64(drawn[:])
		hint := (n%(1<<46) + 1<<32) &^ (page - 1)
		at, err := unix.MmapPtr(-1, 0, unsafe.Add(nil, hint), uintptr(size), unix.PROT_READ|unix.PROT_WRITE,
			unix.MAP_PRIVATE|unix.MAP_ANONYMOUS|unix.MAP_FIXED_NOREPLACE)
		if errors.Is(err, unix.EEXIST) || errors.Is(err, unix.ENOMEM) {
			continue
		}
		if err != nil {
			return 0, err
		}
		copy(unsafe.Slice((*byte)(at), len(raw)), raw)

		return uintptr(at), nil
	}

	return 0, unix.ENOMEM
}
