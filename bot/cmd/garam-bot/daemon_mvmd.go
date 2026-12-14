package main

import (
	"context"
	"errors"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// linkMvmd links the mvmd provider cfg's flags name, not yet linked to a caller, or answers nil where
// they name none. Only a pc has a single-host mvmd its desktop app hands over (ADR 0086).
func linkMvmd(ctx context.Context, cfg daemonConfig, report func(v1alpha1.Provider)) (*daemon.MvmdLink, error) {
	switch {
	case len(cfg.mvmdImages) == 0 && cfg.mvmdRootDiskBytes == 0:
		return nil, nil
	case len(cfg.mvmdImages) == 0 || cfg.mvmdRootDiskBytes == 0:
		return nil, errors.New("--mvmd-workspace-image and --mvmd-root-disk-bytes are set together")
	case cfg.options.Kind != v1alpha1.PlacePC:
		return nil, errors.New("--mvmd-workspace-image links the provider of a pc's single-host mvmd, and the place is not a pc")
	}
	return daemon.NewMvmdLink(ctx, daemon.MvmdLinkOptions{
		RootDiskBytes: cfg.mvmdRootDiskBytes, Report: report,
		Logger: cfg.options.Logger.With("provider", daemon.MvmdProvider),
	})
}
