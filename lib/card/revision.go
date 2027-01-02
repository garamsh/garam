package card

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"slices"
)

// Revision is the SHA-256, in lower-case hex, of what a press of c
// would do and of what the person is shown of it: the kind, the bot's
// words, the buttons, the facts and effect, which is what the keeper
// will do (a target's ID, a version, a hash, the text to send). Each
// part is written after its length, and each list after its count, so
// no two cards are written the same. The context, Multiple and the
// recommendations follow where the card has any, so a card with none is
// written as it was before it could.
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
	recommends := slices.ContainsFunc(c.Choices, func(one Choice) bool { return one.Recommended })
	if c.Context != "" || c.Multiple || recommends {
		flag := func(set bool) {
			if set {
				count(1)
				return
			}
			count(0)
		}
		part(c.Context)
		flag(c.Multiple)
		for _, one := range c.Choices {
			flag(one.Recommended)
		}
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
