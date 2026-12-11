package main

import (
	"context"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/product"
)

// wakesNobody is the waker until the hub wakes the next owner (#2439):
// it answers each wake as having woken nobody.
type wakesNobody struct{}

func (wakesNobody) Wake(context.Context, product.Wake) (product.Woken, error) {
	return product.WokenNobody, nil
}

// resume asks, once the app runs, the wakes of the moves the waker
// never answered. It binds nothing to the page.
type resume struct {
	products product.Service
}

// ServiceStartup asks them before the page opens, so that no move is
// asked twice in one run and none after main closes the database.
func (r *resume) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if err := r.products.Resume(ctx); err != nil {
		slog.Error("ask again the wakes of items moved", "error", err)
	}
	return nil
}
