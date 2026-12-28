package remote

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	format "github.com/garamsh/garam/lib/remote"
)

func TestBared_LeavesOutTheButtonsOfACardThatDoesNotFitBesideItsMessage(t *testing.T) {
	page := func(note int) format.ChatPageData {
		return format.ChatPageData{Items: []format.Item{{Card: &format.WaitingEntry{
			ID: "c", Here: true, Buttons: []format.Button{{Const: "0", Note: strings.Repeat("n", note)}},
		}}}}
	}

	whole, over := page(10), page(70000)

	assert.Equal(t, whole, bared(whole))
	bare := bared(over).Items[0].Card
	assert.Empty(t, bare.Buttons)
	assert.False(t, bare.Here)
	assert.True(t, fits(bared(over)))
	assert.True(t, over.Items[0].Card.Here, "the card it was given is left as it was")
}
