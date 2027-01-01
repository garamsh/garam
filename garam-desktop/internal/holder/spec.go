package holder

// The names by which the Linux finds the disk of garam's programs and the
// two that are the person's (packaging/linux-system/README.md). The system
// has none: it is the first disk.
const (
	programsDisk = "garam-programs"
	workDisk     = "garam-work"
	loginsDisk   = "garam-logins"
)

// Spec is the machine of one Linux.
type Spec struct {
	// Kernel, Initrd and CommandLine start the system that System is the
	// disk of, which the Linux cannot write.
	Kernel, Initrd, CommandLine, System string
	// Programs is the image of garam's programs, which the Linux cannot
	// write either (ADR-0501).
	Programs string
	// Work and Logins are the disks of the bots' work and of the engines'
	// logins.
	Work, Logins string
	// Memory is the most the Linux has, in bytes, and CPUs how many
	// processors.
	Memory uint64
	CPUs   int
	// Console takes what the Linux writes before its own log runs. nil has
	// it lost.
	Console *Console
}

// mebibyte is what a machine's memory is counted in.
const mebibyte = 1 << 20

// MemoryOf is the most memory the Linux has on a PC with total bytes:
// half of it, which is all that the bots may have together, and 1 GiB for
// the Linux itself (ADR-0477 decision 32).
func MemoryOf(total uint64) uint64 {
	return (total/2 + 1<<30) / mebibyte * mebibyte
}
