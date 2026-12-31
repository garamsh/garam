package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// region is where the notary's bucket is.
const region = "us-west-2"

type credentials struct{ accessKey, secretKey, sessionToken string }

var bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)

// s3URL is where the object is put. The bucket's name becomes part of the
// host the credentials are sent to, so it is held to a bucket's shape.
func s3URL(bucket, object string) (string, error) {
	if !bucketName.MatchString(bucket) || object == "" {
		return "", fmt.Errorf("apple named no place to upload to")
	}
	u := url.URL{Scheme: "https", Host: bucket + ".s3." + region + ".amazonaws.com", Path: "/" + object, RawPath: "/" + escapeKey(object)}
	return u.String(), nil
}

// escapeKey writes an object's name as Signature Version 4 signs it: S3
// encodes every byte but these, more than Go's URL does, and refuses a
// signature made over the path written any other way.
func escapeKey(object string) string {
	var out strings.Builder
	for _, b := range []byte(object) {
		switch {
		case 'a' <= b && b <= 'z', 'A' <= b && b <= 'Z', '0' <= b && b <= '9', strings.IndexByte("-._~/", b) >= 0:
			out.WriteByte(b)
		default:
			fmt.Fprintf(&out, "%%%02X", b)
		}
	}
	return out.String()
}

// put sends the image to S3 in one request, which S3 takes up to 5 GB.
func (n *notary) put(ctx context.Context, address string, image []byte, digest string, with credentials) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, address, bytes.NewReader(image))
	if err != nil {
		return err
	}
	request.Header.Set("x-amz-content-sha256", digest)
	request.Header.Set("x-amz-security-token", with.sessionToken)
	sign(request, digest, with, region, n.now())
	response, err := n.client.Do(request)
	if err != nil {
		return fmt.Errorf("the upload did not reach S3: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		// S3's answer repeats the key it was asked with; its code alone
		// is said.
		var refused struct{ Code string }
		_ = xml.NewDecoder(io.LimitReader(response.Body, 1<<16)).Decode(&refused)
		return fmt.Errorf("the upload was answered %d %s", response.StatusCode, refused.Code)
	}
	return nil
}

// sign adds AWS Signature Version 4 to a request for S3, over its host
// and every header it carries.
func sign(request *http.Request, digest string, with credentials, region string, now time.Time) {
	stamp := now.UTC().Format("20060102T150405Z")
	request.Header.Set("x-amz-date", stamp)

	headers := map[string]string{"host": request.URL.Host}
	for name, values := range request.Header {
		headers[strings.ToLower(name)] = strings.TrimSpace(values[0])
	}
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	slices.Sort(names)
	var canonical strings.Builder
	for _, name := range names {
		canonical.WriteString(name + ":" + headers[name] + "\n")
	}
	signed := strings.Join(names, ";")

	hashed := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:])
	}
	mac := func(key []byte, s string) []byte {
		h := hmac.New(sha256.New, key)
		h.Write([]byte(s))
		return h.Sum(nil)
	}
	scope := stamp[:8] + "/" + region + "/s3/aws4_request"
	asked := strings.Join([]string{
		request.Method, request.URL.EscapedPath(), request.URL.RawQuery, canonical.String(), signed, digest,
	}, "\n")
	key := []byte("AWS4" + with.secretKey)
	for _, part := range []string{stamp[:8], region, "s3", "aws4_request"} {
		key = mac(key, part)
	}
	signature := hex.EncodeToString(mac(key, "AWS4-HMAC-SHA256\n"+stamp+"\n"+scope+"\n"+hashed(asked)))
	request.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+with.accessKey+"/"+scope+
		",SignedHeaders="+signed+",Signature="+signature)
}
