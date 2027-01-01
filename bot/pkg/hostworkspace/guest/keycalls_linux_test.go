package guest

import (
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/bpf"
	"golang.org/x/sys/unix"
)

// answer is what the filter answers a call of number made as a program of arch.
func answer(t *testing.T, open bool, arch, number uint32, argument ...uint32) uint32 {
	t.Helper()
	raw, err := refusedCalls(open)
	require.NoError(t, err)
	program, whole := bpf.Disassemble(raw)
	require.True(t, whole)
	vm, err := bpf.NewVM(program)
	require.NoError(t, err)
	// The machine reads words as a packet's, most significant byte first; the kernel gives a filter its own.
	data := make([]byte, 64)
	binary.BigEndian.PutUint32(data[callNumber:], number)
	binary.BigEndian.PutUint32(data[callArch:], arch)
	// Each argument is 8 bytes, the low half first.
	for i, a := range argument {
		binary.BigEndian.PutUint32(data[callArgument+8*i:], a)
	}
	got, err := vm.Run(data)
	require.NoError(t, err)

	return uint32(got) //nolint:gosec // a filter's answer is 32 bits
}

func TestRefusedCalls_RefusesTheKeyCallsThroughEveryABIAndNoOther(t *testing.T) {
	const refused = unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)
	for name, abi := range map[string]struct {
		arch                         uint32
		addKey, requestKey, keyctl   uint32
		before, after, read, highest uint32
	}{
		"x86-64": {unix.AUDIT_ARCH_X86_64, 248, 249, 250, 247, 251, 0, 471},
		"x32":    {unix.AUDIT_ARCH_X86_64, x32Call | 248, x32Call | 249, x32Call | 250, x32Call | 247, x32Call | 251, x32Call, x32Call | 547},
		"i386":   {unix.AUDIT_ARCH_I386, 286, 287, 288, 285, 289, 3, 471},
		"arm64":  {unix.AUDIT_ARCH_AARCH64, 217, 218, 219, 216, 220, 63, 471},
		"arm":    {unix.AUDIT_ARCH_ARM, 309, 310, 311, 308, 312, 3, 0xf0005},
	} {
		t.Run(name, func(t *testing.T) {
			for _, number := range []uint32{abi.addKey, abi.requestKey, abi.keyctl} {
				assert.Equal(t, refused, answer(t, false, abi.arch, number), "call %d", number)
			}
			for _, number := range []uint32{abi.before, abi.after, abi.read, abi.highest} {
				assert.Equal(t, uint32(unix.SECCOMP_RET_ALLOW), answer(t, false, abi.arch, number), "call %d", number)
			}
		})
	}
	assert.Equal(t, refused, answer(t, false, unix.AUDIT_ARCH_RISCV64, 63), "a call of an architecture the filter does not know")
}

func TestRefusedCalls_RefusesIOUringThroughEveryABIWhateverIsLeftOpen(t *testing.T) {
	const refused = unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)
	for name, arch := range map[string]uint32{
		"x86-64": unix.AUDIT_ARCH_X86_64, "i386": unix.AUDIT_ARCH_I386,
		"arm64": unix.AUDIT_ARCH_AARCH64, "arm": unix.AUDIT_ARCH_ARM,
	} {
		t.Run(name, func(t *testing.T) {
			for _, open := range []bool{false, true} {
				for _, number := range []uint32{425, 426, 427} {
					assert.Equal(t, refused, answer(t, open, arch, number), "call %d, key calls open %t", number, open)
				}
				for _, number := range []uint32{424, 428} {
					assert.Equal(t, uint32(unix.SECCOMP_RET_ALLOW), answer(t, open, arch, number), "call %d", number)
				}
			}
		})
	}
	assert.Equal(t, refused, answer(t, false, unix.AUDIT_ARCH_X86_64, x32Call|425), "x32")
	assert.Equal(t, uint32(unix.SECCOMP_RET_ALLOW), answer(t, true, unix.AUDIT_ARCH_X86_64, 250), "a key call left open")
}

