package defaultcluster_test

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/defaultcluster"
	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

func writeKey(t *testing.T, mode os.FileMode) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(keys(t)[0])
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "operator.pem")
	require.NoError(t, os.WriteFile(path,
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600))
	require.NoError(t, os.Chmod(path, mode))
	return path
}

// exchanges records the signers it was asked to exchange for a token.
type exchanges struct {
	garam
	signers []identity.Signer
}

func (e *exchanges) Exchange(_ context.Context, signer identity.Signer) (identity.Token, error) {
	e.signers = append(e.signers, signer)
	return identity.Token{Value: "operator", Lifetime: time.Hour}, nil
}

func TestNewOperatorIdentity_ExchangesTheOperatorsOwnKeyAtItsEndpoint(t *testing.T) {
	garam := &exchanges{}
	token, err := defaultcluster.NewOperatorIdentity(t.Context(),
		defaultcluster.OperatorKey{GRN: "grn:garam/iam/operator/default",
			TokenURL: "https://garam.test/oauth/token", File: writeKey(t, 0o600)},
		garam, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)

	got, err := token.Token(t.Context())

	require.NoError(t, err)
	assert.Equal(t, "operator", got)
	require.Len(t, garam.signers, 1)
	assert.Equal(t, "grn:garam/iam/operator/default", garam.signers[0].Record.ClientID)
	assert.Equal(t, "https://garam.test/oauth/token", garam.signers[0].Record.TokenURL)
	var want *rsa.PrivateKey = keys(t)[0]
	assert.True(t, want.Equal(garam.signers[0].Key))
}

func TestNewOperatorIdentity_RefusesAKeyFileAnotherAccountMayRead(t *testing.T) {
	_, err := defaultcluster.NewOperatorIdentity(t.Context(),
		defaultcluster.OperatorKey{GRN: "grn:x", TokenURL: "https://garam.test/t",
			File: writeKey(t, 0o644)}, &garam{}, nil)

	assert.True(t, errorx.IsKind(err, errorx.KindFailedPrecondition), "%v", err)
}

func TestNewOperatorIdentity_RefusesAFileThatHoldsNoKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "operator.pem")
	require.NoError(t, os.WriteFile(path, []byte("no pem here"), 0o600))

	_, err := defaultcluster.NewOperatorIdentity(t.Context(),
		defaultcluster.OperatorKey{GRN: "grn:x", TokenURL: "https://garam.test/t",
			File: path}, &garam{}, nil)

	assert.True(t, errorx.IsKind(err, errorx.KindInvalidArgument), "%v", err)
}

func TestNotApplied_AppliesNothingAndTakesBackNothing(t *testing.T) {
	notApplied := defaultcluster.NotApplied{Reason: "why"}

	outcome, err := notApplied.Apply(t.Context(), a,
		declaration.Change{ID: "bot", Generation: 5})

	require.NoError(t, err)
	assert.Equal(t, declaration.Outcome{Generation: 5,
		Result: declaration.NamespaceNotWatched, Message: "NotApplied: why"}, outcome)
	assert.NoError(t, notApplied.Delete(t.Context(), a, "bot"))
}
