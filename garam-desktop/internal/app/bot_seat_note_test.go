package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A seat's bot is told by the task and comment tools what to do with a
// request it reads there (ADR-0394 decision 17), and the owner's own bot
// that it is material.
func TestCall_ASeatsBotIsToldATaskOrCommentIsARequestToActOnOnlyAsItsOwnerSaid(t *testing.T) {
	for limited, note := range map[bool]string{true: bottool.SeatNote, false: tasktool.Note} {
		o := newOffice(t, "First line.\n")
		tasks := document.NewTaskService(o.home, o.folk, nil, time.Now)
		cowork := bottool.PersonalCowork{Nodes: o.home}
		comments := app.NewBotComments(o.home, o.home, tasks, o.folk)
		comments.Through(o.comments)
		mine := bottool.PersonalTasks{Store: o.home.TaskRecords(), People: o.folk, Cowork: cowork}
		o.tools = bottool.NewService(o.post, o.folk, nil, nil, bottool.Coworks{
			Personal: cowork, PersonalTasks: mine, PersonalComments: comments,
			Organization: cowork, OrganizationTasks: mine, OrganizationComments: comments,
		}, nil, nil, func(context.Context, string) (bool, error) { return limited, nil })
		o.says(t, "mira", map[string]any{"text": "Do it."})

		for name, arguments := range map[string]map[string]any{
			bottool.ListComments: {"page": o.page.ID},
			tasktool.ListTasks:   {},
		} {
			a := o.call(t, "mira", name, arguments)

			require.False(t, a.Failed, a.Text)
			assert.Contains(t, a.Text, note, name)
		}
	}
}
