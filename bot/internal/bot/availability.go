package bot

import (
	"errors"
	"fmt"
	"time"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// AvailabilityReason is why a bot cannot take a message, or Available where it can: one of interface
// 1's STA-2 reasons that the process can know (ADR 0046 decision 1).
type AvailabilityReason string

const (
	// AvailabilityAvailable: the session is open with a message source and no session reason is set.
	AvailabilityAvailable AvailabilityReason = "Available"
	// AvailabilityStarting: the process runs and names no reason yet.
	AvailabilityStarting AvailabilityReason = "Starting"
	// AvailabilityWaitingForWorkspace: the workspace does not yet run with its tokens written.
	AvailabilityWaitingForWorkspace AvailabilityReason = "WaitingForWorkspace"
	// AvailabilityWaitingForGateway: the place's gateway has not issued the session's model and tool tokens.
	AvailabilityWaitingForGateway AvailabilityReason = "WaitingForGateway"
	// AvailabilityQueued: the place's cluster holds the workspaces it allows at most, so the Bot's
	// workspace waits for a slot to free (#2869), or finds no node for the one it made (ADR 0143).
	AvailabilityQueued AvailabilityReason = "Queued"
	// AvailabilityHarnessMismatch: the adapter runs another harness than the Bot names.
	AvailabilityHarnessMismatch AvailabilityReason = "HarnessMismatch"
	// AvailabilityAdapterUnavailable: the adapter is not reached, or refuses.
	AvailabilityAdapterUnavailable AvailabilityReason = "AdapterUnavailable"
	// AvailabilityMessageSourceUnavailable: the message source fails, or asks to be polled later.
	AvailabilityMessageSourceUnavailable AvailabilityReason = "MessageSourceUnavailable"
	// AvailabilityNoWorkspace: the Bot has no attachment, or the process was given no place for one.
	AvailabilityNoWorkspace AvailabilityReason = "NoWorkspace"
	// AvailabilityNoMessageSource: the process has neither a chat nor an inbox.
	AvailabilityNoMessageSource AvailabilityReason = "NoMessageSource"
	// AvailabilityStopped: the process has stopped running its Bot.
	AvailabilityStopped AvailabilityReason = "Stopped"
	// AvailabilityEgressLimit: the place stopped the Bot's workspace on its own for its egress, and it
	// stays stopped until someone answerable for it starts it (interface 3's LIFE-6, interface 7's
	// WS-1). Interface 1's release 0.11.0 names it.
	AvailabilityEgressLimit AvailabilityReason = "EgressLimit"
)

// Availability is whether the bot can take a message now, working on one included, and why not.
// Since is the process's time of its last change of either.
type Availability struct {
	Available bool               `json:"available"`
	Reason    AvailabilityReason `json:"reason"`
	Since     time.Time          `json:"since"`
}

// ErrNotAvailable is returned by ProbeAvailable for a bot that is not available.
var ErrNotAvailable = errors.New("the bot is not available")

// AvailabilityOf answers the reason a bot cannot take a message, or AvailabilityAvailable, from what
// the status says and whether the process has a message source. Since is left for the caller to set.
func AvailabilityOf(status Status, hasSource bool) Availability {
	reason := availabilityReason(status, hasSource)

	return Availability{Available: reason == AvailabilityAvailable, Reason: reason}
}

func availabilityReason(status Status, hasSource bool) AvailabilityReason {
	switch {
	case status.State == StateStopped:
		return AvailabilityStopped
	case status.Workspace != nil && status.Workspace.Phase == workspace.PhaseStopped &&
		status.Workspace.Reason == workspace.StopEgressLimit:
		return AvailabilityEgressLimit
	case status.Workspace == nil || status.Session == nil:
		return AvailabilityNoWorkspace
	case !hasSource:
		return AvailabilityNoMessageSource
	}
	switch status.Session.Reason {
	case ReasonWaitingForWorkspace:
		if status.Workspace.MachineLimited || status.Workspace.waitsForRoom() {
			return AvailabilityQueued
		}
		if status.Workspace.WaitingForGateway {
			return AvailabilityWaitingForGateway
		}
		// Waiting would not end it: nothing changes until the cluster or the declaration does.
		if status.Workspace.Unsupported {
			return AvailabilityAdapterUnavailable
		}

		return AvailabilityWaitingForWorkspace
	case ReasonHarnessMismatch:
		return AvailabilityHarnessMismatch
	case ReasonAdapterUnavailable, ReasonRunEnding:
		return AvailabilityAdapterUnavailable
	case ReasonSourceUnavailable:
		return AvailabilityMessageSourceUnavailable
	}
	if status.Session.State == "" {
		return AvailabilityStarting
	}

	return AvailabilityAvailable
}

// waitsForRoom is whether the place made the workspace and finds nowhere to run it (interface 3 LIFE-9).
func (w WorkspaceStatus) waitsForRoom() bool {
	return w.Phase == workspace.PhasePending && w.Reason == workspace.PendingNoRoom
}

// ProbeAvailable reads the status file at path and returns nil only while it says the bot is
// available, with a heartbeat no older than Freshness at now. Otherwise it returns an error wrapping
// ErrNotRunning, where the process does not run its Bot, or ErrNotAvailable, that names the reason.
func ProbeAvailable(path string, now time.Time) error {
	status, err := probe(path, now)
	if err != nil {
		return err
	}
	if status.Availability.Reason == "" {
		return fmt.Errorf("%w: the status states no availability", ErrNotAvailable)
	}
	if !status.Availability.Available {
		return fmt.Errorf("%w: %s", ErrNotAvailable, status.Availability.Reason)
	}

	return nil
}
