package holder

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMemoryOf_IsHalfThePCsAndOneGiB(t *testing.T) {
	const gib = 1 << 30
	for total, want := range map[uint64]uint64{8 * gib: 5 * gib, 16 * gib: 9 * gib, 32 * gib: 17 * gib} {
		assert.Equal(t, want, MemoryOf(total))
	}
	assert.Zero(t, MemoryOf(8*gib+12345)%mebibyte, "a machine takes whole mebibytes")
}
