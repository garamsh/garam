package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"time"
)

// tokenLife is how long a token is good for. Apple refuses one that is
// good for more than 20 minutes.
const tokenLife = 15 * time.Minute

// signer makes the tokens an App Store Connect team key speaks with.
type signer struct {
	key           *ecdsa.PrivateKey
	keyID, issuer string
}

// readSigner reads the .p8 file at path. What it fails with says nothing
// of what the file holds.
func readSigner(path, keyID, issuer string) (signer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return signer{}, err
	}
	notAKey := errors.New("the key file is not an App Store Connect API key")
	block, _ := pem.Decode(data)
	if block == nil {
		return signer{}, notAKey
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return signer{}, notAKey
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return signer{}, notAKey
	}
	return signer{key: key, keyID: keyID, issuer: issuer}, nil
}

// token is a JSON Web Token signed with ES256.
func (s signer) token(now time.Time) (string, error) {
	part := func(v any) (string, error) {
		data, err := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(data), err
	}
	header, err := part(map[string]string{"alg": "ES256", "kid": s.keyID, "typ": "JWT"})
	if err != nil {
		return "", err
	}
	claims, err := part(map[string]any{
		"iss": s.issuer, "aud": "appstoreconnect-v1",
		"iat": now.Unix(), "exp": now.Add(tokenLife).Unix(),
	})
	if err != nil {
		return "", err
	}
	signed := header + "." + claims
	sum := sha256.Sum256([]byte(signed))
	r, ss, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
	if err != nil {
		return "", err
	}
	// The signature is the two numbers, 32 bytes each.
	both := make([]byte, 64)
	r.FillBytes(both[:32])
	ss.FillBytes(both[32:])
	return signed + "." + base64.RawURLEncoding.EncodeToString(both), nil
}
