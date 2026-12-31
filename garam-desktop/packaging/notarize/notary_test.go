package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testKey is a key made for the test, in the form Apple gives one.
func testKey(t *testing.T) (*ecdsa.PrivateKey, string, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	data := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	path := filepath.Join(t.TempDir(), "AuthKey_TEST.p8")
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return key, path, data
}

func decode(t *testing.T, part string) []byte {
	t.Helper()
	data, err := base64.RawURLEncoding.DecodeString(part)
	require.NoError(t, err)
	return data
}

// checkToken is what the notary checks of a token.
func checkToken(t *testing.T, header string, public *ecdsa.PublicKey, now time.Time) {
	token, ok := strings.CutPrefix(header, "Bearer ")
	require.True(t, ok)
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)
	assert.JSONEq(t, `{"alg":"ES256","kid":"KEYID","typ":"JWT"}`, string(decode(t, parts[0])))
	var claims struct {
		Iss, Aud string
		Iat, Exp int64
	}
	require.NoError(t, json.Unmarshal(decode(t, parts[1]), &claims))
	assert.Equal(t, "ISSUER", claims.Iss)
	assert.Equal(t, "appstoreconnect-v1", claims.Aud)
	assert.Equal(t, now.Unix(), claims.Iat)
	assert.LessOrEqual(t, claims.Exp-claims.Iat, int64(20*60))
	signature := decode(t, parts[2])
	require.Len(t, signature, 64)
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	assert.True(t, ecdsa.Verify(public, sum[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])))
}

type apple struct {
	answers  []string
	uploaded []byte
	refuse   bool
	// unanswered is how many asks for the status fail first.
	unanswered int
}

// signedByS3 is the signature S3 would compute for the request it got: it
// encodes the object's name itself and signs that path.
func signedByS3(t *testing.T, r *http.Request) string {
	t.Helper()
	parts := strings.Split(r.URL.Path, "/")
	for i, part := range parts {
		parts[i] = strings.ReplaceAll(url.QueryEscape(part), "+", "%20")
	}
	again, err := http.NewRequest(r.Method, "http://"+r.Host+strings.Join(parts, "/"), nil)
	require.NoError(t, err)
	_, list, _ := strings.Cut(r.Header.Get("Authorization"), "SignedHeaders=")
	list, _, _ = strings.Cut(list, ",")
	for name := range strings.SplitSeq(list, ";") {
		if name != "host" {
			again.Header.Set(name, r.Header.Get(name))
		}
	}
	now, err := time.Parse("20060102T150405Z", r.Header.Get("x-amz-date"))
	require.NoError(t, err)
	sign(again, r.Header.Get("x-amz-content-sha256"), credentials{accessKey: "AK", secretKey: "SK"}, region, now)
	return again.Header.Get("Authorization")
}

