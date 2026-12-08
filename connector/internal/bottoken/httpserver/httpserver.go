// Package httpserver serves interface 6 over TLS 1.3 on loopback.
package httpserver

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"

	v1alpha1 "github.com/garamsh/garam/bot/api/bot-token/v1alpha1"

	"github.com/garamsh/garam/connector/internal/bottoken"
)

// NewHandler answers interface 6's one call from service. This is the
// transport's one translation of the domain's refusals (T-3).
func NewHandler(service bottoken.Service, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+v1alpha1.TokenPath,
		func(w http.ResponseWriter, r *http.Request) {
			credential, bearer := strings.CutPrefix(
				r.Header.Get("Authorization"), "Bearer ")
			if !bearer {
				credential = ""
			}
			token, bot, err := service.Obtain(r.Context(), bottoken.Request{
				Credential: credential,
				Proofs:     r.Header.Values(v1alpha1.HeaderProof),
				Bots:       r.Header.Values(v1alpha1.HeaderBot),
			})
			if err != nil {
				refuse(w, log.With("bot", bot, "error", err), err)
				return
			}
			expires := int64(token.ExpiresIn.Seconds())
			log.Info("bot token answered", "bot", bot, "expiresIn", expires)
			write(w, http.StatusOK, v1alpha1.Token{AccessToken: token.Value,
				TokenType: token.Type, ExpiresIn: expires})
		})
	return recovered(mux, log)
}

func refuse(w http.ResponseWriter, log *slog.Logger, err error) {
	status := http.StatusServiceUnavailable
	body := v1alpha1.ErrorBody{Error: v1alpha1.CodeTemporarilyUnavailable}
	var proof *bottoken.ProofError
	var limited *bottoken.LimitedError
	switch {
	case errors.As(err, &proof):
		// A step of every exchange, not a fault.
		status, body.Error = http.StatusBadRequest, v1alpha1.Code(proof.Code)
		body.HTU = proof.TokenURL
		if proof.Nonce != "" {
			w.Header().Set(v1alpha1.HeaderNonce, proof.Nonce)
		}
	case errors.Is(err, bottoken.ErrCredential):
		status, body.Error = http.StatusUnauthorized,
			v1alpha1.CodeInvalidCredential
		log.Info("bot token refused")
	case errors.Is(err, bottoken.ErrUnknownBot):
		status, body.Error = http.StatusForbidden, v1alpha1.CodeUnknownBot
		log.Info("bot token refused")
	case errors.Is(err, bottoken.ErrRefused):
		status, body.Error = http.StatusForbidden, v1alpha1.CodeRefused
		log.Warn("bot token refused by garam")
	case errors.As(err, &limited):
		status = http.StatusTooManyRequests
		if limited.After > 0 {
			w.Header().Set(v1alpha1.HeaderRetryAfter,
				strconv.Itoa(int(math.Ceil(limited.After.Seconds()))))
		}
		log.Warn("bot token not exchanged")
	default:
		log.Warn("bot token not exchanged")
	}
	write(w, status, body)
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	// A write that fails is the client gone: there is no one to tell.
	_ = json.NewEncoder(w).Encode(body)
}

// recovered answers a panic 503 (T-3).
func recovered(next http.Handler, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Error("bot token handler panicked", "panic", v)
				write(w, http.StatusServiceUnavailable, v1alpha1.ErrorBody{
					Error: v1alpha1.CodeTemporarilyUnavailable})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
