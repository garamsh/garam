package account

import (
	"context"
	"errors"
	"net/http"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
	"github.com/garamsh/garam/lib/session"
)

// BotSkills is the bottool.Skills of an organization over the platform:
// each call presents the registered bot's delegated token, so the
// platform decides which skills the bot is given, and no text is kept
// (ADR-0429).
type BotSkills struct {
	Client *Client
	Acting Acting
}

var _ bottool.Skills = BotSkills{}

// Skills is the bottool.Skills of the bots that act through p's client,
// each as itself.
func (p RegisteredBots) Skills(acting Acting) bottool.Skills {
	return BotSkills{Client: p.Client, Acting: acting}
}

// skillScope is what reading the skills a bot is given needs, and
// teamNameScope what naming the teams they came from needs besides.
const (
	skillScope    = "iam:bot.read"
	teamNameScope = "iam:group.read"
)

func (b BotSkills) as(ctx context.Context, bot string, scope ...string) (*platformsdk.ClientWithResponses, registeredbot.Acting, error) {
	api, a, err := BotTasks(b).as(ctx, bot, scope...)
	// A garam of before the routes knows no such scope to give.
	if refusal, ok := errors.AsType[*session.ExchangeRefusal](err); ok && refusal.Code == codeScopeUnknown {
		return nil, a, hubtool.ErrSkillsNotAnswered
	}
	return api, a, err
}

// unreadSkills is why a read of the skills was not answered.
func unreadSkills(resp *http.Response, body []byte) error {
	if code, _, ok := errorx.CodeOf(refusal(resp, body)); ok && code == codeUnsupported {
		return hubtool.ErrSkillsNotAnswered
	}
	if said, ok := hubtool.SkillsFailed(resp.StatusCode); ok {
		return said
	}
	return garamRefused(resp, body)
}

// List implements bottool.Skills.
func (b BotSkills) List(ctx context.Context, bot string) ([]hubtool.Skill, error) {
	api, a, err := b.as(ctx, bot, skillScope, teamNameScope)
	// A bot that may not read teams is answered with none named.
	if err != nil {
		api, a, err = b.as(ctx, bot, skillScope)
	}
	if err != nil {
		return nil, err
	}
	resp, err := api.ListBotSkillsWithResponse(ctx, a.Organization)
	if err != nil {
		return nil, errorx.Wrap(err, "list the bot's skills", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, unreadSkills(resp.HTTPResponse, resp.Body)
	}
	var out []hubtool.Skill
	err = convert(resp.JSON200.Items, &out)
	return out, err
}

// Read implements bottool.Skills.
func (b BotSkills) Read(ctx context.Context, bot, id string) (hubtool.SkillText, error) {
	var out hubtool.SkillText
	api, a, err := b.as(ctx, bot, skillScope)
	if err != nil {
		return out, err
	}
	resp, err := api.GetBotSkillWithResponse(ctx, a.Organization, id)
	if err != nil {
		return out, errorx.Wrap(err, "read the bot's skill", errorx.KindUnavailable)
	}
	if resp.JSON200 != nil {
		err = convert(*resp.JSON200, &out)
		return out, err
	}
	why := unreadSkills(resp.HTTPResponse, resp.Body)
	// A 404 that names what it did not find is of the skill.
	if resp.StatusCode() == http.StatusNotFound && why != hubtool.ErrSkillsNotAnswered {
		return out, hubtool.ErrUnknownSkill
	}
	return out, why
}
