package account

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	"github.com/garamsh/garam/lib/session"
)

// BotToken is garam's token for a bot, as its exchange answered it.
type BotToken struct {
	AccessToken string
	TokenType   string
	ExpiresIn   time.Duration
}

// ExchangeRefusal is garam's refusal of an exchange: its HTTP status,
// OAuth error and reason alone, never what garam said.
type ExchangeRefusal struct {
	Status int
	Code   string
	// Reason is garam's own word for which refusal it was, empty for none.
	Reason string
}

func (r *ExchangeRefusal) Error() string { return "garam refused the bot's token exchange" }

// ExchangeForBot exchanges the signed-in session for a token of the
// bot, a GRN, bound to proofJWK: the session's key signs the bot's
// assertion, which carries that key (garam-server ADR-0372). A session
// signed out, or bound to no key, is unauthenticated. A refusal garam
// answered is an *ExchangeRefusal. The token names the run that ctx
// names (botrun.Of).
func (p RegisteredBots) ExchangeForBot(ctx context.Context, bot string, proofJWK json.RawMessage, audience string, scope []string) (BotToken, error) {
	token, err := p.Client.session.ExchangeForBot(ctx, bot, botrun.Of(ctx), proofJWK, audience, scope)
	if refused, ok := errors.AsType[*session.ExchangeRefusal](err); ok {
		return BotToken{}, &ExchangeRefusal{Status: refused.Status, Code: refused.Code, Reason: refused.Reason}
	}
	if err != nil {
		return BotToken{}, err
	}
	return BotToken{AccessToken: token.AccessToken, TokenType: token.TokenType, ExpiresIn: token.ExpiresIn}, nil
}

// PersonalBot is a personal bot as garam holds it.
type PersonalBot struct {
	Name string
	GRN  string
	// Off says the bot is switched off: garam answers no exchange for it.
	Off bool
	// PC is the ID of the PC the record names, empty for a record of
	// before, which the first PC that declares the name takes.
	PC string
	// PCName is what that PC is called, to show, empty where garam has
	// none.
	PCName string
	// On says the bot's PC last told garam the bot was there.
	On bool
	// Registered is when garam first held the record.
	Registered time.Time
	// DisplayName is what people read as the bot's name, empty for a
	// record that has none and at a garam that keeps none.
	DisplayName string
	// AI is what garam was told the bot runs on, the zero AI for none.
	AI PersonalAI
	// Look is how the bot is drawn, the zero Look for a record that has
	// none and at a garam that keeps none.
	Look Look
}

// Look is the names of a bot's body colour and of what it wears on its
// head, on its face and holds, each empty where it has none (ADR-0403).
type Look struct {
	Color, Head, Face, Tool string
}

// Shown is what people see of a personal bot: the name its person typed
// for it and the look it is drawn with.
type Shown struct {
	Typed string
	Look  Look
	// AI is what the bot runs on, the zero AI where the place does not
	// say.
	AI PersonalAI
}

// PersonalAI is the engine a personal bot runs on, by its catalog ID,
// and the model, empty where the engine chooses (ADR-0416).
type PersonalAI struct {
	Engine string
	Model  string
}

// PersonalBots answers this PC's personal bots at garam, oldest first
// and one of a name: the record that names this PC, or else the oldest
// that names none, which is the one garam gives the PC when it declares
// the name. Another PC's are left out, so nothing here binds or
// switches one. It declares nothing. garam keeps the record, so this PC
// keeps none of its own.
func (p RegisteredBots) PersonalBots(ctx context.Context) ([]PersonalBot, error) {
	records, err := p.PersonalBotRecords(ctx)
	if err != nil {
		return nil, err
	}
	picked := map[string]PersonalBot{}
	for _, b := range records {
		if held, ok := picked[b.Name]; !ok || (held.PC == "" && b.PC != "") {
			picked[b.Name] = b
		}
	}
	return slices.DeleteFunc(records, func(b PersonalBot) bool { return picked[b.Name].GRN != b.GRN }), nil
}

