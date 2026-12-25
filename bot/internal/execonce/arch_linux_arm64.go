//go:build linux && arm64

package execonce

import "golang.org/x/sys/unix"

const auditArch = unix.AUDIT_ARCH_AARCH64
