package bottoken

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/garamsh/garam/bot/operator/internal/certificate"
)

// serving is the certificate answered to every handshake. Its key exists only in this process.
type serving struct {
	mu   sync.Mutex
	cert *tls.Certificate
}

func (s *serving) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cert, nil
}

func (s *serving) set(cert *tls.Certificate) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cert = cert
}

func (s *service) Serve(ctx context.Context, listener net.Listener) error {
	current, err := s.begin(ctx)
	if err != nil {
		return err
	}
	if err := s.publish(ctx, certificate.Bundle(current)); err != nil {
		return nil
	}
	// The pins begin with the server and not with a Bot's first call, or a credential issued between the two
	// would be refused. One that cannot be read begins with the first call that can.
	if err := s.credentials.openAll(ctx); err != nil {
		s.cfg.Log.Warn("the key pins are not read", "error", err)
	}
	served := &serving{cert: current}
	server := &http.Server{
		Handler:           s.handler(),
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS13, GetCertificate: served.get},
		ReadHeaderTimeout: readTimeout,
		// A failed handshake is most often a process that does not trust the certificate yet.
		ErrorLog: slog.NewLogLogger(s.cfg.Log.Handler(), slog.LevelWarn),
	}
	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error {
		if err := server.ServeTLS(listener, "", ""); !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})
	group.Go(func() error {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), readTimeout)
		defer cancel()
		return server.Shutdown(shutdown)
	})
	if s.cfg.RelayListener != nil {
		relayed := &http.Server{
			Handler: s.cfg.Relayed, TLSConfig: server.TLSConfig.Clone(), ReadHeaderTimeout: readTimeout,
			ErrorLog: server.ErrorLog,
		}
		group.Go(func() error {
			if err := relayed.ServeTLS(s.cfg.RelayListener, "", ""); !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		})
		group.Go(func() error {
			<-ctx.Done()
			shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), readTimeout)
			defer cancel()
			return relayed.Shutdown(shutdown)
		})
	}
	group.Go(func() error { return s.renew(ctx, served, current) })
	return group.Wait()
}

// renew replaces the serving certificate once two thirds of its validity have passed. The successor is
// published beside it first, and served only after Propagation, so a bot's process trusts it before it
// is answered (T-1). Until the successor is published, the current certificate is served: a failure
// never stops the server.
func (s *service) renew(ctx context.Context, served *serving, current *tls.Certificate) error {
	for {
		due := current.Leaf.NotAfter.Add(-s.cfg.Validity / 3).Sub(s.cfg.Now())
		if err := sleep(ctx, due); err != nil {
			return nil
		}
		next, err := s.issue()
		if err != nil {
			// The system's randomness failing is not cured by waiting; the current certificate is kept.
			s.cfg.Log.Error("no next serving certificate", "error", err)
			return err
		}
		if err := s.publish(ctx, certificate.Bundle(next, current)); err != nil {
			return nil
		}
		if err := sleep(ctx, s.cfg.Propagation); err != nil {
			return nil
		}
		served.set(next)
		// Kept once it is served, not before: a restart in the propagation delay serves the current
		// certificate, which every bot's process trusts, and publishes it alone.
		s.keep(ctx, next)
		s.cfg.Log.Info("serving certificate replaced", "notAfter", next.Leaf.NotAfter)
		current = next
	}
}

// The back-off between failed publishes, doubling from the first to the last.
const (
	firstPublishBackoff = time.Second
	lastPublishBackoff  = time.Minute
)

// publish writes bundle to the trust store, again after a back-off until it is written or ctx ends,
// when it answers ctx's error.
func (s *service) publish(ctx context.Context, bundle []byte) error {
	wait := firstPublishBackoff
	for {
		err := s.cfg.Trust.Publish(ctx, bundle)
		if err == nil {
			return nil
		}
		s.cfg.Log.Warn("the serving certificates were not published; publishing them again", "error", err,
			"wait", wait)
		if err := sleep(ctx, wait); err != nil {
			return err
		}
		wait = min(2*wait, lastPublishBackoff)
	}
}

// begin answers the certificate to serve first: the one the Certificates kept, while it names the
// DNSNames and is more than a third of its validity from expiring, else a new one, which it keeps. A restart
// serving the certificate it had keeps every bot's process, and the gateways, trusting the server (ADR 0124).
func (s *service) begin(ctx context.Context) (*tls.Certificate, error) {
	if s.cfg.Certificates != nil {
		kept, err := s.cfg.Certificates.Load(ctx)
		switch {
		case err != nil:
			s.cfg.Log.Warn("the kept serving certificate was not read; a new one is made", "error", err)
		case kept == nil:
		case s.usable(kept):
			s.cfg.Log.Info("serving the kept certificate again", "notAfter", kept.Leaf.NotAfter)
			return kept, nil
		default:
			s.cfg.Log.Info("the kept serving certificate is not used again; a new one is made",
				"notAfter", kept.Leaf.NotAfter)
		}
	}
	current, err := s.issue()
	if err != nil {
		return nil, err
	}
	s.keep(ctx, current)
	return current, nil
}

// usable answers whether a kept certificate is served again: it names every one of DNSNames and its
// renewal is not yet due.
func (s *service) usable(kept *tls.Certificate) bool {
	for _, name := range s.cfg.DNSNames {
		if kept.Leaf.VerifyHostname(name) != nil {
			return false
		}
	}
	return kept.Leaf.NotAfter.Add(-s.cfg.Validity / 3).After(s.cfg.Now())
}

// keep writes the certificate to the Certificates. A failure is logged and no more: the certificate is
// served all the same, and a restart then makes a new one, as it does where nothing is kept.
func (s *service) keep(ctx context.Context, cert *tls.Certificate) {
	if s.cfg.Certificates == nil {
		return
	}
	if err := s.cfg.Certificates.Save(ctx, cert); err != nil && ctx.Err() == nil {
		s.cfg.Log.Warn("the serving certificate was not kept", "error", err)
	}
}

// issue makes a key and a certificate it signs itself, valid for Validity under DNSNames.
func (s *service) issue() (*tls.Certificate, error) {
	return certificate.Issue("garam-connector bot token", s.cfg.DNSNames, s.cfg.Now(), s.cfg.Validity)
}

// sleep waits d, or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
