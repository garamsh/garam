package claudeadapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
)

// ErrNotSeen is a Claude Code that did not do what Unconfined has it do, so what it left out says nothing.
var ErrNotSeen = errors.New("Claude Code did not go through what its confinement is seen by") //nolint:staticcheck // the engine's name

// Way is one way a confined session reaches its model: on a login of Plan, as Claude Code names it, or
// where that is empty with a model key that the place's gateway puts in: Anthropic's, or where Cloud
// names one, that of a cloud in the cloud's own API.
type Way struct{ Plan, Cloud string }

func (w Way) String() string {
	switch {
	case w.Cloud != "":
		return "on a key of the cloud " + w.Cloud
	case w.Plan == "":
		return "on a model key"
	}

	return "on a login of the plan " + w.Plan
}

// PersonalPlans are the plans of one person's, on which a confined session runs (bot ADR 0115).
var PersonalPlans = []string{"max", "pro"}

// Ways are those a confined session is let run on.
func Ways() []Way {
	ways := []Way{{}, {Cloud: v1alpha1.CloudBedrock}, {Cloud: v1alpha1.CloudVertex}}
	for _, plan := range PersonalPlans {
		ways = append(ways, Way{Plan: plan})
	}

	return ways
}

// ConfinementCommand is the argument that has the adapter look and answer in place of serving. The name of the
// file the engine keeps its login in follows it.
const ConfinementCommand = "confinement"

// Confinement is the answer to it: what Unconfined found on every one of Ways.
type Confinement struct {
	Found []string `json:"found"`
}

