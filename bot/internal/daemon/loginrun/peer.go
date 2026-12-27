package loginrun

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

// socketTable is the kernel's list of this computer's IPv4 TCP sockets, with the uid of each.
const socketTable = "/proc/net/tcp"

// errNoSocket is a connection's other end the table does not list.
var errNoSocket = errors.New("the connection's other end is not listed")

// socketUID is the uid of the socket at the other end of the loopback connection from peer to here,
// as table lists it. An IPv4 connection alone is found, and only while it is established.
func socketUID(table string, here, peer netip.AddrPort) (int, error) {
	listed, err := os.ReadFile(table) //nolint:gosec // the kernel's table, or a test's
	if err != nil {
		return 0, err
	}
	theirs, ours := tableAddress(peer), tableAddress(here)
	for _, line := range strings.Split(string(listed), "\n") {
		// sl, local_address, rem_address, st, two queues, two timers, uid.
		fields := strings.Fields(line)
		if len(fields) > 7 && fields[1] == theirs && fields[2] == ours && fields[3] == "01" {
			return strconv.Atoi(fields[7])
		}
	}

	return 0, errNoSocket
}

// tableAddress is an address as the table writes it: the address's bytes read in this computer's order.
func tableAddress(at netip.AddrPort) string {
	address := at.Addr().Unmap()
	if !address.Is4() {
		return ""
	}
	bytes := address.As4()

	return fmt.Sprintf("%08X:%04X", binary.NativeEndian.Uint32(bytes[:]), at.Port())
}
