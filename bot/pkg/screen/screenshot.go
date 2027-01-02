package screen

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func mustSchema[T any]() *jsonschema.Schema {
	s, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err)
	}

	return s
}

// screenshot answers a PNG as an image content, which a typed tool's structured answer is not.
func (m *Manager) screenshot(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var a tabArg
	if err := json.Unmarshal(req.Params.Arguments, &a); err != nil {
		return failed(err), nil
	}
	r, ctx, tab, release, err := m.aim(ctx, a)
	if err != nil {
		return failed(err), nil
	}
	defer release()
	// Asked before and after, so that a page that moves on while it is shot is asked about too.
	if err := m.showsTab(ctx, r, tab); err != nil {
		return failed(err), nil
	}
	png, err := r.target.Screenshot(ctx, tab)
	if err != nil {
		return failed(err), nil
	}
	if err := m.showsTab(ctx, r, tab); err != nil {
		return failed(err), nil
	}
	if len(png) > MaxScreenshot {
		return failed(fmt.Errorf("the screenshot is larger than %d bytes; scroll or read the tab instead", MaxScreenshot)), nil
	}

	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.ImageContent{Data: png, MIMEType: "image/png"}}}, nil
}

// failed is err as a tool's error, which the engine reads, and not a failure of the protocol.
func failed(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}
