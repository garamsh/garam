package hostedbot_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/hostedbot"
	hostedsqlite "github.com/garamsh/garam/garam-desktop/internal/hostedbot/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/errorx"
)

// platform is a garam.sh that notes each call and fails the call named
// in fail once.
type platform struct {
	steps     *[]string
	state     string
	approvals []hostedbot.Approval
	fail      string
	revoked   bool
}

func (p *platform) failing(step string) error {
	*p.steps = append(*p.steps, step)
	if p.fail == step {
		p.fail = ""
		return errorx.New(errorx.KindUnavailable, step+" failed")
	}
	return nil
}

func (p *platform) Requests(context.Context) ([]hostedbot.Request, error) {
	return []hostedbot.Request{{ID: "q1", Organization: "acme", Name: "Ada", SOUL: "Help.", State: p.state, Bot: "grn:acme/bot/ada"}}, nil
}

func (p *platform) Approve(_ context.Context, request string, a hostedbot.Approval) (hostedbot.Approved, error) {
	p.approvals = append(p.approvals, a)
	if err := p.failing("approve"); err != nil {
		return hostedbot.Approved{}, err
	}
	return hostedbot.Approved{Agent: "grn:acme/bot/ada", Supervisor: "grn:acme/supervisor/pc", EnrollmentURL: "https://machine.example/agent-enrollments"}, nil
}

func (p *platform) Enroll(_ context.Context, _, secret, _ string) (string, error) {
	if err := p.failing("enroll"); err != nil {
		return "", err
	}
	if secret == "" {
		return "", errorx.New(errorx.KindUnauthenticated, "no secret")
	}
	return "garam_sc_credential", nil
}

func (p *platform) SetIsolation(context.Context, string, string) error { return p.failing("isolation") }

func (p *platform) GiveBack(context.Context, string) error {
	p.revoked = true
	return p.failing("give back")
}

// keyring is the keyring in memory, which notes when the supervisor
// credential arrived.
type keyring struct {
	steps  *[]string
	values map[string]string
}

func (k *keyring) Set(_ context.Context, name, value string) error {
	*k.steps = append(*k.steps, "keep "+filepath.Base(name))
	k.values[name] = value
	return nil
}

func (k *keyring) Get(_ context.Context, name string) (string, error) {
	v, ok := k.values[name]
	if !ok {
		return "", errorx.New(errorx.KindNotFound, "no "+name)
	}
	return v, nil
}

func (k *keyring) Delete(_ context.Context, name string) error {
	delete(k.values, name)
	return nil
}

// hub is the local hub, whose bots are participants of db so that the
// hosting can name them.
type hub struct {
	steps *[]string
	db    *sql.DB
	made  int
	fail  string
}

func (h *hub) step(step string) error {
	*h.steps = append(*h.steps, step)
	if h.fail == step {
		h.fail = ""
		return errorx.New(errorx.KindUnavailable, step+" failed")
	}
	return nil
}

func (h *hub) CreateBot(ctx context.Context, name, _, _ string) (string, error) {
	if err := h.step("create"); err != nil {
		return "", err
	}
	h.made++
	_, err := h.db.ExecContext(ctx, "INSERT INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, 'bot')", "ada", name)
	return "ada", err
}
func (h *hub) Tag(context.Context, string, string) error   { return h.step("tag") }
func (h *hub) Contain(context.Context, string) error       { return h.step("contain") }
func (h *hub) Release(context.Context, string) error       { return h.step("release") }
func (h *hub) Untag(context.Context, string, string) error { return h.step("untag") }
func (h *hub) Remove(context.Context, string) error        { return h.step("remove") }
func (h *hub) Halt(context.Context, string) error          { return h.step("halt") }
func (h *hub) Run(context.Context, string) error           { return h.step("run") }
func (h *hub) Isolation(context.Context, string) (string, error) {
	return "isolated", h.step("read isolation")
}

type fixture struct {
	service  hostedbot.Service
	platform *platform
	keyring  *keyring
	hub      *hub
	steps    *[]string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	steps := &[]string{}
	f := fixture{
		platform: &platform{steps: steps, state: hostedbot.RequestAccepted},
		keyring:  &keyring{steps: steps, values: map[string]string{}},
		hub:      &hub{steps: steps, db: db},
		steps:    steps,
	}
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	f.service = hostedbot.NewService(hostedsqlite.New(db), f.platform, f.keyring, f.hub,
		func() string { return "Ada's PC" }, func() time.Time { return now })
	return f
}

