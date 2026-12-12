package workspacewire

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// serverBefore010 answers capabilities with no bounded read and counts the reads it is sent, as a
// server of an earlier release does, which ignores a request's limit.
type serverBefore010 struct {
	ProviderClient
	bounded bool
	reads   int
}

func (s *serverBefore010) Capabilities(context.Context, *CapabilitiesRequest, ...grpc.CallOption) (*CapabilitiesResponse, error) {
	return &CapabilitiesResponse{BoundedRead: s.bounded}, nil
}

func (s *serverBefore010) ReadFile(context.Context, *ReadFileRequest, ...grpc.CallOption) (grpc.ServerStreamingClient[ReadFileResponse], error) {
	s.reads++

	return nil, errors.New("stub: no stream")
}

func TestClient_ReadFileBoundedSendsNoReadToAServerThatReportsNoBoundedRead(t *testing.T) {
	stub := &serverBefore010{}
	_, err := (&Client{rpc: stub}).ReadFileBounded(t.Context(), "w", "/workspace/x", 10)
	if !errors.Is(err, v1alpha1.ErrUnsupported) {
		t.Fatalf("ReadFileBounded: %v, want ErrUnsupported", err)
	}
	if stub.reads != 0 {
		t.Fatalf("%d reads were sent, want none: the server would ignore the limit", stub.reads)
	}

	stub.bounded = true // control: the same call goes through to the server once it reports the capability
	_, _ = (&Client{rpc: stub}).ReadFileBounded(t.Context(), "w", "/workspace/x", 10)
	if stub.reads != 1 {
		t.Fatalf("%d reads were sent, want one", stub.reads)
	}
}