func TestRefusedCalls_RefusesAVsockThroughEveryABI(t *testing.T) {
	const (
		noFamily = unix.SECCOMP_RET_ERRNO | uint32(unix.EAFNOSUPPORT)
		allowed  = uint32(unix.SECCOMP_RET_ALLOW)
	)
	for name, abi := range map[string]struct{ arch, socket uint32 }{
		"x86-64": {unix.AUDIT_ARCH_X86_64, 41}, "x32": {unix.AUDIT_ARCH_X86_64, x32Call | 41},
		"i386": {unix.AUDIT_ARCH_I386, 359}, "arm64": {unix.AUDIT_ARCH_AARCH64, 198}, "arm": {unix.AUDIT_ARCH_ARM, 281},
	} {
		t.Run(name, func(t *testing.T) {
			for _, open := range []bool{false, true} {
				assert.Equal(t, noFamily, answer(t, open, abi.arch, abi.socket, unix.AF_VSOCK))
				for _, family := range []uint32{unix.AF_UNIX, unix.AF_INET, unix.AF_INET6, unix.AF_NETLINK} {
					assert.Equal(t, allowed, answer(t, open, abi.arch, abi.socket, family), "family %d", family)
				}
			}
		})
	}
}

func TestRefusedCalls_RefusesAWaitThatCannotBeFrozenThroughEveryABI(t *testing.T) {
	const (
		invalid = unix.SECCOMP_RET_ERRNO | uint32(unix.EINVAL)
		allowed = uint32(unix.SECCOMP_RET_ALLOW)
		filter  = unix.SECCOMP_SET_MODE_FILTER
		wait    = unix.SECCOMP_FILTER_FLAG_WAIT_KILLABLE_RECV
		listen  = unix.SECCOMP_FILTER_FLAG_NEW_LISTENER
	)
	for name, abi := range map[string]struct{ arch, seccomp uint32 }{
		"x86-64": {unix.AUDIT_ARCH_X86_64, 317}, "x32": {unix.AUDIT_ARCH_X86_64, x32Call | 317},
		"i386": {unix.AUDIT_ARCH_I386, 354}, "arm64": {unix.AUDIT_ARCH_AARCH64, 277}, "arm": {unix.AUDIT_ARCH_ARM, 383},
	} {
		t.Run(name, func(t *testing.T) {
			for _, open := range []bool{false, true} {
				for _, flags := range []uint32{wait, wait | listen, wait | listen | unix.SECCOMP_FILTER_FLAG_TSYNC} {
					assert.Equal(t, invalid, answer(t, open, abi.arch, abi.seccomp, filter, flags), "flags %#x", flags)
				}
				for _, flags := range []uint32{0, unix.SECCOMP_FILTER_FLAG_TSYNC, listen, unix.SECCOMP_FILTER_FLAG_LOG} {
					assert.Equal(t, allowed, answer(t, open, abi.arch, abi.seccomp, filter, flags), "flags %#x", flags)
				}
			}
		})
	}
}

func TestRefusedCalls_RefusesEverySocketcall(t *testing.T) {
	for _, open := range []bool{false, true} {
		assert.Equal(t, unix.SECCOMP_RET_ERRNO|uint32(unix.EPERM), answer(t, open, unix.AUDIT_ARCH_I386, 102))
	}
}

func TestWithoutSessionKeyring_StartsASandboxOnlyWhereThereIsNoneToHave(t *testing.T) {
	for _, err := range []error{nil, unix.ENOSYS, unix.EDQUOT} {
		require.NoError(t, withoutSessionKeyring(err), "%v", err)
	}
	for _, err := range []error{unix.EPERM, unix.EACCES, unix.ENOMEM, unix.EINVAL} {
		require.ErrorIs(t, withoutSessionKeyring(err), err)
	}
}