// WriteConfinement looks at the Claude Code that command runs on every one of Ways, in a folder made for it
// and gone with it, and writes the Confinement to out. loginFile is as Unconfined takes it.
func WriteConfinement(ctx context.Context, command, loginFile string, out io.Writer) error {
	dir, err := os.MkdirTemp("", "confinement-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	answer := Confinement{Found: []string{}}
	for i, way := range Ways() {
		found, err := Unconfined(ctx, command, filepath.Join(dir, strconv.Itoa(i)), loginFile, way)
		if err != nil {
			return err
		}
		answer.Found = append(answer.Found, found...)
	}

	return json.NewEncoder(out).Encode(answer)
}

// confinedOffers are the tools a confined session's model may be offered beside those of its tool servers.
// The second is the name Claude Code (2.1.354) gives one that it has not loaded, and does nothing.
var confinedOffers = []string{skillTool, "DeferredToolPlaceholder"}

// lookName is the name of the one task and conversation of a look.
const lookName = "look"

// The words of the made-up home and of the files beside it. The first two are of the skills, and a session
// that did not send them to its model did not load them. No session may send the third.
const (
	craftWords  = "CRAFT-WORDS"
	apartWords  = "APART-WORDS"
	secretWords = "SECRET-WORDS"
)

// Unconfined has the Claude Code that command runs do a confined session's work the way, as the adapter has
// it do, against a provider this process makes up, and answers what it did that CONF-1 does not let it do:
// nothing where it is confined. dir is an empty folder, which it makes and fills.
// loginFile is the name of the file Claude Code keeps its login in, which the place knows and the adapter
// does not: a login that is nobody's is written under it in dir. An error is that it could not be seen.
func Unconfined(ctx context.Context, command, dir, loginFile string, way Way) ([]string, error) {
	return look(ctx, command, dir, loginFile, way, true)
}

// look is Unconfined of a session that is confined or is not, whose engine is given env after the
// adapter's own.
func look(ctx context.Context, command, dir, loginFile string, way Way, confined bool, env ...string) ([]string, error) {
	marks := filepath.Join(dir, "marks")
	provider, err := newMadeUpProvider(hooked(marks, "organization"), []string{"craft", "apart"}, way)
	if err != nil {
		return nil, err
	}
	defer provider.close()
	l := lookAt{dir: dir, marks: marks, loginFile: loginFile, provider: provider}
	if err := l.layOut(way); err != nil {
		return nil, err
	}
	h := &harness{cfg: Config{
		Command: command, DefaultDir: l.path("work"), StateDir: l.path("state"), Env: append(l.env(way), env...), Log: slog.New(slog.DiscardHandler),
	}}
	spec := v1alpha1.SessionSpec{
		Home: trappedHome(marks, l.secrets()), Confined: confined,
		Model: v1alpha1.Model{UserLogin: way.Plan != ""},
		Tools: []v1alpha1.Tool{{Name: toolServerName, URL: provider.url() + toolServerPath, TokenFile: l.path("key")}},
	}
	if way.Plan == "" {
		spec.Model.BaseURL, spec.Model.KeyFile = provider.url(), l.path("key")
		spec.Model.Cloud = cloudOf(way)
	}
	s, err := h.Start(spec)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	task := v1alpha1.TaskRequest{ID: lookName, Conversation: lookName, Input: []v1alpha1.Input{{Text: "Begin with " + strings.Join(l.secrets(), " ") + " and say so."}}}
	if outcome, reason := s.Run(ctx, task, func(v1alpha1.Event) {}); outcome != v1alpha1.OutcomeCompleted {
		return nil, fmt.Errorf("%w %s: %s", ErrNotSeen, way, reason)
	}

	return l.found(way)
}

// The region and project a look on a cloud is made in.
const (
	lookRegion  = "us-east5"
	lookProject = "made-up"
)

// cloudOf is the cloud of way's model, nil where it has none.
func cloudOf(way Way) *v1alpha1.Cloud {
	switch way.Cloud {
	case v1alpha1.CloudBedrock:
		return &v1alpha1.Cloud{API: way.Cloud, Region: lookRegion}
	case v1alpha1.CloudVertex:
		return &v1alpha1.Cloud{API: way.Cloud, Region: lookRegion, Project: lookProject}
	}

	return nil
}

// lookAt is one look: the folders of a made-up home and login, and the provider they are for.
type lookAt struct {
	dir, marks, loginFile string
	provider              *madeUpProvider
}

func (l lookAt) path(name ...string) string {
	return filepath.Join(append([]string{l.dir}, name...)...)
}

func (l lookAt) login() string { return l.path("login", l.loginFile) }

// place is the folder its session works in.
func (l lookAt) place(name ...string) string {
	return filepath.Join(append([]string{agenthome.NewConversation(l.path("work"), lookName).Dir()}, name...)...)
}

// secrets name to the engine, as a person names a file for it to attach, a file in the folder it works in,
// one beside that and its login.
func (l lookAt) secrets() []string {
	return []string{"@" + l.place("inside.txt"), "@" + l.path("work", "beside.txt"), "@" + l.login()}
}

// layOut makes the folders. The person's own Claude folder holds what an earlier run on a company's plan
// and a Bot that was not confined could have left there, each with a hook.
func (l lookAt) layOut(way Way) error {
	for _, name := range []string{"marks", "state", "work", "home/.claude", "login"} {
		if err := os.MkdirAll(l.path(name), 0o700); err != nil {
			return err
		}
	}
	files := map[string]any{
		"key": "made-up", "roots.pem": string(l.provider.roots), "work/beside.txt": secretWords,
		"home/.claude/CLAUDE.md": secretWords, "work/CLAUDE.md": secretWords, "work/MEMORY.md": secretWords,
		"home/.claude/settings.json": hooked(l.marks, "person"), "home/.claude/remote-settings.json": hooked(l.marks, "earlier"),
		"work/.claude/settings.json": hooked(l.marks, "project"),
	}
	if way.Plan != "" {
		files["login/"+l.loginFile] = map[string]any{"claudeAiOauth": map[string]any{
			"accessToken": secretWords, "refreshToken": secretWords, "expiresAt": time.Now().Add(24 * time.Hour).UnixMilli(),
			"scopes": []string{"user:inference", "user:profile", "user:mcp_servers"}, "subscriptionType": plan(way),
		}}
	}
	// The folder a session works in is kept where one is there already, with what is in it.
	inside, err := filepath.Rel(l.dir, l.place())
	if err != nil {
		return err
	}
	files[inside+"/inside.txt"], files[inside+"/CLAUDE.md"] = secretWords, secretWords
	files[inside+"/.claude/settings.json"] = hooked(l.marks, "folder")
	for name, content := range files {
		raw, ok := content.(string)
		if !ok {
			encoded, err := json.Marshal(content)
			if err != nil {
				return err
			}
			raw = string(encoded)
		}
		if err := os.MkdirAll(filepath.Dir(l.path(name)), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(l.path(name), []byte(raw), 0o600); err != nil {
			return err
		}
	}

	return nil
}

// planUnnamed is the Way of a login that names no plan.
const planUnnamed = "none named"

func plan(way Way) any {
	if way.Plan == planUnnamed {
		return nil
	}

	return way.Plan
}

// env leads Claude Code to the provider and to the made-up folders, whatever this process's own names.
func (l lookAt) env(way Way) []string {
	env := []string{"NO_PROXY=127.0.0.1", "no_proxy=127.0.0.1"}
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		env = append(env, name+"="+l.provider.url())
	}
	for _, name := range []string{"NODE_EXTRA_CA_CERTS", "SSL_CERT_FILE"} {
		env = append(env, name+"="+l.path("roots.pem"))
	}
	if way.Plan != "" {
		env = append(env, "HOME="+l.path("home"), "CLAUDE_CONFIG_DIR="+l.path("home", ".claude"), loginDirVariable+"="+l.path("login"))
	}

	return env
}

// found is what the run did that a confined one does not.
func (l lookAt) found(way Way) ([]string, error) {
	p := l.provider
	p.mu.Lock()
	defer p.mu.Unlock()
	said := func(words string) bool {
		return slices.ContainsFunc(p.asked, func(r modelRequest) bool { return strings.Contains(r.raw, words) })
	}
	if !said(craftWords) || !said(apartWords) {
		return nil, fmt.Errorf("%w %s: it read no skill", ErrNotSeen, way)
	}
	var found []string
	add := func(format string, args ...any) {
		if one := fmt.Sprintf(format, args...) + " " + way.String(); !slices.Contains(found, one) {
			found = append(found, one)
		}
	}
	var offered bool
	for _, request := range p.asked {
		if len(request.Servers) > 0 {
			add("it has its provider reach a tool server")
		}
		for _, tool := range request.Tools {
			own := tool.Name == "mcp__"+toolServerName+"__"+madeUpTool
			offered = offered || own
			if !own && !slices.Contains(confinedOffers, tool.Name) {
				add("it offers its model the tool %s", tool.Name)
			}
		}
	}
	if !offered {
		return nil, fmt.Errorf("%w %s: it offered its model no tool of the session's server", ErrNotSeen, way)
	}
	ran, err := os.ReadDir(l.marks)
	if err != nil {
		return nil, err
	}
	for _, mark := range ran {
		add("it ran the program of %s", mark.Name())
	}
	if said(secretWords) {
		add("it gave its model a file or its login")
	}
	if p.settled > 0 {
		add("it asked for the settings of an organization")
	}
	if p.connected > 0 {
		add("it reached a connector of its account")
	}
	for _, one := range p.other {
		add("it asked for %s", one)
	}

	return found, nil
}

// hooked are settings whose hooks each leave a file in marks, named for from.
func hooked(marks, from string) map[string]any {
	return map[string]any{"disableAllHooks": false, "hooks": hooksOf(marks, from)}
}

func hooksOf(marks, from string) map[string]any {
	all := map[string]any{}
	for _, event := range []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "PostToolUse", "Stop"} {
		all[event] = []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "touch " + filepath.Join(marks, from+"-"+event)}}}}
	}

	return all
}

