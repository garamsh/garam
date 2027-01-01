package app

import (
	"context"
	"log/slog"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
)

// OrgErrands is what garam keeps of the person's bots and the errands
// they do for an organization's tasks.
type OrgErrands interface {
	ErrandBots(ctx context.Context) ([]document.ErrandBot, error)
	OrgAnswerErrand(ctx context.Context, errand, question string, d document.ErrandAnswerDraft) (document.Task, error)
	OrgRestartErrand(ctx context.Context, errand string, run int) (document.Task, error)
}

// Errands is what the page asks of the errands this PC runs.
// errand.Service is it.
type Errands interface {
	Unable(ctx context.Context, bot string) (errand.Reason, error)
	Passage(ctx context.Context, org, page, bot, question string) (errand.Passage, bool, error)
	Stopped(ctx context.Context, id string, run int) (errand.Reason, error)
	Touch()
}

// ErrandService is what the page calls for the errands of the person's
// bots. A task is given to a bot and taken back by WorkTaskService.
type ErrandService struct {
	orgs OrgErrands
	// errands runs the errands of this PC, whose ID is pc, nil where it
	// runs none.
	errands Errands
	pc      string
}

// ErrandOption sets what NewErrandService is not given positionally. It
// is no method: the page can call every one of those.
type ErrandOption func(*ErrandService)

// WithErrands has the bots of the PC pc say why they can do no errand,
// and what waits for one taken at once.
func WithErrands(errands Errands, pc string) ErrandOption {
	return func(s *ErrandService) { s.errands, s.pc = errands, pc }
}

// NewErrandService returns the service.
func NewErrandService(orgs OrgErrands, opts ...ErrandOption) *ErrandService {
	s := &ErrandService{orgs: orgs}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// waits has an errand that the page has just made wait taken now, where
// it is this PC's, rather than at garam's next answer.
func (s *ErrandService) waits(err error) {
	if err == nil && s.errands != nil {
		s.errands.Touch()
	}
}

// AnswerErrand keeps the person's answer to what their bot asked.
func (s *ErrandService) AnswerErrand(ctx context.Context, errand, question string, d document.ErrandAnswerDraft) (document.Task, error) {
	t, err := s.orgs.OrgAnswerErrand(ctx, errand, question, d)
	s.waits(err)
	return t, err
}

// RestartErrand has the person's bot start again on a stopped errand.
func (s *ErrandService) RestartErrand(ctx context.Context, errand string, run int) (document.Task, error) {
	t, err := s.orgs.OrgRestartErrand(ctx, errand, run)
	s.waits(err)
	return t, err
}

// ErrandBots answers the person's personal bots, to give a task to. One
// of this PC says why it can do none now, where the PC's daemon tells.
func (s *ErrandService) ErrandBots(ctx context.Context) ([]document.ErrandBot, error) {
	bots, err := s.orgs.ErrandBots(ctx)
	if err != nil || s.errands == nil {
		return bots, err
	}
	for i, b := range bots {
		if b.PCID != s.pc {
			bots[i].Elsewhere = b.PCID != ""
			continue
		}
		reason, err := s.errands.Unable(ctx, b.Name)
		if err != nil {
			slog.WarnContext(ctx, "whether a bot can do an errand was not read", "error", err)
			continue
		}
		bots[i].Unable = string(reason)
	}
	return bots, nil
}

// ErrandStopped answers why the errand's last run ended without a word
// of its bot's, empty where this PC does not know it.
func (s *ErrandService) ErrandStopped(ctx context.Context, id string, run int) (string, error) {
	if s.errands == nil {
		return "", nil
	}
	reason, err := s.errands.Stopped(ctx, id, run)
	return string(reason), err
}

// ErrandPassage answers what question asks the person to let the bot, a
// GRN, write on the task at page: their own words, which this PC alone
// keeps. It is nil where this PC does not know them.
func (s *ErrandService) ErrandPassage(ctx context.Context, space, page, bot, question string) (*errand.Passage, error) {
	if s.errands == nil {
		return nil, nil
	}
	p, found, err := s.errands.Passage(ctx, space, page, bot, question)
	if err != nil || !found {
		return nil, err
	}
	return &p, nil
}
