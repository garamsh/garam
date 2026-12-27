package remote

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/asn1"
	"math/big"
	"slices"

	"github.com/garamsh/garam/lib/errorx"
)

// Purpose says what a signature or a hash is for, so that one made for
// one thing is refused for every other.
type Purpose string

// The purposes of version 1.
const (
	PurposeDeviceID   Purpose = "device-id"
	PurposeListEntry  Purpose = "list-entry"
	PurposeKeys       Purpose = "key-document"
	PurposeOffer      Purpose = "approval-offer"
	PurposeCommitment Purpose = "approval-commit"
	PurposeQRCode     Purpose = "approval-qr"
	PurposeNumbers    Purpose = "approval-numbers"
	PurposeLeaving    Purpose = "leaving"
	PurposeSession    Purpose = "session"
	PurposeEnvelope   Purpose = "envelope"
	PurposeSeal       Purpose = "seal"
	PurposeSend       Purpose = "send-approval"
)

// Input is what is signed or hashed for p over data.
func (p Purpose) Input(data ...[]byte) []byte {
	b := append([]byte("remote-devices/v1/"+string(p)), 0)
	return append(b, bytes.Join(data, nil)...)
}

// Hash is SHA-256 of the input of p over data.
func (p Purpose) Hash(data ...[]byte) Hash { return sha256.Sum256(p.Input(data...)) }

// Signed is a document and its signature.
type Signed struct {
	Document  Bytes `json:"document"`
	Signature Bytes `json:"signature"`
}

func (s Signed) clone() Signed {
	return Signed{Document: slices.Clone(s.Document), Signature: slices.Clone(s.Signature)}
}

// signDocument writes document and signs it for p. The key is a P-256
// one that signs as every crypto.Signer of ECDSA does.
func signDocument(p Purpose, document any, key crypto.Signer) (Signed, error) {
	b, err := Encode(document)
	if err != nil {
		return Signed{}, err
	}
	if len(b) > MaxDocument {
		return Signed{}, ErrSize
	}
	signature, err := sign(p, b, key)
	if err != nil {
		return Signed{}, err
	}
	return Signed{Document: b, Signature: signature}, nil
}

func sign(p Purpose, document []byte, key crypto.Signer) ([]byte, error) {
	digest := p.Hash(document)
	der, err := key.Sign(rand.Reader, digest[:], crypto.SHA256)
	if err != nil {
		return nil, errorx.Wrap(err, "sign for "+string(p), errorx.KindInternal)
	}
	var pair struct{ R, S *big.Int }
	if rest, err := asn1.Unmarshal(der, &pair); err != nil || len(rest) > 0 ||
		pair.R.Sign() <= 0 || pair.S.Sign() <= 0 || pair.R.BitLen() > 256 || pair.S.BitLen() > 256 {
		return nil, errorx.New(errorx.KindInternal, "the key did not sign with P-256")
	}
	signature := make([]byte, 64)
	pair.R.FillBytes(signature[:32])
	pair.S.FillBytes(signature[32:])
	return signature, nil
}

// verify says whether signature is key's over document for p.
func verify(p Purpose, document, signature, key []byte) bool {
	public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), key)
	if err != nil || len(signature) != 64 {
		return false
	}
	digest := p.Hash(document)
	r, s := new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])
	return ecdsa.Verify(public, digest[:], r, s)
}