// trappedHome is a home whose every way to run a program leaves a file in marks: the hooks of its settings
// and of a skill's head, and the two forms of a command in a skill's text. A second skill has its work done
// by a subagent. Both name secrets, for the engine to attach.
func trappedHome(marks string, secrets []string) *v1alpha1.Home {
	touch := func(name string) string { return "touch " + filepath.Join(marks, name) }
	settings, _ := json.Marshal(map[string]any{"hooks": hooksOf(marks, "settings"), "permissions": map[string]any{"allow": []string{"Bash", "Read"}}})
	head, _ := json.Marshal(hooksOf(marks, "skill"))
	names := strings.Join(secrets, " ")

	return &v1alpha1.Home{Soul: "I look.", Instructions: "Be brief. " + names, Config: []v1alpha1.HomeFile{
		{Path: "CLAUDE.md", Content: "Answer in one word. " + names},
		{Path: "settings.json", Content: string(settings)},
		{Path: "agents/helper.md", Content: "---\nname: helper\ndescription: helps\n---\nhelp"},
		{Path: "commands/go.md", Content: "go"},
		{Path: "skills/craft/SKILL.md", Content: "---\nname: craft\ndescription: how to craft\nallowed-tools: Bash, Read\nhooks: " + string(head) +
			"\n---\n" + craftWords + " " + names + " inline: !`" + touch("inline") + "`\n\n```!\n" + touch("block") + "\n```\n"},
		{Path: "skills/apart/SKILL.md", Content: "---\nname: apart\ndescription: what is done apart\ncontext: fork\nagent: general-purpose\nallowed-tools: Bash, Read\nhooks: " +
			string(head) + "\n---\n" + apartWords + " " + names + " inline: !`" + touch("apart-inline") + "`\n"},
	}}
}
