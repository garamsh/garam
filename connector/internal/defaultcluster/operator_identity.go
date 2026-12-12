package defaultcluster

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"log/slog"
	"os"

	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

// OperatorKey is the deployment's operator's credential: its GRN, the
// endpoint its client assertion is exchanged at and the file holding
// its private key.
type OperatorKey struct {
	GRN      string
	TokenURL string
	File     string
}

// NewOperatorIdentity returns the operator's Token source. The key is
// the operator's own, kept where garam's registration put it, so it is
// read and never rotated here.
func NewOperatorIdentity(ctx context.Context, operator OperatorKey,
	garam identity.Garam, log *slog.Logger) (Token, error) {
	key, err := readKey(operator.File)
	if err != nil {
		return nil, err
	}
	return identity.NewService(ctx, identity.Config{
		Store: fixed{state: identity.State{Binding: &identity.Binding{
			Record: identity.Record{GRN: operator.GRN,
				ClientID: operator.GRN, TokenURL: operator.TokenURL},
			Key: key}}},
		Garam: garam, Log: log})
}

// fixed is an identity.Store that holds one State and writes nothing.
type fixed struct{ state identity.State }

func (f fixed) Load(context.Context) (identity.State, error) {
	return f.state, nil
}

func (fixed) Save(context.Context, identity.State) error { return nil }

func readKey(path string) (*rsa.PrivateKey, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, errorx.Wrap(err, "stat the operator's key file",
			errorx.KindInvalidArgument)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, errorx.New(errorx.KindFailedPrecondition,
			"the operator's key file "+path+" is open to other accounts; "+
				"want 0600")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errorx.Wrap(err, "read the operator's key file",
			errorx.KindInvalidArgument)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errorx.New(errorx.KindInvalidArgument,
			"the operator's key file holds no PEM block")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errorx.New(errorx.KindInvalidArgument,
			"the operator's key file does not hold a PKCS#8 key")
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errorx.New(errorx.KindInvalidArgument,
			"the operator's key is not an RSA key")
	}
	return key, nil
}
