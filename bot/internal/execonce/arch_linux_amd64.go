//go:build linux && amd64

package execonce

import "golang.org/x/sys/unix"

const auditArch = unix.AUDIT_ARCH_X86_64
