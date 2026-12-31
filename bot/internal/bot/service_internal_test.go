package bot

import (
	"context"
	"encoding/pem"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// The source a Bot of a controller binding is run with takes what its controller hands it as a turn, and
// leaves what waits in its mailbox where it is (ADR 0148).
func TestService_StartsABoundBotByItsChatAndNeverByItsMailbox(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	chatted := false
	garam := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		route := strings.TrimPrefix(r.URL.Path, "/bots/grn:acme/iam/bot/d1")
		asked = append(asked, route)
		switch {
		case strings.HasPrefix(route, "/mailbox"):
			_, _ = w.Write([]byte(`{"cursor":"m","attempt":1,"message":{"id":"mail-1"},"content":"{}","signature":""}`))
		case route == "/chat" && !chatted:
			chatted = true
			_, _ = w.Write([]byte(`{"cursor":"c","attempt":1,"turn":{"id":"turn-1","sender":"grn:acme/iam/user/ada","body":"ping"}}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(garam.Close)
	root := filepath.Join(t.TempDir(), "garam.crt")
	require.NoError(t, os.WriteFile(root, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: garam.Certificate().Raw}), 0o600))
	key, err := NewKey()
	require.NoError(t, err)
	token := newTokenSource("https://connector.test", placeTrust{}, "", key, time.Now, nil)
	token.token, token.expiresAt = "token", time.Now().Add(time.Hour)
	bound := &v1alpha1.Bot{}
	bound.Labels = map[string]string{"bot.garam.sh/managed-by": "garam"}
	bound.Annotations = map[string]string{"bot.garam.sh/source": "grn:acme/iam/bot/d1", "bot.garam.sh/source-generation": "1"}

	s := &service{options: Options{Now: time.Now, Logger: slog.New(slog.DiscardHandler)}}
	source, _, err := s.messages(bound, &messageBinding{
		Name: "garam", MessageSourceURL: garam.URL, MessageOrigin: "https://garam.test", TrustFile: root,
	}, token)
	require.NoError(t, err)

	m, err := source.Next(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Chat{Sender: "grn:acme/iam/user/ada", Body: "ping"}, m.Content, "control: a turn is taken")
	require.NoError(t, source.Done(t.Context(), m, agent.OutcomeCompleted))
	// The next ask acknowledges the turn, and still asks for nothing else.
	next, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { _, _ = source.Next(next) }()
	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(asked) > 1
	}, 5*time.Second, time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	for _, route := range asked {
		assert.Equal(t, "/chat", route)
	}
}

func TestDrain_GivesNoTurnItKeptOfAConversationDeletedSince(t *testing.T) {
	chat := NewChatSource(&ControllerClient{})
	chat.forgotten["conversation-deleted"] = true
	d := &Drain{asks: resumer{kept: &Message{ID: "kept", Content: Chat{Conversation: "conversation-deleted"}}}}
	next := make(chan polled, 1)
	next <- polled{m: Message{ID: "next", Content: Chat{}}, ok: true}
	chat.polling = next

	m, err := d.next(t.Context(), chat, nil)
	require.NoError(t, err)
	assert.Equal(t, "next", m.ID, "a turn of a deleted conversation is run")
}
