package hostedbot

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// approvalLifetime is how long an approval this PC makes stays
// spendable: long enough for the enrollment that follows at once, and
// for a retry after a failure.
const approvalLifetime = time.Hour

// Service is what the app does with the bots this PC hosts for
// organizations.
type Service interface {
	// Host hosts the bot of the accepted request on this PC: it approves
	// the PC, makes the local bot, tags and contains it, spends the
	// approval for the supervisor credential, which the keyring alone
	// keeps, and tells the organization how the bot is isolated. A step
	// that fails is repeated from where it stopped by the next Host or
	// Resume, so a retry makes no second bot.
	Host(ctx context.Context, request string) (Hosting, error)
	// List answers this PC's hostings, oldest first.
	List(ctx context.Context) ([]Hosting, error)
	// Stop stops the bot on this PC and keeps it, with its supervisor
	// and its credential.
	Stop(ctx context.Context, id string) (Hosting, error)
	// Start runs a stopped bot again.
	Start(ctx context.Context, id string) (Hosting, error)
	// Return gives the bot back: the platform revokes this PC's
	// supervisor, and the local bot, its tag and the keyring entries go.
	// The bot stays the organization's with no host.
	Return(ctx context.Context, id string) (Hosting, error)
	// Leave gives back, on this PC, every bot it hosts for the
	// organization this PC left: its keyring entries, tag and local bot
	// go whatever the platform answers, since a PC that left an
	// organization holds none of its bots' keys. The platform is asked
	// to revoke each supervisor, and what it could not revoke is
	// answered as the error, for an administrator to revoke.
	Leave(ctx context.Context, organization string) error
	// Resume finishes what each hosting lacks, after a restart or a
	// failure: a hosting goes on to its credential, a returned one to
	// its clean-up. A hosting that fails does not stop the others.
	Resume(ctx context.Context) error
	// Standing answers the organization bot is hosted for and the
	// hosting's state, and whether bot is a hosted bot at all.
	Standing(ctx context.Context, bot string) (organization string, state State, found bool, err error)
}

type service struct {
	repository  Repository
	platform    Platform
	credentials Credentials
	hub         Hub
	host        func() string
	now         func() time.Time
}

// NewService returns the Service over its parts. host answers what the
// organization calls this PC; now tells the time.
func NewService(
	repository Repository, platform Platform, credentials Credentials, hub Hub, host func() string,
	now func() time.Time,
) Service {
	return &service{repository: repository, platform: platform, credentials: credentials, hub: hub, host: host, now: now}
}

func (s *service) List(ctx context.Context) ([]Hosting, error) {
	return s.repository.List(ctx)
}

func (s *service) Standing(ctx context.Context, bot string) (string, State, bool, error) {
	h, ok, err := s.repository.ByBot(ctx, bot)
	if err != nil || !ok {
		return "", "", false, err
	}
	return h.Organization, h.State, true, nil
}

func (s *service) Host(ctx context.Context, request string) (Hosting, error) {
	all, err := s.platform.Requests(ctx)
	if err != nil {
		return Hosting{}, err
	}
	var q Request
	for _, r := range all {
		if r.ID == request {
			q = r
		}
	}
	if q.ID == "" || q.State != RequestAccepted {
		return Hosting{}, ErrNotAccepted
	}
	h, held, err := s.held(ctx, request)
	if err != nil {
		return Hosting{}, err
	}
	if !held {
		h = Hosting{
			ID: rand.Text(), Request: q.ID, Organization: q.Organization, Name: q.Name, SOUL: q.SOUL,
			Record: q.Bot, State: StateHosting, CreatedAt: s.now().UTC(),
		}
		if err := s.repository.Add(ctx, h); err != nil {
			return Hosting{}, err
		}
	}
	if h.State != StateHosting {
		return h, ErrState
	}
	return s.proceed(ctx, h)
}

// held answers the hosting of request this PC still holds: one given
// back is no longer, and hosting it again makes a new one.
func (s *service) held(ctx context.Context, request string) (Hosting, bool, error) {
	all, err := s.repository.List(ctx)
	if err != nil {
		return Hosting{}, false, err
	}
	for _, h := range all {
		if h.Request == request && h.State != StateReturned {
			return h, true, nil
		}
	}
	return Hosting{}, false, nil
}

