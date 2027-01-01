package workspaceaccess

import "context"

// Hosts reads the Bots of a namespace with the Pod each one's process runs in, and writes a Bot's
// Available condition (interface 9 REP-3).
type Hosts interface {
	// Hosts answers every Bot of namespace the place runs. One garam did not declare is none of them: the
	// manager writes its condition.
	Hosts(ctx context.Context, namespace string) ([]Host, error)
	// WriteAvailable sets the Bot's Available condition to want, or removes it where want is nil. A Bot
	// that is gone, or was made again since it was read as uid, is left alone.
	WriteAvailable(ctx context.Context, bot Bot, uid string, want *Available) error
}

// Host is a Bot and the Pod its process runs in.
type Host struct {
	Bot        Bot
	UID        string
	Generation int64
	// Held is the reason of the Available condition the Bot holds, and empty where it holds none.
	Held string
	// Paused is whether someone answerable for the Bot had it stop (interface 1 PAUSE-1).
	Paused bool
	// Exists is whether the Bot's Pod is there, and PodUID its UID.
	Exists bool
	PodUID string
	// Reports is whether the Pod was given a credential of interface 9, without which its process reports
	// nothing (HOST-2).
	Reports bool
	// Container is the containerID of its runtime container while that runs, and empty otherwise.
	Container string
	// Ended is why the container last ended, by its termination message, where it does not run now, and
	// the zero value where it has not run.
	Ended Ended
}

// Ended is why a process ended: a reason STA-2 names, and what to say of it.
type Ended struct {
	Reason  string
	Message string
}

// Available is the condition Available as it is written: True exactly where Reason is Available.
type Available struct {
	Reason     string
	Message    string
	Generation int64
}
