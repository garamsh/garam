package hubtool_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
)

// The instructions name these tools by words of their own, since tasktool cannot import them.
func TestInstructions_NameTheToolsAsTheyAreNamedHere(t *testing.T) {
	text := tasktool.Instructions(tasktool.Identity{}, []string{
		hubtool.ListSkills, hubtool.ReadSkill, tasktool.GiveTask,
		hubtool.AskInChat, hubtool.SendMail, hubtool.CreatePage,
	})

	for _, said := range []string{
		"ask with " + hubtool.AskInChat, "them, " + hubtool.SendMail, "page (" + hubtool.CreatePage,
	} {
		assert.Contains(t, text, said)
	}
}