func start(t *testing.T, a *apple) (*notary, *bytes.Buffer, string, []byte) {
	t.Helper()
	key, path, keyData := testKey(t)
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v2/") {
			checkToken(t, r.Header.Get("Authorization"), &key.PublicKey, now)
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /v2/submissions":
			var asked struct{ Sha256, SubmissionName string }
			require.NoError(t, json.NewDecoder(r.Body).Decode(&asked))
			assert.Equal(t, "garam.dmg", asked.SubmissionName)
			sum := sha256.Sum256([]byte("the image"))
			assert.Equal(t, hex.EncodeToString(sum[:]), asked.Sha256)
			_, _ = io.WriteString(w, `{"data":{"id":"abc","attributes":{"awsAccessKeyId":"AK","awsSecretAccessKey":"SK","awsSessionToken":"ST","bucket":"bkt","object":"prod/AROAX:1111-22"}}}`)
		case "PUT /prod/AROAX:1111-22":
			if r.Header.Get("Authorization") != signedByS3(t, r) {
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, `<Error><Code>SignatureDoesNotMatch</Code></Error>`)
				return
			}
			assert.True(t, strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=AK/20270101/us-west-2/s3/aws4_request,"))
			assert.Equal(t, "ST", r.Header.Get("x-amz-security-token"))
			if a.refuse {
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, `<Error><Code>AccessDenied</Code><AWSAccessKeyId>AK</AWSAccessKeyId></Error>`)
				return
			}
			a.uploaded, _ = io.ReadAll(r.Body)
		case "GET /v2/submissions/abc":
			if a.unanswered > 0 {
				a.unanswered--
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = io.WriteString(w, `{"data":{"attributes":{"status":"`+a.answers[0]+`"}}}`)
			a.answers = a.answers[1:]
		case "GET /v2/submissions/abc/logs":
			_, _ = io.WriteString(w, `{"data":{"attributes":{"developerLogUrl":"`+server.URL+`/log"}}}`)
		case "GET /log":
			assert.Empty(t, r.Header.Get("Authorization"))
			_, _ = io.WriteString(w, `{"statusSummary":"from the log"}`)
		default:
			t.Errorf("unasked for: %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	signer, err := readSigner(path, "KEYID", "ISSUER")
	require.NoError(t, err)
	dmg := filepath.Join(t.TempDir(), "garam.dmg")
	require.NoError(t, os.WriteFile(dmg, []byte("the image"), 0o600))
	out := &bytes.Buffer{}
	return &notary{
		api: server.URL + "/v2",
		upload: func(bucket, object string) (string, error) {
			address, err := s3URL(bucket, object)
			if err != nil {
				return "", err
			}
			to, err := url.Parse(address)
			require.NoError(t, err)
			to.Scheme, to.Host = "http", strings.TrimPrefix(server.URL, "http://")
			return to.String(), nil
		},
		client: server.Client(),
		signer: signer,
		now:    func() time.Time { return now },
		out:    out,
	}, out, dmg, keyData
}

func TestNotarize_UploadsWaitsAndPrintsTheLog(t *testing.T) {
	a := &apple{answers: []string{"In Progress", "Accepted"}}
	n, out, dmg, keyData := start(t, a)

	require.NoError(t, n.notarize(context.Background(), dmg))

	assert.Equal(t, "the image", string(a.uploaded))
	assert.Contains(t, out.String(), "from the log")
	assert.Contains(t, out.String(), "Accepted")
	assert.NotContains(t, out.String(), "eyJ", "a token")
	assert.NotContains(t, out.String(), strings.Split(string(keyData), "\n")[1], "the key")
}

func TestNotarize_AsksAgainWhereAStatusAskFails(t *testing.T) {
	n, out, dmg, _ := start(t, &apple{answers: []string{"Accepted"}, unanswered: statusTries - 1})

	require.NoError(t, n.notarize(context.Background(), dmg))

	assert.Contains(t, out.String(), "Accepted")
}

func TestNotarize_WaitsAgainForASubmissionByItsID(t *testing.T) {
	a := &apple{answers: []string{"Accepted"}, unanswered: statusTries}
	n, out, _, _ := start(t, a)

	require.ErrorContains(t, n.await(context.Background(), "abc"), "-id abc")
	require.NoError(t, n.await(context.Background(), "abc"))

	assert.Contains(t, out.String(), "Accepted")
	assert.Nil(t, a.uploaded)
}

func TestRun_TakesAnImageOrASubmissionAndNotBoth(t *testing.T) {
	for _, c := range [][2]string{{"", ""}, {"garam.dmg", "abc"}} {
		err := run(context.Background(), io.Discard, c[0], c[1], "key.p8", "KEYID", "ISSUER")
		assert.ErrorContains(t, err, "one of -dmg and -id", c)
	}
}

func TestNotarize_FailsWhereAppleDoesNotAccept(t *testing.T) {
	n, out, dmg, _ := start(t, &apple{answers: []string{"Invalid"}})

	err := n.notarize(context.Background(), dmg)

	require.ErrorContains(t, err, `"Invalid"`)
	assert.Contains(t, out.String(), "from the log")
}

func TestNotarize_SaysS3sCodeAndNotTheKeyItEchoes(t *testing.T) {
	n, _, dmg, _ := start(t, &apple{refuse: true})

	err := n.notarize(context.Background(), dmg)

	require.ErrorContains(t, err, "403 AccessDenied")
	assert.NotContains(t, err.Error(), "AK")
}

func TestReadSigner_SaysNothingOfAFileThatIsNoKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "other")
	require.NoError(t, os.WriteFile(path, []byte("s3cr3t"), 0o600))

	_, err := readSigner(path, "KEYID", "ISSUER")

	require.Error(t, err)
	assert.NotContains(t, err.Error(), "s3cr3t")
}

func TestS3URL_SendsCredentialsToNoOtherHost(t *testing.T) {
	address, err := s3URL("notary-submissions-prod", "a b/key")
	require.NoError(t, err)
	assert.Equal(t, "https://notary-submissions-prod.s3.us-west-2.amazonaws.com/a%20b/key", address)
	address, err = s3URL("notary-submissions-prod", "prod/AROAX:1111")
	require.NoError(t, err)
	assert.Equal(t, "https://notary-submissions-prod.s3.us-west-2.amazonaws.com/prod/AROAX%3A1111", address)

	for _, bucket := range []string{"evil.example/", "a.b", "x@evil.example", ""} {
		_, err := s3URL(bucket, "key")
		assert.Error(t, err, bucket)
	}
}

// The example AWS publishes for Signature Version 4 on S3 ("GET Object").
func TestSign_MatchesAWSsExample(t *testing.T) {
	request, err := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	require.NoError(t, err)
	empty := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	request.Header.Set("Range", "bytes=0-9")
	request.Header.Set("x-amz-content-sha256", empty)

	sign(request, empty, credentials{accessKey: "AKIAIOSFODNN7EXAMPLE", secretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"},
		"us-east-1", time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))

	assert.Contains(t, request.Header.Get("Authorization"),
		"SignedHeaders=host;range;x-amz-content-sha256;x-amz-date,Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41")
}
