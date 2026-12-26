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

// mint makes a key of c with what the owner's sign-in to the cloud left in
// home, and says until when it is good. The errors of the makers' libraries
// may name an account, so none is answered.
func mint(ctx context.Context, home string, c claudesettings.Cloud, now time.Time) (string, time.Time, error) {
	if c.Kind == claudesettings.Vertex {
		return vertexKey(ctx, home, c.Credentials)
	}
	return bedrockKey(ctx, home, c, now)
}

// bedrockKey is a short-term key of Bedrock for the credentials of c's
// profile.
func bedrockKey(ctx context.Context, home string, c claudesettings.Cloud, now time.Time) (string, time.Time, error) {
	profile := c.Profile
	if profile == "" {
		profile = config.DefaultSharedConfigProfile
	}
	// A profile named here comes before the credentials of the app's own
	// environment.
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(c.Region),
		config.WithSharedConfigProfile(profile),
		config.WithSharedConfigFiles([]string{filepath.Join(home, ".aws", "config")}),
		config.WithSharedCredentialsFiles([]string{filepath.Join(home, ".aws", "credentials")}),
		config.WithEC2IMDSClientEnableState(imds.ClientDisabled))
	if err != nil {
		return "", time.Time{}, ErrSignIn
	}
	credentials, err := cfg.Credentials.Retrieve(ctx)
	if err != nil {
		return "", time.Time{}, ErrSignIn
	}
	until := now.Add(bedrockLife)
	if credentials.CanExpire && credentials.Expires.Before(until) {
		until = credentials.Expires
	}
	key, err := presigned(ctx, credentials, c.Region, now)
	return key, until, err
}

// presigned is the short-term key AWS's own token generators make: the
// address of a call that says who calls, signed and good for bedrockLife,
// or for as long as the credentials are where that is less.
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

// vertexKey is an access token for the Google credentials of the file
// named, and of the one `gcloud auth application-default login` writes in
// home where none is.
func vertexKey(ctx context.Context, home, file string) (string, time.Time, error) {
	if file == "" {
		file = filepath.Join(home, ".config", "gcloud", "application_default_credentials.json")
	}
	raw, err := os.ReadFile(file) //nolint:gosec // the owner's settings name it
	if err != nil {
		return "", time.Time{}, ErrSignIn
	}
	var kind struct {
		Type google.CredentialsType `json:"type"`
	}
	if json.Unmarshal(raw, &kind) != nil {
		return "", time.Time{}, ErrSignIn
	}
	credentials, err := google.CredentialsFromJSONWithType(ctx, raw, kind.Type, googleScope)
	if err != nil {
		return "", time.Time{}, ErrSignIn
	}
	token, err := credentials.TokenSource.Token()
	if err != nil {
		return "", time.Time{}, ErrSignIn
	}
	return token.AccessToken, token.Expiry, nil
}
