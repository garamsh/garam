package daemon

import (
	"context"
	"fmt"
	"maps"
	"runtime/debug"
	"slices"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

func (s *service) Versions() v1alpha1.Versions {
	version := s.opts.Version
	if info, ok := debug.ReadBuildInfo(); version == "" && ok {
		version = info.Main.Version
	}
	return v1alpha1.Versions{
		Versions: []v1alpha1.ServedVersion{{Version: v1alpha1.Version, SpecRelease: v1alpha1.SpecRelease}},
		Daemon:   v1alpha1.DaemonInfo{Version: version},
		Declaration: v1alpha1.DeclarationInfo{Versions: []v1alpha1.ServedVersion{
			{Version: declaration.GroupVersion.Version, SpecRelease: declaration.SpecRelease},
		}},
	}
}

func (s *service) Place() v1alpha1.Place {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.placeLocked()
}

// placeLocked is the place's answer. s.mu is held.
func (s *service) placeLocked() v1alpha1.Place {
	providers := []v1alpha1.Provider{}
	for _, name := range slices.Sorted(maps.Keys(s.providers)) {
		providers = append(providers, s.providers[name])
	}
	var memory *v1alpha1.BotsMemory
	if s.opts.BotsMemory != nil {
		memory = s.opts.BotsMemory.BotsMemory()
	}
	return v1alpha1.Place{
		ID: s.placeID, Kind: s.opts.Kind, Namespace: s.opts.Namespace,
		Providers: providers, Host: s.host, DeveloperMode: s.opts.UnsandboxedProvider != "" || s.anyUnisolatedLocked(),
		BotsMemory: memory,
	}
}

// SetBotsMemory sets the limit of all Bots' memory together (PLACE-4).
func (s *service) SetBotsMemory(ctx context.Context, limit uint64) error {
	var memory *v1alpha1.BotsMemory
	if s.opts.BotsMemory != nil {
		memory = s.opts.BotsMemory.BotsMemory()
	}
	if memory == nil {
		return fmt.Errorf("%w: this place holds its bots to no limit of memory together", ErrNotFound)
	}
	if limit != 0 && (limit < memory.MinBytes || limit > memory.MaxBytes) {
		return fmt.Errorf("%w: limitBytes is from %d to %d", ErrInvalidRequest, memory.MinBytes, memory.MaxBytes)
	}
	// The change is not left half made where the client goes.
	if err := s.opts.BotsMemory.SetBotsMemory(context.WithoutCancel(ctx), limit); err != nil {
		return fmt.Errorf("%w: %w", ErrNotKept, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changed(v1alpha1.ChangePlace, v1alpha1.ChangePlace)
	return nil
}

func (s *service) SetHost(state, instance, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hostReason = ""
	s.setHostLocked(state, instance, message)
}

func (s *service) HostTerminated(reason, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hostReason = reason
	s.setHostLocked(v1alpha1.HostFailed, "", message)
}

// setHostLocked moves the host child to state. s.mu is held.
func (s *service) setHostLocked(state, instance, message string) {
	if state != s.host.State {
		s.host.Since = s.opts.Now().UTC().Truncate(time.Second)
	}
	running := s.host.State == v1alpha1.HostRunning
	ended := running && (state != v1alpha1.HostRunning || instance != s.host.Instance)
	s.host.State, s.host.Instance, s.host.Message = state, instance, message
	s.hostEnded = state != v1alpha1.HostRunning && (s.hostEnded || ended)
	if ended {
		s.hostEndedLocked()
	}
	for _, o := range s.objects {
		s.refreshLocked(o)
	}
	s.changed(v1alpha1.ChangePlace, v1alpha1.ChangePlace)
}
