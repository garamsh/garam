package bridge

import (
	"encoding/binary"
	"errors"
	"io"
)

// errPing is a ping of the other side.
var errPing = errors.New("the other side of the bridge pings, which no bridge does")

// The header of a yamux frame, and its types.
const (
	headerSize = 12
	typeData   = 0
	typePing   = 2
)

// pingless is a stream that fails at a ping. yamux holds a goroutine for
// each until its answer is written, so a side that pings and reads
// nothing would have this one hold them without end.
type pingless struct {
	io.ReadWriteCloser
	header [headerSize]byte
	// have is how much of the header is read, and body what is left of the
	// data behind the last one.
	have int
	body uint32
}

func (p *pingless) Read(b []byte) (int, error) {
	n, err := p.ReadWriteCloser.Read(b)
	for rest := b[:n]; len(rest) > 0; {
		if p.body > 0 {
			skip := min(int64(p.body), int64(len(rest)))
			p.body -= uint32(skip) //nolint:gosec // no more than body
			rest = rest[skip:]
			continue
		}
		took := copy(p.header[p.have:], rest)
		p.have, rest = p.have+took, rest[took:]
		if p.have < headerSize {
			break
		}
		p.have = 0
		switch p.header[1] {
		case typePing:
			return 0, errPing
		case typeData:
			p.body = binary.BigEndian.Uint32(p.header[8:])
		}
	}
	return n, err
}
