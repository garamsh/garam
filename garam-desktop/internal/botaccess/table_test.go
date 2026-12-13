package botaccess_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
)

func TestAllows(t *testing.T) {
	targets := []botaccess.Target{botaccess.TargetMailbox, botaccess.TargetChat, botaccess.TargetDocument}
	tests := []struct {
		name    string
		subject botaccess.Subject
		own     bool
		want    bool
	}{
		{"the owner opens another bot", botaccess.SubjectOwner, false, true},
		{"the owner opens its own", botaccess.SubjectOwner, true, true},
		{"a personal bot opens another bot, registered ones included", botaccess.SubjectPersonalBot, false, true},
		{"a personal bot opens its own", botaccess.SubjectPersonalBot, true, true},
		{"a registered bot opens its own", botaccess.SubjectRegisteredBot, true, true},
		{"a registered bot never opens another's, the owner's included", botaccess.SubjectRegisteredBot, false, false},
		{"a bot whose registration ended opens nothing, its own included", botaccess.SubjectEndedBot, true, false},
		{"an unknown subject opens nothing", botaccess.Subject("admin"), true, false},
	}
	for _, tt := range tests {
		for _, target := range targets {
			t.Run(tt.name+" "+string(target), func(t *testing.T) {
				assert.Equal(t, tt.want, botaccess.Allows(tt.subject, botaccess.ActionOpen, target, tt.own))
			})
		}
	}
	assert.False(t, botaccess.Allows(botaccess.SubjectOwner, botaccess.Action("delete"), botaccess.TargetChat, true), "one action only")
	assert.False(t, botaccess.Allows(botaccess.SubjectOwner, botaccess.ActionOpen, botaccess.Target("secrets"), true), "two targets only")
	assert.False(t, botaccess.Allows(botaccess.SubjectOwner, botaccess.ActionOpen, botaccess.Target("workspace"), true),
		"a workspace is no target: nothing on the hub opens one")
}
