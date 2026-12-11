package app

import (
	"context"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/product"
	"github.com/garamsh/garam/lib/errorx"
)

// Waker is the product.Waker of the hub's messages: a move's wake is
// the actor's chat to the next owner (ADR-0219 decision 15).
type Waker struct {
	Messages message.Service
}

// Wake implements product.Waker.
func (w Waker) Wake(ctx context.Context, wake product.Wake) (product.Woken, error) {
	woken, err := w.Messages.Wake(ctx, message.Wake{
		ID: wake.ID, Actor: wake.Actor, Task: wake.Task, From: wake.From, To: wake.To,
		Item: wake.Item, Text: wake.Text,
	})
	if err != nil {
		return "", err
	}
	return productWoken(woken)
}

// Acts implements product.Waker: an actor moves an item from the task
// it has in hand, as it sends.
func (w Waker) Acts(ctx context.Context, actor, task string) error {
	return w.Messages.InHand(ctx, actor, task)
}

// Outcome implements product.Waker.
func (w Waker) Outcome(ctx context.Context, id string) (product.Woken, error) {
	woken, err := w.Messages.Outcome(ctx, id)
	if err != nil {
		return "", err
	}
	return productWoken(woken)
}

// Withdraw implements product.Waker.
func (w Waker) Withdraw(ctx context.Context, items []string) error {
	return w.Messages.RefuseHandOffs(ctx, items)
}

// productWoken is the product's word for what a wake came to.
func productWoken(woken message.Woken) (product.Woken, error) {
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

// resumeEvery is how often the wakes no answer was kept for are asked
// again, and resumeWait how long one pass may take.
const (
	resumeEvery = time.Minute
	resumeWait  = 30 * time.Second
)

// Resumer asks again, while the app runs, the wakes of the moves the
// waker never answered, such as one a busy database failed.
type Resumer struct {
	products product.Service
	sleep    place.Sleep
}

// NewResumer returns the Resumer of products, which paces itself by
// sleep.
func NewResumer(products product.Service, sleep place.Sleep) *Resumer {
	return &Resumer{products: products, sleep: sleep}
}

// Run asks at once, so what the last run left unanswered is asked at
// start, and again until ctx ends.
func (r *Resumer) Run(ctx context.Context, failed func(error)) {
	for ctx.Err() == nil {
		passCtx, cancel := context.WithTimeout(ctx, resumeWait)
		err := r.products.Resume(passCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			failed(err)
		}
		if r.sleep(ctx, resumeEvery) != nil {
			return
		}
	}
}

// ItemTitles names a handed item by its title in products.
func ItemTitles(products product.Service) Titles {
	return func(ctx context.Context, id string) (string, error) {
		item, _, err := products.Item(ctx, id)
		return item.Title, err
	}
}