// PersonalBotRecords answers every record this PC may delete, oldest
// first: those that name it, and those that name no PC. A name may have
// several.
func (p RegisteredBots) PersonalBotRecords(ctx context.Context) ([]PersonalBot, error) {
	listed, err := p.listPersonal(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(listed, func(b PersonalBot) bool { return b.PC != "" && b.PC != p.PC }), nil
}

// OtherPCBots answers the records that name another PC, oldest first.
func (p RegisteredBots) OtherPCBots(ctx context.Context) ([]PersonalBot, error) {
	listed, err := p.listPersonal(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(listed, func(b PersonalBot) bool { return b.PC == "" || b.PC == p.PC }), nil
}

// ErrDeletionUnknown is a deletion garam did not answer, so that the
// record may or may not be there.
var ErrDeletionUnknown = errors.New("the deletion was not answered")

// DeleteOtherPCBot has garam delete another PC's record of grn. One
// garam holds no longer is already deleted. A record of this PC's, or
// of none, is refused: its bot is deleted here, with its folders.
func (p RegisteredBots) DeleteOtherPCBot(ctx context.Context, grn string) error {
	listed, err := p.listPersonal(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(listed, func(b PersonalBot) bool { return b.GRN == grn })
	if i < 0 {
		return nil
	}
	if pc := listed[i].PC; pc != "" && pc != p.PC {
		return p.deletePersonal(ctx, grn, pc)
	}
	return errorx.New(errorx.KindFailedPrecondition, "the bot is not another PC's")
}

// ReadsNoPC says that garam answered a declaration of this PC's with a
// record that names none, so it is one of before: it records another
// bot at every declaration, and no record of its says whose PC it is
// of. It holds until garam answers a record that names a PC.
func (p RegisteredBots) ReadsNoPC() bool { return p.Client.readsNoPC.Load() }

// listPersonal answers every personal bot garam holds for the person,
// of whichever PC.
func (p RegisteredBots) listPersonal(ctx context.Context) ([]PersonalBot, error) {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return nil, err
	}
	listed, err := api.ListPersonalBotsWithResponse(ctx)
	if err != nil {
		return nil, errorx.Wrap(err, "list the personal bots", errorx.KindUnavailable)
	}
	if listed.JSON200 == nil {
		return nil, refusal(listed.HTTPResponse, listed.Body)
	}
	bots := make([]PersonalBot, 0, len(listed.JSON200.Bots))
	for _, b := range listed.JSON200.Bots {
		bots = append(bots, personalBot(b))
		if b.Pc != nil {
			p.Client.readsNoPC.Store(false)
		}
	}
	return bots, nil
}

func personalBot(b platformsdk.PersonalBot) PersonalBot {
	bot := PersonalBot{Name: b.Name, GRN: b.Grn, Off: b.SwitchedOffAt != nil, Registered: b.CreatedAt}
	if b.PcName != nil {
		bot.PCName = *b.PcName
	}
	bot.On = b.Status != nil && *b.Status != platformsdk.PresenceOffline
	if b.Pc != nil {
		bot.PC = *b.Pc
	}
	if b.DisplayName != nil {
		bot.DisplayName = *b.DisplayName
	}
	if b.Ai != nil {
		bot.AI.Engine = b.Ai.Engine
		if b.Ai.Model != nil {
			bot.AI.Model = *b.Ai.Model
		}
	}
	if b.Look != nil {
		bot.Look = lookOf(b.Look)
	}
	return bot
}

func lookOf(l *platformsdk.BotLook) Look {
	return Look{Color: l.Color, Head: part(l.Head), Face: part(l.Face), Tool: part(l.Tool)}
}

// part is a part of a look garam answered, empty where it has none.
func part(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// worn is a part of a look as garam takes it, absent where it is empty.
func worn(p string) *string {
	if p == "" {
		return nil
	}
	return &p
}

// personalSlug is the id a personal bot's GRN, grn:root/iam/bot/<id>,
// is reached by.
func personalSlug(grn string) (string, error) {
	slug, ok := strings.CutPrefix(grn, personalPrefix)
	if !ok || slug == "" || strings.Contains(slug, "/") {
		return "", errorx.New(errorx.KindInvalidArgument, "the GRN is not a personal bot's")
	}
	return slug, nil
}

const personalPrefix = "grn:root/iam/bot/"

// displayNameMax is the most characters garam takes for a display name
// (ADR-0401).
const displayNameMax = 100

// DisplayName is typed as garam takes it for what people read as a
// bot's name: on one line, without what reorders the text around it, at
// most displayNameMax characters and without white space around them.
// It is empty where nothing is left. A garam refuses the whole
// declaration of a name it does not take, so the name is made to fit
// here.
func DisplayName(typed string) string {
	kept := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r) && unicode.IsControl(r):
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, strings.ToValidUTF8(typed, ""))
	runes := []rune(strings.TrimSpace(kept))
	return strings.TrimSpace(string(runes[:min(len(runes), displayNameMax)]))
}

// DeclarePersonalBot has garam hold a personal bot of the name for the
// person on this PC and answers its GRN. People read shown.Typed, the
// name the person gave the bot, and see shown.Look, each where it is
// not empty; a declaration without one removes the one the record had.
// Where this PC has declared it before, or a record of the name names
// no PC, garam answers that one.
// A garam that reads no PC is asked for no second record of a name.
func (p RegisteredBots) DeclarePersonalBot(ctx context.Context, name string, shown Shown) (string, error) {
	if p.ReadsNoPC() {
		held, found, err := p.heldAs(ctx, name)
		if err != nil || found {
			return held.GRN, err
		}
	}
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return "", err
	}
	declaration := platformsdk.PersonalBotDeclaration{Name: name, Pc: &p.PC}
	if read := DisplayName(shown.Typed); read != "" {
		declaration.DisplayName = &read
	}
	if l := shown.Look; l != (Look{}) {
		declaration.Look = &platformsdk.BotLook{Color: l.Color, Head: worn(l.Head), Face: worn(l.Face), Tool: worn(l.Tool)}
	}
	if ai := shown.AI; ai.Engine != "" {
		declaration.Ai = &platformsdk.PersonalBotAI{Engine: ai.Engine, Model: optional(ai.Model)}
	}
	declared, err := api.DeclarePersonalBotWithResponse(ctx, declaration)
	if err != nil {
		return "", errorx.Wrap(err, "declare the personal bot", errorx.KindUnavailable)
	}
	made := cmp.Or(declared.JSON200, declared.JSON201)
	if made == nil {
		return "", refusal(declared.HTTPResponse, declared.Body)
	}
	p.Client.readsNoPC.Store(made.Pc == nil)
	if made.Pc != nil {
		return made.Grn, nil
	}
	return p.keepOldest(ctx, personalBot(*made))
}