// proceed makes what a hosting lacks, in the order the registered bots
// are made (ADR-0255): the approval, the bot, its tag and containment,
// the credential last, then the bot's own hosts and the isolation. The approval is kept before
// it is sent, so a retry sends the same one and the platform answers it
// again.
func (s *service) proceed(ctx context.Context, h Hosting) (Hosting, error) {
	var err error
	if !h.Credentialed {
		if h, err = s.approve(ctx, h); err != nil {
			return h, err
		}
	}
	if h.Bot == "" {
		bot, err := s.hub.CreateBot(ctx, h.Name, h.SOUL, "")
		if err != nil {
			return h, err
		}
		h.Bot = bot
		if err := s.repository.Save(ctx, h); err != nil {
			return h, err
		}
	}
	if err := s.hub.Tag(ctx, h.Organization, h.Bot); err != nil {
		return h, err
	}
	if !h.Credentialed {
		// Contained before the credential is held: a bot with none takes
		// nothing from the organization.
		if err := s.hub.Contain(ctx, h.Bot); err != nil {
			return h, err
		}
		if h, err = s.enroll(ctx, h); err != nil {
			return h, err
		}
	}
	if err := s.hub.Release(ctx, h.Bot); err != nil {
		return h, err
	}
	return s.isolate(ctx, h)
}

// approve has the platform hold this PC's approval. An approval that
// expired before it was spent is replaced by a new one with a new
// secret.
func (s *service) approve(ctx context.Context, h Hosting) (Hosting, error) {
	if h.Enrollment == "" || !s.now().Before(h.Expires) {
		secret := rand.Text() + rand.Text()
		if err := s.credentials.Set(ctx, bootstrapName(h.ID), secret); err != nil {
			return h, err
		}
		h.Enrollment, h.Expires, h.Approved = rand.Text(), s.now().Add(approvalLifetime).UTC().Truncate(time.Second), false
		if err := s.repository.Save(ctx, h); err != nil {
			return h, err
		}
	}
	if h.Approved {
		return h, nil
	}
	secret, err := s.credentials.Get(ctx, bootstrapName(h.ID))
	if err != nil {
		return h, err
	}
	sum := sha256.Sum256([]byte(secret))
	approved, err := s.platform.Approve(ctx, h.Request, Approval{
		Enrollment: h.Enrollment, HostName: s.host(), Expires: h.Expires, SecretSHA256: hex.EncodeToString(sum[:]),
	})
	if err != nil {
		return h, err
	}
	h.Record, h.Supervisor, h.EnrollmentURL, h.Approved = approved.Record, approved.Supervisor, approved.EnrollmentURL, true
	return h, s.repository.Save(ctx, h)
}

// enroll spends the approval. The credential goes to the keyring before
// the hosting says it is held, and the spent secret is forgotten. An
// approval the platform no longer takes is dropped, so the next try
// makes a new one.
func (s *service) enroll(ctx context.Context, h Hosting) (Hosting, error) {
	secret, err := s.credentials.Get(ctx, bootstrapName(h.ID))
	if err != nil {
		return h, err
	}
	credential, err := s.platform.Enroll(ctx, h.EnrollmentURL, secret, h.Enrollment)
	if errorx.IsKind(err, errorx.KindUnauthenticated) {
		h.Enrollment, h.Approved = "", false
		return h, errors.Join(err, s.repository.Save(ctx, h))
	}
	if err != nil {
		return h, err
	}
	if err := s.credentials.Set(ctx, supervisorName(h.ID), credential); err != nil {
		return h, err
	}
	h.Credentialed, h.Enrollment, h.Expires, h.Approved = true, "", time.Time{}, false
	if err := s.repository.Save(ctx, h); err != nil {
		return h, err
	}
	return h, s.credentials.Delete(ctx, bootstrapName(h.ID))
}

