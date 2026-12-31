package toolproxy

import (
	"crypto/ecdsa"
	"errors"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	toolproxy "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
)

// tokenAudience is the audience of the tool tokens a proxy issues, which no other party takes
// (TOKEN-1).
const tokenAudience = "garam-tool-proxy-token"

// maxToken bounds a tool token read, as one this proxy issues is a few hundred bytes.
const maxToken = 4 << 10

// tokenClaims are a tool token's: its bot, by UID in sub, and its tool.
type tokenClaims struct {
	jwt.Claims
	Namespace string `json:"ns"`
	Name      string `json:"name"`
	Tool      string `json:"tool"`
	// Way is the opening of the way the token is of, empty for a token of none.
	Way string `json:"way,omitempty"`
}

// tokens signs tool tokens with one key, and takes those of it and of the keys it replaced (TOKEN-2).
type tokens struct {
	signing  *ecdsa.PrivateKey
	previous []*ecdsa.PublicKey
}

func (k *tokens) issue(bot Bot, tool, way string, now time.Time, life time.Duration) (string, error) {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: k.signing}, (&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		return "", err
	}
	return jwt.Signed(signer).Claims(tokenClaims{
		Claims: jwt.Claims{
			Subject: bot.UID, Audience: jwt.Audience{tokenAudience},
			IssuedAt: jwt.NewNumericDate(now), Expiry: jwt.NewNumericDate(now.Add(life)),
		},
		Namespace: bot.Namespace, Name: bot.Name, Tool: tool, Way: way,
	}).Serialize()
}

// formedAsToolToken is whether token has the form of the tokens issue signs, whoever signed it: what a
// relay asks before it reads a call's body, its issuer alone holding the key (CTRL-4).
func formedAsToolToken(token string) bool {
	if token == "" || len(token) > maxToken {
		return false
	}
	parsed, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		return false
	}
	var claims tokenClaims
	return parsed.UnsafeClaimsWithoutVerification(&claims) == nil &&
		claims.Audience.Contains(tokenAudience) && claims.Subject != "" && claims.Tool != ""
}

// verify answers the bot, the tool and the way of token, where one of the keys signed it, it is of tokenAudience,
// has not expired and lives at most an hour (CALL-2).
func (k *tokens) verify(token string, now time.Time) (_ Bot, tool, way string, _ error) {
	if token == "" || len(token) > maxToken {
		return Bot{}, "", "", errors.New("the token is missing or too long")
	}
	parsed, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		return Bot{}, "", "", err
	}
	var claims tokenClaims
	err = parsed.Claims(&k.signing.PublicKey, &claims)
	for _, key := range k.previous {
		if err == nil {
			break
		}
		err = parsed.Claims(key, &claims)
	}
	if err != nil {
		return Bot{}, "", "", err
	}
	if err := claims.ValidateWithLeeway(jwt.Expected{AnyAudience: jwt.Audience{tokenAudience}, Time: now}, 0); err != nil {
		return Bot{}, "", "", err
	}
	if claims.Expiry == nil || claims.IssuedAt == nil || !now.Before(claims.Expiry.Time()) ||
		claims.Expiry.Time().Sub(claims.IssuedAt.Time()) > toolproxy.MaxTokenLife {
		return Bot{}, "", "", errors.New("the token has expired, or lives past an hour")
	}
	return Bot{Namespace: claims.Namespace, Name: claims.Name, UID: claims.Subject}, claims.Tool, claims.Way, nil
}
