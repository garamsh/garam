package app

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
)

// EngineService is the catalog of the engines a bot can run on.
type EngineService struct {
	engines engine.Service
}

// NewEngineService returns the service over engines.
func NewEngineService(engines engine.Service) *EngineService {
	return &EngineService{engines: engines}
}

// Engines lists every engine garam supports, each with whether it is
// installed on this PC and how it signs in.
func (s *EngineService) Engines(ctx context.Context) ([]engine.Engine, error) {
	return s.engines.List(ctx), nil
}
