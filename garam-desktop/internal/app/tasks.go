package app

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// tasksOf is the personal Cowork's tasks over its pages (ADR-0377
// decision 18), nil on a PC that keeps no Cowork.
func tasksOf(pages document.TaskPages, participants document.Participants, messages message.Repository,
	now func() time.Time,
) *document.TaskService {
	if pages == nil {
		return nil
	}
	return document.NewTaskService(pages, participants, chatOrigins{messages}, now)
}

// chatOrigins says whether a participant may read a message of the hub
// a task is made from: one they sent or received.
type chatOrigins struct{ messages message.Repository }

// ReadsChat implements document.TaskOrigins.
func (o chatOrigins) ReadsChat(ctx context.Context, who, id string) (bool, error) {
	m, err := o.messages.Message(ctx, id)
	if errors.Is(err, message.ErrUnknown) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return m.Sender == who || m.Recipient == who, nil
}