// isolate tells the organization how the bot is isolated here when that
// is not what it was last told.
func (s *service) isolate(ctx context.Context, h Hosting) (Hosting, error) {
	if h.Bot == "" || !h.Credentialed || h.State == StateReturned {
		return h, nil
	}
	now, err := s.hub.Isolation(ctx, h.Bot)
	if err != nil {
		return h, err
	}
	if now == h.Isolation {
		return h, nil
	}
	if err := s.platform.SetIsolation(ctx, h.Request, now); err != nil {
		return h, err
	}
	h.Isolation = now
	return h, s.repository.Save(ctx, h)
}

func (s *service) Stop(ctx context.Context, id string) (Hosting, error) {
	h, err := s.repository.Get(ctx, id)
	if err != nil {
		return Hosting{}, err
	}
	if h.State == StateStopped {
		return h, nil
	}
	if h.State != StateHosting || h.Bot == "" {
		return h, ErrState
	}
	if err := s.hub.Halt(ctx, h.Bot); err != nil {
		return h, err
	}
	h.State = StateStopped
	return h, s.repository.Save(ctx, h)
}

func (s *service) Start(ctx context.Context, id string) (Hosting, error) {
	h, err := s.repository.Get(ctx, id)
	if err != nil {
		return Hosting{}, err
	}
	if h.State != StateStopped {
		return h, ErrState
	}
	if err := s.hub.Run(ctx, h.Bot); err != nil {
		return h, err
	}
	h.State = StateHosting
	if err := s.repository.Save(ctx, h); err != nil {
		return h, err
	}
	return s.proceed(ctx, h)
}

func (s *service) Return(ctx context.Context, id string) (Hosting, error) {
	h, err := s.repository.Get(ctx, id)
	if err != nil {
		return Hosting{}, err
	}
	if h.State == StateReturned {
		return h, nil
	}
	// The platform revokes first: a supervisor this PC no longer holds
	// the bot through is ended there, not only forgotten here. One that
	// was never registered, or is gone, is nothing to revoke.
	if err := s.platform.GiveBack(ctx, h.Request); err != nil && !errorx.IsKind(err, errorx.KindNotFound) {
		return h, err
	}
	h.State, h.Credentialed, h.Removed = StateReturned, false, h.Bot == ""
	if err := s.repository.Save(ctx, h); err != nil {
		return h, err
	}
	return s.finish(ctx, h)
}

// finish takes a returned hosting's tag, keyring entries and local bot
// away. Each step answers nothing when it was done already.
func (s *service) finish(ctx context.Context, h Hosting) (Hosting, error) {
	if h.Bot != "" {
		if err := s.hub.Untag(ctx, h.Organization, h.Bot); err != nil {
			return h, err
		}
	}
	for _, name := range []string{bootstrapName(h.ID), supervisorName(h.ID)} {
		if err := s.credentials.Delete(ctx, name); err != nil {
			return h, err
		}
	}
	if h.Bot != "" {
		if err := s.hub.Remove(ctx, h.Bot); err != nil {
			return h, err
		}
	}
	h.Removed = true
	return h, s.repository.Save(ctx, h)
}

func (s *service) Leave(ctx context.Context, organization string) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, h := range all {
		if h.Organization != organization || h.State == StateReturned {
			continue
		}
		if err := s.platform.GiveBack(ctx, h.Request); err != nil && !errorx.IsKind(err, errorx.KindNotFound) {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("revoke this PC as the host of %q", h.Name)))
		}
		h.State, h.Credentialed, h.Removed = StateReturned, false, h.Bot == ""
		if err := s.repository.Save(ctx, h); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		if _, err := s.finish(ctx, h); err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("remove the hosted bot %q", h.Name)))
		}
	}
	return failed
}

func (s *service) Resume(ctx context.Context) error {
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, h := range all {
		switch {
		case h.State == StateReturned && !h.Removed:
			_, err = s.finish(ctx, h)
		case h.State == StateHosting:
			_, err = s.proceed(ctx, h)
		default:
			continue
		}
		if err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, fmt.Sprintf("resume the hosted bot %q", h.Name)))
		}
	}
	return failed
}
