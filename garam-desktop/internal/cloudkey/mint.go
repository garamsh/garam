package cloudkey

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/ec2/imds"
	"golang.org/x/oauth2/google"

	"github.com/garamsh/garam/garam-desktop/internal/claudesettings"
)

// bedrockLife is the longest a short-term key of Bedrock lives.
const bedrockLife = 12 * time.Hour

// mint makes a key of c with what the owner's sign-in to the cloud left
// in home, and says until when it is good. The errors of the makers'
// libraries may name an account, so none is answered.
func (k *Keys) mint(ctx context.Context, home string, c claudesettings.Cloud, now time.Time) (string, time.Time, error) {
	if c.Kind == claudesettings.Vertex {
		return vertexKey(ctx, k.googleFile(home, c.Credentials))
	}
	return k.bedrockKey(ctx, home, c, now)
}

// bedrockKey is a short-term key of Bedrock for the credentials of c's
// profile.
func (k *Keys) bedrockKey(ctx context.Context, home string, c claudesettings.Cloud, now time.Time) (string, time.Time, error) {
	// A profile named here comes before the credentials of the app's
	// own environment.
	configs := []string{filepath.Join(home, ".aws", "config")}
	keys := []string{filepath.Join(home, ".aws", "credentials")}
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(c.Region),
		config.WithSharedConfigProfile(c.Profile),
		config.WithSharedConfigFiles(configs),
		config.WithSharedCredentialsFiles(keys),
		config.WithEC2IMDSClientEnableState(imds.ClientDisabled))
	if err != nil {
		return "", time.Time{}, ErrSignIn
	}
	provider := cfg.Credentials
	shared, err := config.LoadSharedConfigProfile(ctx, c.Profile, func(o *config.LoadSharedConfigOptions) {
		o.ConfigFiles, o.CredentialsFiles = configs, keys
	})
	if err != nil {
		return "", time.Time{}, ErrSignIn
	}
	if own, uses := k.process(cfg, home, c, &shared); uses {
		provider = own
	}
	credentials, err := provider.Retrieve(ctx)
	if err != nil {
		return "", time.Time{}, ErrSignIn
	}
	until := now.Add(bedrockLife)
	// A session's credentials with no end written down, as pasted ones
	// are, end within hours: one is taken.
	if credentials.SessionToken != "" && !credentials.CanExpire {
		until = now.Add(time.Hour)
	}
	if credentials.CanExpire && credentials.Expires.Before(until) {
		until = credentials.Expires
	}
	key, err := presigned(ctx, credentials, c.Region, now)
	return key, until, err
}

// presigned is the short-term key AWS's own token generators make: the
// address of a call that says who calls, signed and good for
// bedrockLife, or for as long as the credentials are where that is
// less.
func presigned(ctx context.Context, credentials aws.Credentials, region string, now time.Time) (string, error) {
	query := url.Values{"Action": {"CallWithBearerToken"}, "X-Amz-Expires": {strconv.Itoa(int(bedrockLife / time.Second))}}
	call, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://bedrock.amazonaws.com/?"+query.Encode(), nil)
	if err != nil {
		return "", err
	}
	empty := sha256.Sum256(nil)
	signed, _, err := v4.NewSigner().PresignHTTP(ctx, credentials, call, hex.EncodeToString(empty[:]), "bedrock", region, now)
	if err != nil {
		return "", ErrSignIn
	}
	return "bedrock-api-key-" + base64.StdEncoding.EncodeToString([]byte(strings.TrimPrefix(signed, "https://")+"&Version=1")), nil
}

// googleScope is what an access token has to be for to ask Vertex AI.
const googleScope = "https://www.googleapis.com/auth/cloud-platform"

// vertexKey is an access token for the Google credentials of file.
func vertexKey(ctx context.Context, file string) (string, time.Time, error) {
	raw, err := os.ReadFile(file) //nolint:gosec // the owner's settings name it
	if err != nil {
		return "", time.Time{}, ErrSignIn
	}
	// What is read again here is what is used.
	var given googleCredentials
	if json.Unmarshal(raw, &given) != nil || !takes(raw) {
		return "", time.Time{}, ErrSignIn
	}
	credentials, err := google.CredentialsFromJSONWithType(ctx, raw, given.Type, googleScope)
	if err != nil {
		return "", time.Time{}, ErrSignIn
	}
	token, err := credentials.TokenSource.Token()
	if err != nil {
		return "", time.Time{}, ErrSignIn
	}
	return token.AccessToken, token.Expiry, nil
}
