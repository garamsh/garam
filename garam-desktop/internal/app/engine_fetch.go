package app

import (
	"context"
	"log/slog"
	"slices"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// EngineFetch is an engine garam fetches from its maker for the bots of
// a Mac (ADR-0502).
type EngineFetch struct {
	// Harness is the engine's id.
	Harness   string `json:"harness"`
	Installed bool   `json:"installed"`
	// Size is what fetching the engine transfers, in bytes.
	Size int64 `json:"size"`
	// Fetching reports that a fetch runs, which has transferred Done of
	// Size.
	Fetching bool  `json:"fetching"`
	Done     int64 `json:"done"`
	// Failure is why the last fetch failed, one of v1alpha1's
	// EngineFailure constants, empty where it did not.
	Failure string `json:"failure"`
}

// EngineFetcher is the place that fetches the engines (place.Client).
type EngineFetcher interface {
	FetchableEngines(ctx context.Context) ([]v1alpha1.Engine, error)
	FetchEngine(ctx context.Context, harness string) error
	StopFetchingEngine(ctx context.Context, harness string) error
}

// EngineFetchService has the place fetch an engine when the person
// asks, and says how far it is.
type EngineFetchService struct {
	place EngineFetcher
}

// NewEngineFetchService returns the service over place, which is nil on
// a PC whose person installs the engines.
func NewEngineFetchService(place EngineFetcher) *EngineFetchService {
	return &EngineFetchService{place: place}
}

// failures are the reasons the page has words for.
var failures = []string{
	v1alpha1.EngineFailureNetwork, v1alpha1.EngineFailureNoSpace,
	v1alpha1.EngineFailureUnverified, v1alpha1.EngineFailureFailed,
}

// List answers the engines to fetch, empty where there are none.
func (s *EngineFetchService) List(ctx context.Context) ([]EngineFetch, error) {
	if s.place == nil {
		return []EngineFetch{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, accountsWait)
	defer cancel()
	listed, err := s.place.FetchableEngines(ctx)
	if err != nil {
		return nil, err
	}
	all := make([]EngineFetch, 0, len(listed))
	for _, e := range listed {
		one := EngineFetch{Harness: e.Harness, Installed: e.Installed != "", Size: e.DownloadBytes, Failure: e.Failure}
		if e.Download != nil {
			one.Fetching, one.Done = true, e.Download.Bytes
		}
		// ENGINE-5: a value not known is a failure without a reason.
		if one.Failure != "" && !slices.Contains(failures, one.Failure) {
			one.Failure = v1alpha1.EngineFailureFailed
		}
		all = append(all, one)
	}
	return all, nil
}

// Fetch starts the fetch of harness's engine. Only a press of the person
// calls it (ENGINE-3).
func (s *EngineFetchService) Fetch(ctx context.Context, harness string) error {
	if s.place == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, accountsWait)
	defer cancel()
	return s.place.FetchEngine(ctx, harness)
}

// Stop ends the fetch of harness's engine.
func (s *EngineFetchService) Stop(ctx context.Context, harness string) error {
	if s.place == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, accountsWait)
	defer cancel()
	return s.place.StopFetchingEngine(ctx, harness)
}

// HeldEngines answers the ids of the engines place holds. A place that
// does not answer holds none, which the page asks again.
func HeldEngines(place EngineFetcher) func(context.Context) map[string]bool {
	return func(ctx context.Context) map[string]bool {
		all, err := NewEngineFetchService(place).List(ctx)
		if err != nil {
			slog.Warn("the engines of garam's Linux are not known", "error", err)
		}
		held := map[string]bool{}
		for _, one := range all {
			held[one.Harness] = one.Installed
		}
		return held
	}
}
