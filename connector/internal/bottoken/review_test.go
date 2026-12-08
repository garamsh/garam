package bottoken_test

import (
	"context"
	"crypto/elliptic"
	"encoding/base64"
	"errors"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"testing"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/bottoken"
)

// reencoded answers other spellings of credential that its signature
// check still accepts.
func reencoded(t *testing.T, credential string) map[string]string {
	t.Helper()
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ" +
		"abcdefghijklmnopqrstuvwxyz0123456789-_"
	last := len(credential) - 1
	at := strings.IndexByte(alphabet, credential[last])
	trailing := credential[:last] + string(alphabet[at^1])

	dot := strings.LastIndexByte(credential, '.')
	signature, err := base64.RawURLEncoding.DecodeString(credential[dot+1:])
	require.NoError(t, err)
	require.Len(t, signature, 64)
	s := new(big.Int).SetBytes(signature[32:])
	s.Sub(elliptic.P256().Params().N, s).FillBytes(signature[32:])
	return map[string]string{"trailing bits": trailing,
		"the other s": credential[:dot+1] +
			base64.RawURLEncoding.EncodeToString(signature)}
}

func TestASpentCredentialIsSpentHoweverItIsSpelled(t *testing.T) {
	s := newServer(t)
	credential := s.hosted(t)
	require.Equal(t, http.StatusOK,
		s.call(t, credential, proof(t, nonce), "mira").status)

	for name, other := range reencoded(t, credential) {
		require.NotEqual(t, credential, other, name)
		parsed, err := jwt.ParseSigned(other,
			[]jose.SignatureAlgorithm{jose.ES256})
		require.NoError(t, err, name)
		require.NoError(t, parsed.Claims(&s.place.key.PublicKey,
			&jwt.Claims{}), name)

		got := s.call(t, other, proof(t, nonce), "mira")
		assert.Equal(t, http.StatusUnauthorized, got.status, name)
	}
	assert.Len(t, s.garam.exchanges, 1)
}

func TestABotPutInPlaceOfTheAppliedOneGetsNoToken(t *testing.T) {
	s := newServer(t)
	credential := s.hosted(t)
	s.place.replace("default", "mira")

	got := s.call(t, credential, proof(t, nonce), "mira")

	assert.Equal(t, http.StatusForbidden, got.status)
	assert.Empty(t, s.garam.exchanges)
}

func TestWithNoTokenOfItsOwnNoLimitIsTaken(t *testing.T) {
	s := newServer(t)
	credential := s.hosted(t)
	s.own.fail(errors.New("garam is away"))
	// More than LIMIT-1's burst.
	for range 8 {
		require.Equal(t, http.StatusServiceUnavailable,
			s.call(t, credential, proof(t, nonce), "mira").status)
	}
	s.own.fail(nil)

	got := s.call(t, credential, proof(t, nonce), "mira")

	assert.Equal(t, http.StatusOK, got.status, got.body)
}

// bindings answers held, and refuses its writes in turn.
type bindings struct {
	held    bottoken.Binding
	refuse  []error
	written []bottoken.Binding
	deleted []string
}

func (b *bindings) Binding(context.Context,
	string) (bottoken.Binding, bool, error) {
	return b.held, true, nil
}

func (b *bindings) PutBinding(_ context.Context, _ string,
	binding bottoken.Binding) error {
	b.written = append(b.written, binding)
	if len(b.refuse) > 0 {
		err := b.refuse[0]
		b.refuse = b.refuse[1:]
		// Another writer moved it.
		b.held.Revision += "x"
		return err
	}
	return nil
}

func (b *bindings) DeleteBinding(_ context.Context, name string) error {
	b.deleted = append(b.deleted, name)
	return nil
}

func TestTheBindingIsReadAgainWhereItMoved(t *testing.T) {
	held := &bindings{held: bottoken.Binding{Revision: "1",
		ToolBrokerURL: "https://broker"},
		refuse: []error{bottoken.ErrBindingChanged}}

	require.NoError(t, bottoken.NewBinder(held, "https://server", "pem",
		slog.Default()).Ensure(context.Background()))

	require.Len(t, held.written, 2)
	assert.Equal(t, bottoken.Binding{Revision: "1x",
		BotTokenURL: "https://server", Trust: "pem",
		ToolBrokerURL: "https://broker"}, held.written[1])
}

func TestABindingOfTheDaemonsFileIsReportedOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		held   bindings
		writes int
	}{
		"read as a file's": {held: bindings{
			held: bottoken.Binding{FromFile: true}}},
		"refused as read only": {held: bindings{
			refuse: []error{bottoken.ErrBindingReadOnly,
				bottoken.ErrBindingReadOnly}}, writes: 2},
	} {
		t.Run(name, func(t *testing.T) {
			log := &syncBuffer{}
			binder := bottoken.NewBinder(&tc.held, "https://server", "pem",
				slog.New(slog.NewTextHandler(log, nil)))

			require.NoError(t, binder.Ensure(context.Background()))
			require.NoError(t, binder.Ensure(context.Background()))

			assert.Len(t, tc.held.written, tc.writes)
			assert.Equal(t, 1, strings.Count(log.String(),
				"remove it from the daemon's configuration"))
		})
	}
}
