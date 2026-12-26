package card

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
)

// Revision is the SHA-256, in lower-case hex, of what a press of c
// would do and of what the person is shown of it: the kind, the bot's
// words, the buttons, the facts and effect, which is what the keeper
// will do (a target's ID, a version, a hash, the text to send). Each
// part is written after its length, and each list after its count, so
// no two cards are written the same.
func Revision(c Card, effect []byte) string {
	var b []byte
	count := func(n int) { b = binary.BigEndian.AppendUint64(b, uint64(n)) }
	part := func(s string) {
		count(len(s))
		b = append(b, s...)
	}
	part(string(c.Kind))
	part(c.Message)
	count(len(c.Choices))
	for _, one := range c.Choices {
		part(one.Const)
		part(one.Title)
		part(one.Note)
	}
	count(len(c.Facts))
	for _, one := range c.Facts {
		part(one.Name)
		part(one.Value)
		part(one.Of)
	}
	part(string(effect))
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
