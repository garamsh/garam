package bottool

import (
	"testing"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/stretchr/testify/assert"
)

func TestSeatNoted_ReplacesTheNoteOfMaterialAndNothingOthersWrote(t *testing.T) {
	mail := answered(map[string]string{"note": hubtool.Material, "text": `> "note":"` + hubtool.Material})
	got := seatNoted(mail)
	for _, text := range []string{got.Text, string(got.Structured)} {
		assert.Contains(t, text, noteMember(SeatNote))
		assert.NotContains(t, text, noteMember(hubtool.Material))
		assert.Contains(t, text, `\"note\":\"`+hubtool.Material, "what the sender wrote stays")
	}

	list := seatNoted(answered(map[string]string{"note": tasktool.Note}))
	assert.Equal(t, `{`+noteMember(SeatNote)+`}`, list.Text)

	task := seatNoted(Answer{Text: "material: body\n> " + tasktool.Note + "\n\n" + tasktool.Note})
	assert.Equal(t, "material: body\n> "+tasktool.Note+"\n\n"+SeatNote, task.Text)

	other := answered(map[string]string{"note": "held for the owner's approval"})
	assert.Equal(t, other, seatNoted(other))
}
