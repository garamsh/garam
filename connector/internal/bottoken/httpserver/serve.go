package httpserver

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	// timeout bounds reading a request, and the drain at the end.
	timeout = 10 * time.Second
	// answerTimeout bounds a request's answer, which waits for the
	// daemon and for garam.
	answerTimeout = time.Minute
	// idleTimeout ends a connection with no request on it.
	idleTimeout = time.Minute
)

// Serve serves handler on listener under certificates until ctx ends,
// and answers ctx's error where it ended with nothing else wrong.
func Serve(ctx context.Context, listener net.Listener, handler http.Handler,
	certificates *Certificates, log *slog.Logger) error {
	server := &http.Server{
		Handler: handler,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13,
			GetCertificate: certificates.get},
		ReadHeaderTimeout: timeout,
		ReadTimeout:       timeout,
		WriteTimeout:      answerTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	served := make(chan error, 1)
	go func() { served <- server.ServeTLS(listener, "", "") }()
	select {
	case err := <-served:
		return errorx.Wrap(err, "serve bot tokens")
	case <-ctx.Done():
	}
	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	err := server.Shutdown(drain)
	if ended := <-served; !errors.Is(ended, http.ErrServerClosed) {
		err = errors.Join(err, ended)
	}
	if err != nil {
		return errorx.Wrap(err, "stop serving bot tokens")
	}
	return ctx.Err()
}
