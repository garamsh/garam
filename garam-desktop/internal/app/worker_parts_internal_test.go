package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

func TestWorkerLeads_Held(t *testing.T) {
	at := time.Date(2027, 1, 2, 15, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		on    bool
		bots  []place.Bot
		spent bool
		why   worker.Why
		until time.Time
	}{
		{name: "nothing holds them", bots: []place.Bot{{Name: "scout"}}},
		{name: "the stop switch", on: true, bots: []place.Bot{{Name: "scout"}}, why: worker.WhyStopSwitch},
		{name: "a stopped lead", bots: []place.Bot{{Name: "scout", Stopped: true}}, why: worker.WhyLeadStopped},
		{name: "a lead stopping", bots: []place.Bot{{Name: "scout", Stopping: true}}, why: worker.WhyLeadStopped},
		{name: "a lead that is gone", why: worker.WhyLeadStopped},
		{name: "a spent key", bots: []place.Bot{{Name: "scout"}}, spent: true,
			why: worker.WhyUsageLimit, until: time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			leads := workerLeads{
				bots: func(context.Context) ([]place.Bot, error) { return test.bots, nil },
				switched: func(context.Context) (message.StopSwitch, error) {
					return message.StopSwitch{On: test.on}, nil
				},
				spent: func(context.Context) (map[string]bool, error) {
					return map[string]bool{"scout": test.spent}, nil
				},
				now: func() time.Time { return at },
			}
			why, until, err := leads.Held(t.Context(), "scout")
			require.NoError(t, err)
			assert.Equal(t, test.why, why)
			assert.Equal(t, test.until, until)
		})
	}
}

func TestWorkerLeads_WhatCannotBeReadBeginsNothing(t *testing.T) {
	off := errors.New("it cannot be read")
	for _, unread := range []string{"the stop switch", "the bots", "the keys' use"} {
		t.Run(unread, func(t *testing.T) {
			read := func(what string) error {
				if what == unread {
					return off
				}
				return nil
			}
			leads := workerLeads{
				bots: func(context.Context) ([]place.Bot, error) {
					return []place.Bot{{Name: "scout"}}, read("the bots")
				},
				switched: func(context.Context) (message.StopSwitch, error) {
					return message.StopSwitch{}, read("the stop switch")
				},
				spent: func(context.Context) (map[string]bool, error) { return nil, read("the keys' use") },
			}
			_, _, err := leads.Held(t.Context(), "scout")
			assert.ErrorIs(t, err, off)
		})
	}
}