func TestHost_MakesTheBotThenHoldsTheCredentialLast(t *testing.T) {
	f := newFixture(t)

	h, err := f.service.Host(t.Context(), "q1")
	require.NoError(t, err)

	assert.Equal(t, []string{
		"keep bootstrap", "approve", "create", "tag", "contain", "enroll", "keep supervisor", "release", "read isolation", "isolation",
	}, *f.steps, "the credential comes after the bot is contained and before it is released, and the isolation is told last")
	assert.Equal(t, hostedbot.StateHosting, h.State)
	assert.True(t, h.Credentialed)
	assert.Equal(t, "isolated", h.Isolation)
	assert.Equal(t, "grn:acme/supervisor/pc", h.Supervisor)
	assert.Equal(t, map[string]string{"hosted-bot/" + h.ID + "/supervisor": "garam_sc_credential"}, f.keyring.values,
		"the spent bootstrap secret is forgotten, and the supervisor credential is in the keyring alone")
	require.Len(t, f.platform.approvals, 1)
	assert.Equal(t, "Ada's PC", f.platform.approvals[0].HostName)
	assert.Len(t, f.platform.approvals[0].SecretSHA256, 64)
}

func TestHost_ARetryAfterAFailureMakesNoSecondBotAndSendsTheSameApproval(t *testing.T) {
	for _, step := range []string{"approve", "enroll", "isolation"} {
		t.Run(step, func(t *testing.T) {
			f := newFixture(t)
			f.platform.fail = step

			_, err := f.service.Host(t.Context(), "q1")
			require.Error(t, err)
			require.NoError(t, f.service.Resume(t.Context()))
			h, err := f.service.Host(t.Context(), "q1")
			require.NoError(t, err)

			assert.Equal(t, 1, f.hub.made, "one bot, however often it is tried")
			assert.True(t, h.Credentialed)
			for _, a := range f.platform.approvals {
				assert.Equal(t, f.platform.approvals[0], a, "a retry sends the approval it kept")
			}
		})
	}
}

func TestHost_RefusesARequestNotAccepted(t *testing.T) {
	f := newFixture(t)
	f.platform.state = "asked"

	_, err := f.service.Host(t.Context(), "q1")

	require.ErrorIs(t, err, hostedbot.ErrNotAccepted)
	assert.Empty(t, *f.steps)
}

func TestStop_KeepsTheSupervisorAndReturnRevokesIt(t *testing.T) {
	f := newFixture(t)
	h, err := f.service.Host(t.Context(), "q1")
	require.NoError(t, err)
	*f.steps = nil

	h, err = f.service.Stop(t.Context(), h.ID)
	require.NoError(t, err)
	assert.Equal(t, hostedbot.StateStopped, h.State)
	assert.Equal(t, []string{"halt"}, *f.steps, "a stop asks nothing of the platform")
	assert.Contains(t, f.keyring.values, "hosted-bot/"+h.ID+"/supervisor")
	org, state, found, err := f.service.Standing(t.Context(), "ada")
	require.NoError(t, err)
	assert.Equal(t, []any{"acme", hostedbot.StateStopped, true}, []any{org, state, found})

	h, err = f.service.Start(t.Context(), h.ID)
	require.NoError(t, err)
	assert.Equal(t, hostedbot.StateHosting, h.State)
	assert.Equal(t, 1, f.hub.made)

	*f.steps = nil
	h, err = f.service.Return(t.Context(), h.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"give back", "untag", "remove"}, *f.steps, "the platform revokes before the PC forgets")
	assert.True(t, f.platform.revoked)
	assert.Equal(t, hostedbot.StateReturned, h.State)
	assert.True(t, h.Removed)
	assert.Empty(t, f.keyring.values)
}

func TestReturn_AFailedRevokeKeepsTheBotHosted(t *testing.T) {
	f := newFixture(t)
	h, err := f.service.Host(t.Context(), "q1")
	require.NoError(t, err)
	f.platform.fail = "give back"

	_, err = f.service.Return(t.Context(), h.ID)
	require.Error(t, err)

	h, err = f.service.Stop(t.Context(), h.ID)
	require.NoError(t, err, "still hosted: the PC does not pretend a revoke it was refused")
	assert.Contains(t, f.keyring.values, "hosted-bot/"+h.ID+"/supervisor")
}

func TestLeave_DropsTheKeyWhateverThePlatformAnswers(t *testing.T) {
	f := newFixture(t)
	h, err := f.service.Host(t.Context(), "q1")
	require.NoError(t, err)
	f.platform.fail = "give back"

	err = f.service.Leave(t.Context(), "acme")

	require.Error(t, err, "the revoke the platform refused is answered")
	assert.Empty(t, f.keyring.values)
	all, err := f.service.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, hostedbot.StateReturned, all[0].State)
	assert.True(t, all[0].Removed)
	_ = h
}
