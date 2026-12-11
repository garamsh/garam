package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// memorySince is the release that added a Bot's memory (VER-3).
const memorySince = "0.7.0"

// The refusals of a Bot's memory a caller acts on (MEM-1 to MEM-5).
var (
	// ErrNoHome is a Bot whose home the daemon does not read: it has no
	// workspace the daemon serves, or none made yet (MEM-1).
	ErrNoHome = errorx.New(errorx.KindFailedPrecondition,
		"the Bot has no home the daemon reads")
	// ErrWorkspaceStopped is a Bot whose workspace does not run, which
	// the daemon reads while it does (MEM-1).
	ErrWorkspaceStopped = errorx.New(errorx.KindFailedPrecondition,
		"the Bot's workspace does not run")
	// ErrMemoryTooLarge is a memory file past 1 MiB (MEM-3).
	ErrMemoryTooLarge = errorx.New(errorx.KindOutOfRange,
		"the memory file is too large")
	// ErrMemoryChanged is a line that no longer holds the text the
	// caller read (MEM-5).
	ErrMemoryChanged = errorx.New(errorx.KindAborted,
		"the memory line changed since it was read")
)

// Memory reads one memory file of the Bot bot: v1alpha1.MemoryIndex, or
// a file of memory/ (MEM-2).
func (c *Client) Memory(ctx context.Context, bot, file string) (v1alpha1.MemoryFile, error) {
	path := objectPath(v1alpha1.KindBot, bot) + "/memory"
	if file != v1alpha1.MemoryIndex {
		path += "/" + url.PathEscape(file)
	}
	var memory v1alpha1.MemoryFile
	a, err := c.memory(ctx, http.MethodGet, path, nil, http.StatusOK)
	if err != nil {
		return memory, err
	}
	if err := json.Unmarshal(a.body, &memory); err != nil {
		return memory, fmt.Errorf("read the memory: %w", err)
	}
	return memory, nil
}

// EditMemory replaces a line of a memory file with edit.Text, which the
// line holds edit.Was of (MEM-5).
func (c *Client) EditMemory(ctx context.Context, bot string, edit v1alpha1.MemoryEdit) error {
	return c.changeMemory(ctx, bot, "/memory/edit", edit)
}

// ForgetMemory drops the line edit names, which holds edit.Was (MEM-6).
// edit.Text is ignored.
func (c *Client) ForgetMemory(ctx context.Context, bot string, edit v1alpha1.MemoryEdit) error {
	edit.Text = ""
	return c.changeMemory(ctx, bot, "/memory/forget", edit)
}

func (c *Client) changeMemory(ctx context.Context, bot, suffix string, edit v1alpha1.MemoryEdit) error {
	body, err := json.Marshal(edit)
	if err != nil {
		return err
	}
	_, err = c.memory(ctx, http.MethodPost, objectPath(v1alpha1.KindBot, bot)+suffix, body, http.StatusNoContent)
	return err
}

func (c *Client) memory(ctx context.Context, method, path string, body []byte, expect int) (answer, error) {
	if err := c.requires(ctx, memorySince); err != nil {
		return answer{}, err
	}
	a, err := sendBody(ctx, method, path, nil, nil, body)
	if err != nil {
		return answer{}, err
	}
	if a.status != expect {
		return answer{}, a.failure(method, path)
	}
	return a, nil
}
