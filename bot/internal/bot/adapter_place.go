package bot

import (
	"context"
	"errors"
	"net"

	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// AdapterPlace is what the driver reaches its adapter through. Workspace is one.
type AdapterPlace interface {
	// Dial opens one connection to the adapter's port (interface 7's DIAL-1).
	Dial(ctx context.Context) (net.Conn, error)
	// Redialled tells the place that a dial was answered after a connection broke or a dial failed. The
	// connector may have started again meanwhile, and one that did has no way open. It does not block.
	Redialled()
	// AdapterTokens answers the adapter's token last written into the workspace, and the one being
	// written where a write is under way or its answer was lost, either empty where there is none. The
	// adapter holds one of them (interface 2's AUTH-1).
	AdapterTokens() (written, writing string)
	// Session answers the session's model gateway and tools, and whether the session's tokens are
	// written, so a session can be opened on them.
	Session() (access.Workspace, bool)
	// Services answers the declared services a session names (interface 1's SVC-2).
	Services() []v1alpha1.ServicePermission
	// Rewrite asks for the workspace's tokens to be written again at once: the adapter refused both
	// tokens, as a restarted one whose token directory is empty does.
	Rewrite()
	// BeginRun gives the task's run its own tokens of the tools the place serves by a run's way, which no run
	// before it can use (interface 7's WAY-1). It is asked before the run's task is given, again with
	// the same task or not, and while nothing of a run before is left where ends is set: whether the
	// adapter says when that is (interface 2's LEFT-1). Without ends the tokens are of no run. The run is
	// garam's name of it, empty where garam gave none. It answers ErrRunOver for a run that stands no more.
	BeginRun(ctx context.Context, task, run string, ends bool) error
	// EndRun ends what BeginRun gave, which opens nothing from then on. Where the place cannot be asked
	// now, it is asked again until it was, and before another run begins.
	EndRun(ctx context.Context)
	// RunOver is closed once the place's controller says that the run BeginRun began last stands no more, until
	// EndRun. Nothing it holds of the run is used from then on, and the workspace is served all the same.
	RunOver() <-chan struct{}
}

// ErrRunOver is a run that the place's controller says stands no more.
var ErrRunOver = errors.New("the place's controller says that the run stands no more")
