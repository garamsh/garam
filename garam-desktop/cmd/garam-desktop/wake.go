package main

import (
	"context"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/product"
	"github.com/garamsh/garam/lib/errorx"
)

// waker is the product.Waker of the hub's messages: a move's wake is
// the actor's chat to the next owner (ADR-0219 decision 15).
type waker struct {
	messages message.Service
}

func (w waker) Wake(ctx context.Context, wake product.Wake) (product.Woken, error) {
	woken, err := w.messages.Wake(ctx, message.Wake{
		ID: wake.ID, Actor: wake.Actor, Task: wake.Task, From: wake.From, To: wake.To,
		Item: wake.Item, Text: wake.Text,
	})
	if err != nil {
		return "", err
	}
	switch woken {
	case message.WokenTask:
		return product.WokenTask, nil
	case message.WokenNotified:
		return product.WokenNotified, nil
	case message.WokenHeld:
		return product.WokenHeld, nil
	case message.WokenDenied:
		return product.WokenDenied, nil
	case message.WokenNobody:
		return product.WokenNobody, nil
	}
	return "", errorx.New(errorx.KindInternal, fmt.Sprintf("the wake came to %q", woken))
}

// titles names a handed item by its title in products.
func titles(products product.Service) app.Titles {
	return func(ctx context.Context, id string) (string, error) {
		item, _, err := products.Item(ctx, id)
		return item.Title, err
	}
}