// keepOldest answers the bot's GRN at a garam that reads no PC and made
// another record: the oldest of the name stays the bot's, and made is
// deleted where it is not that one. Where the deletion does not happen,
// the oldest is the one read from then on all the same.
func (p RegisteredBots) keepOldest(ctx context.Context, made PersonalBot) (string, error) {
	held, found, err := p.heldAs(ctx, made.Name)
	if err != nil {
		return "", err
	}
	if !found || held.GRN == made.GRN {
		return made.GRN, nil
	}
	return held.GRN, p.DeletePersonalBot(ctx, made.GRN)
}

// heldAs answers this PC's bot of the name as garam holds it.
func (p RegisteredBots) heldAs(ctx context.Context, name string) (PersonalBot, bool, error) {
	bots, err := p.PersonalBots(ctx)
	if err != nil {
		return PersonalBot{}, false, err
	}
	i := slices.IndexFunc(bots, func(b PersonalBot) bool { return b.Name == name })
	if i < 0 {
		return PersonalBot{}, false, nil
	}
	return bots[i], true, nil
}

// DeletePersonalBot has garam delete the personal bot of grn, so no
// exchange is answered for it again. A bot garam holds none of is
// already deleted. A record that names another PC is refused.
func (p RegisteredBots) DeletePersonalBot(ctx context.Context, grn string) error {
	return p.deletePersonal(ctx, grn, p.PC)
}

// deletePersonal deletes the record of grn, which names pc.
func (p RegisteredBots) deletePersonal(ctx context.Context, grn, pc string) error {
	slug, err := personalSlug(grn)
	if err != nil {
		return err
	}
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	deleted, err := api.DeletePersonalBotWithResponse(ctx, slug, &platformsdk.DeletePersonalBotParams{Pc: &pc})
	if err != nil {
		return errorx.Wrap(errors.Join(ErrDeletionUnknown, err), "delete the personal bot", errorx.KindUnavailable)
	}
	if deleted.StatusCode() >= http.StatusInternalServerError {
		return errorx.Wrap(errors.Join(ErrDeletionUnknown, refusal(deleted.HTTPResponse, deleted.Body)),
			"delete the personal bot", errorx.KindUnavailable)
	}
	if deleted.StatusCode() != http.StatusNoContent && deleted.StatusCode() != http.StatusNotFound {
		return refusal(deleted.HTTPResponse, deleted.Body)
	}
	return nil
}

// SwitchPersonalBot switches the personal bot of grn on or off and
// answers it as garam now holds it.
func (p RegisteredBots) SwitchPersonalBot(ctx context.Context, grn string, on bool) (PersonalBot, error) {
	slug, err := personalSlug(grn)
	if err != nil {
		return PersonalBot{}, err
	}
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return PersonalBot{}, err
	}
	if on {
		switched, err := api.SwitchOnPersonalBotWithResponse(ctx, slug)
		if err != nil {
			return PersonalBot{}, errorx.Wrap(err, "switch the personal bot on", errorx.KindUnavailable)
		}
		if switched.JSON200 == nil {
			return PersonalBot{}, refusal(switched.HTTPResponse, switched.Body)
		}
		return personalBot(*switched.JSON200), nil
	}
	switched, err := api.SwitchOffPersonalBotWithResponse(ctx, slug)
	if err != nil {
		return PersonalBot{}, errorx.Wrap(err, "switch the personal bot off", errorx.KindUnavailable)
	}
	if switched.JSON200 == nil {
		return PersonalBot{}, refusal(switched.HTTPResponse, switched.Body)
	}
	return personalBot(*switched.JSON200), nil
}
