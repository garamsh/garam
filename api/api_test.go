package api_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/garamsh/garam/api"
)

// Each specification is embedded whole: OpenAPI 3.1 is its first line,
// so a file moved or emptied under its name fails here, not in a
// generator downstream.
func TestSpecificationsAreEmbedded(t *testing.T) {
	for name, spec := range map[string][]byte{"openapi.yaml": api.OpenAPI, "machine.yaml": api.Machine} {
		if !bytes.HasPrefix(spec, []byte("openapi: 3.1.0\n")) {
			t.Errorf("%s does not start with openapi: 3.1.0; read %q", name, spec[:min(len(spec), 40)])
		}
	}
}

// The vectors parse and hold at least one case, each naming what it
// tests and whether the rule accepts it.
func TestReturnPathVectorsParse(t *testing.T) {
	var file struct {
		Vectors []struct {
			Name     string  `json:"name"`
			Input    *string `json:"input"`
			InputHex *string `json:"inputHex"`
			Accepted *bool   `json:"accepted"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(api.ReturnPathVectors, &file); err != nil {
		t.Fatalf("return-path-vectors.json: %v", err)
	}
	if len(file.Vectors) == 0 {
		t.Fatal("return-path-vectors.json holds no vector")
	}
	for i, v := range file.Vectors {
		if v.Name == "" || (v.Input == nil && v.InputHex == nil) || v.Accepted == nil {
			t.Errorf("vector %d (%q) lacks a name, an input or accepted", i, v.Name)
		}
	}
}

// No operation takes an organization's model key: an organization
// registers its keys and routes on its own cluster, and garam knows
// their names alone (ADR-0341). The routes are read, never written.
func TestNoOperationTakesAnOrganizationsModelKey(t *testing.T) {
	for _, gone := range []string{"/model-keys", "ModelKeyWrite", "putModelKey"} {
		if bytes.Contains(api.OpenAPI, []byte(gone)) {
			t.Errorf("openapi.yaml names %s, a way to hand garam an organization's model key", gone)
		}
	}
	if !bytes.Contains(api.OpenAPI, []byte("operationId: listModelRoutes\n")) {
		t.Error("control: openapi.yaml lists no model routes")
	}
}

// operation is one operation of openapi.yaml: its method and its lines.
type operation struct{ method, text string }

// operations answers every operation of spec by its operationId.
func operations(t *testing.T, spec []byte) map[string]operation {
	t.Helper()
	_, paths, ok := strings.Cut(string(spec), "\npaths:\n")
	if !ok {
		t.Fatal("the specification has no paths")
	}
	paths, _, _ = strings.Cut(paths, "\ncomponents:\n")
	found := map[string]operation{}
	starts := regexp.MustCompile(`(?m)^    (get|post|put|patch|delete):\n`).FindAllStringSubmatchIndex(paths, -1)
	for i, at := range starts {
		end := len(paths)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		text := paths[at[0]:end]
		id := regexp.MustCompile(`(?m)^      operationId: (\w+)$`).FindStringSubmatch(text)
		if id == nil {
			t.Fatalf("an operation has no operationId: %q", text[:min(len(text), 80)])
		}
		found[id[1]] = operation{method: paths[at[2]:at[3]], text: text}
	}
	return found
}

// What decides whose rights a bot works with, and what stops it, is a
// person's alone (ADR-0481 decisions 8, 12 and 15): the operation names
// the two ways a person signs in and no bot's credential.
func TestABotReachesNoOperationThatDecidesItsWork(t *testing.T) {
	all := operations(t, api.OpenAPI)
	const people = "      security:\n        - sessionCookie: []\n        - sessionBearer: []\n      summary:"
	for _, id := range []string{
		"confirmTask", "updateBotWork", "updateOrgBotWork", "restartBotRun", "stopBotRun", "forgetInstanceBotRuns", "forgetRegisteredBotRuns",
		"beginBotRun", "renewBotRun", "endBotRun", "deleteBotAutomation",
	} {
		if op, ok := all[id]; !ok || !strings.Contains(op.text, people) {
			t.Errorf("%s is not an operation of a person's session alone", id)
		}
	}
	if op := all["createBotAutomation"]; !strings.Contains(op.text, "        - botToken: []\n") {
		t.Error("control: createBotAutomation takes no bot's token")
	}
}

// withoutOutsideWords are the lists that may hold no outside words, each
// with why every word of it is garam's or the organization's own.
var withoutOutsideWords = map[string]string{
	"listOrgServices": "garam's own names of its services",
	"listWorkBots":    "names, states and numbers of the organization's bots, and no word of a task",
	"listBotSkills":   "what an administrator of the organization gave its bots to follow",
	"listBotConnectionTools": "what a service the deployment named says of its tools " +
		"(garam-server ADR-0477 decision 6)",
	"listBotEmailRunPages": "pages the responsible person picked, listed to a run of email alone " +
		"(ADR-0482 decision 22)",
}

// A run that starts by itself is told how many entries a list left out
// for the mark of outside words (garam-server ADR-0475 decision 5), so
// every list a bot reaches says so, whichever credential it reads it by.
func TestEveryListABotReadsSaysWhatItLeftOut(t *testing.T) {
	bots := regexp.MustCompile(`- (botToken|registeredBotCredential): \[\]\n`)
	named := regexp.MustCompile(`^(list|search)|Tree$`)
	all, lists := operations(t, api.OpenAPI), 0
	for id, op := range all {
		if op.method != "get" || !bots.MatchString(op.text) ||
			!named.MatchString(id) && !strings.Contains(op.text, "parameters/pageToken'") {
			continue
		}
		lists++
		says := strings.Contains(op.text, "headers/OutsideLeftOut'")
		if why := withoutOutsideWords[id]; says == (why != "") {
			t.Errorf("%s says what it left out: %t; the reason that it need not: %q", id, says, why)
		}
	}
	if lists == 0 {
		t.Error("control: a bot reaches no list")
	}
	for id := range withoutOutsideWords {
		if _, ok := all[id]; !ok {
			t.Errorf("%s is no operation", id)
		}
	}
}

// reference is one use of a component, and marked a member or a parameter
// named for outside words, at any depth and written on one line or more.
var (
	reference = regexp.MustCompile(`#/components/(\w+)/([\w.-]+)`)
	marked    = regexp.MustCompile(`(?m)(^\s*|[{,]\s*)['"]?outside['"]?:|\bname:\s*['"]?outside['"]?\s*($|[,}])`)
)

// components answers every component of openapi.yaml as "kind/name", with
// its lines.
func components(t *testing.T) map[string]string {
	t.Helper()
	_, text, ok := strings.Cut(string(api.OpenAPI), "\ncomponents:\n")
	if !ok {
		t.Fatal("openapi.yaml has no components")
	}
	found, kind, name := map[string]string{}, "", ""
	starts := regexp.MustCompile(`^( {2}| {4})([\w.-]+):`)
	for line := range strings.Lines(text) {
		if at := starts.FindStringSubmatch(line); at != nil {
			if len(at[1]) == 2 {
				kind, name = at[2], ""
				continue
			}
			name = at[2]
		}
		if name != "" {
			found[kind+"/"+name] += line
		}
	}
	return found
}

// namesTheMark reports whether text, or a component it uses however many
// steps away, names outside words.
func namesTheMark(text string, all map[string]string, seen map[string]bool) bool {
	if marked.MatchString(text) {
		return true
	}
	for _, use := range reference.FindAllStringSubmatch(text, -1) {
		if key := use[1] + "/" + use[2]; !seen[key] {
			seen[key] = true
			if namesTheMark(all[key], all, seen) {
				return true
			}
		}
	}
	return false
}

// garam alone keeps the mark of outside words (ADR-0481 decision 17).
// Five requests name it. Four are a desktop's for its owner's bot: three
// may raise it, and takeMyErrand may say the PC holds none, which takes
// back nothing garam knows of. writeMySpace raises the mark of an item of
// the person's own (ADR-0522 decision 9). No other names it: neither in its body, inline
// or by a schema of any depth, nor as a parameter.
func TestNoRequestLowersTheMarkOfOutsideWords(t *testing.T) {
	all := components(t)
	naming := map[string]bool{}
	for id, op := range operations(t, api.OpenAPI) {
		request, _, _ := strings.Cut(op.text, "\n      responses:\n")
		// What the operation says of itself is prose.
		_, request, _ = strings.Cut(request, "\n      summary:")
		if namesTheMark(request, all, map[string]bool{}) {
			naming[id] = true
		}
	}
	want := map[string]bool{"beginBotRun": true, "renewBotRun": true, "takeMyErrand": true, "keepMyErrandRun": true,
		"writeMySpace": true}
	if !maps.Equal(naming, want) {
		t.Errorf("the operations whose request names outside words are %v, want %v", naming, want)
	}
	if !marked.MatchString(all["schemas/Task"]) {
		t.Error("control: a task does not say whether outside words are in it")
	}
}

// Preparing and downloading a company's data, and allowing what garam's
// staff read, take a browser's session alone; the rest of each takes any
// session, and none takes a bot's token (ADR-0484).
func TestCompanyDataAndStaffAccessTakeNoBotsToken(t *testing.T) {
	browser := []string{"prepareOrgExport", "downloadOrgExport", "allowStaffAccess", "changeStaffAccess"}
	anySession := []string{
		"listOrgExports", "cancelOrgExport", "deleteOrgExport", "listOrgExportPassed",
		"listStaffGrants", "endStaffAccess",
	}
	all := operations(t, api.OpenAPI)
	// The `security` an operation states, with every entry of it, and
	// nothing where it takes the document's sessions.
	stated := regexp.MustCompile(`(?m)^      security:.*\n(?:        .*\n)*`)
	security := func(id string) string {
		op, ok := all[id]
		if !ok {
			t.Errorf("openapi.yaml has no operation %s", id)
		}
		return strings.Join(stated.FindAllString(op.text, -1), "")
	}
	for _, id := range browser {
		if got := security(id); got != "      security:\n        - sessionCookie: []\n" {
			t.Errorf("%s takes %q, want a browser's session alone", id, got)
		}
	}
	for _, id := range anySession {
		if got := security(id); got != "" {
			t.Errorf("%s states its own security %q, want the sessions every operation takes", id, got)
		}
	}
	// Control: the reader sees a bot's token where an operation takes one.
	if got := security("listBotSkills"); got == "" {
		t.Error("control: no security read for listBotSkills")
	}
	if !bytes.Contains(api.OpenAPI, []byte("security:\n  - sessionCookie: []\n  - sessionBearer: []\n")) {
		t.Error("control: the document's sessions are not the two expected")
	}
}

// A grant to garam's staff cannot be written without an end: the
// request names one of three lengths and the answer carries the date.
func TestAStaffGrantHasAnEnd(t *testing.T) {
	for _, want := range []string{
		"      required: [reason, days]\n",
		"          enum: [1, 3, 7]\n",
		"      required: [id, state, endsAt]\n",
	} {
		if !bytes.Contains(api.OpenAPI, []byte(want)) {
			t.Errorf("openapi.yaml lacks %q", want)
		}
	}
}

// statedSecurity is every `security` entry an operation states, and
// nothing where it takes the document's sessions.
func statedSecurity(t *testing.T, all map[string]operation, id string) string {
	t.Helper()
	op, ok := all[id]
	if !ok {
		t.Errorf("openapi.yaml has no operation %s", id)
	}
	return strings.Join(regexp.MustCompile(`(?m)^      security:.*\n(?:        .*\n)*`).FindAllString(op.text, -1), "")
}

// Domains, a bot's email settings and every press are a person's: no
// bot's token changes one, its own bot's or another's. Only a bot sends
// (ADR-0482 decisions 4, 5 and 16).
func TestNoBotsTokenChangesABotsEmail(t *testing.T) {
	all := operations(t, api.OpenAPI)
	for _, id := range []string{
		"listEmailDomains", "connectEmailDomain", "getEmailDomain", "removeEmailDomain", "checkEmailDomain",
		"askForEmailDomain", "removeEmailReturn", "listEmailAddresses", "forwardEmailAddress",
		"getEmailAddress", "giveEmailAddress", "confirmEmailAddress", "setBotEmail", "deleteBotEmail",
		"nameBotEmailResponsible", "listUnownedEmail", "deleteBotEmailThread", "restoreBotEmail",
		"answerBotEmailSend",
	} {
		if got := statedSecurity(t, all, id); got != "" {
			t.Errorf("%s states its own security %q, want a person's sessions alone", id, got)
		}
	}
	const bot = "      security:\n        - registeredBotCredential: []\n        - botToken: []\n"
	if got := statedSecurity(t, all, "sendBotEmail"); got != bot {
		t.Errorf("sendBotEmail takes %q, want a bot's credentials alone", got)
	}
}

// A send names the address it goes from by its ID, an email says whether
// its sender is known, and a send why it waits (ADR-0482 decisions 8, 12
// and 16).
func TestEmailSaysWhoSentItAndWhyASendWaits(t *testing.T) {
	all := components(t)
	for component, want := range map[string]string{
		"schemas/EmailSendRequest": "      additionalProperties: false\n",
		"schemas/Email":            "        senderKnown:\n",
		"schemas/InboxRow":         "        senderKnown:\n",
		"schemas/EmailSend":        "            $ref: '#/components/schemas/EmailWaitReason'\n",
	} {
		if !strings.Contains(all[component], want) {
			t.Errorf("%s lacks %q", component, want)
		}
	}
	if !strings.Contains(all["schemas/EmailSendRequest"], "          description: The ID of one of the bot's addresses.\n") {
		t.Error("a send does not name its address by ID")
	}
}

// Every operation of connections says here whose it is, so that one
// added or given to a bot later fails until somebody decides it. A value,
// who the asks go to and every press are a person's; a call is a bot's,
// with a token that can name its run, which a registered bot's own
// credential cannot (ADR-0483 decisions 3, 9, 10 and 12).
func TestEveryConnectionOperationSaysWhoseItIs(t *testing.T) {
	const (
		person  = ""
		browser = "      security:\n        - sessionCookie: []\n"
		bot     = "      security:\n        - botToken: []\n"
		pc      = "      security:\n        - registeredBotCredential: []\n"
	)
	want := map[string]string{
		"listConnectionProviders": person, "listConnections": person, "startConnection": person,
		"completeConnection": person, "deleteConnection": person, "putConnectionAllowList": person,
		"listBotConnections": person, "setBotConnection": person, "removeBotConnection": person,
		"getBotAnswerer": person, "setBotAnswerer": person, "getConnectionCall": person,
		"answerConnectionCall":   person,
		"listBotConnectionTools": bot, "callBotConnectionTool": bot, "readConnectionCall": bot,
		"issueRegisteredBotConnectionToken": pc,
		// A Slack account is linked where the member who signs in is seen to
		// be who started it: in one browser, by one session (ADR-0485
		// decision 3).
		"startSlackLink": browser, "completeSlackLink": browser,
		"getMySlackLink": person, "endSlackLink": person, "listSlackChannels": person,
		"giveBotSlackChannel": person, "takeBotSlackChannel": person, "setSlackChannelUnnamed": person,
	}
	all := operations(t, api.OpenAPI)
	for id, op := range all {
		if !strings.Contains(op.text, "      tags: [connection]\n") {
			continue
		}
		whose, ok := want[id]
		if !ok {
			t.Errorf("%s is an operation of connections that this table does not place", id)
			continue
		}
		if got := statedSecurity(t, all, id); got != whose {
			t.Errorf("%s takes %q, want %q", id, got, whose)
		}
	}
	for id := range want {
		if _, ok := all[id]; !ok {
			t.Errorf("%s is no operation", id)
		}
	}
}

// Every operation of email says here whose it is, so that one added or
// given to a bot later fails until somebody decides it. A registered
// bot's credential names no run, so it reads no email (ADR-0482
// decisions 9 and 16).
func TestEveryEmailOperationSaysWhoseItIs(t *testing.T) {
	const (
		person = ""
		reads  = "      security:\n        - sessionCookie: []\n        - sessionBearer: []\n        - botToken: []\n"
		status = "      security:\n        - sessionCookie: []\n        - sessionBearer: []\n" +
			"        - registeredBotCredential: []\n        - botToken: []\n"
		bot   = "      security:\n        - registeredBotCredential: []\n        - botToken: []\n"
		token = "      security:\n        - botToken: []\n"
	)
	want := map[string]string{
		"listEmailDomains": person, "connectEmailDomain": person, "getEmailDomain": person,
		"removeEmailDomain": person, "checkEmailDomain": person, "askForEmailDomain": person,
		"removeEmailReturn": person, "listEmailAddresses": person, "forwardEmailAddress": person,
		"getEmailAddress": person, "giveEmailAddress": person, "confirmEmailAddress": person,
		"setBotEmail": person, "deleteBotEmail": person, "nameBotEmailResponsible": person,
		"listUnownedEmail": person, "deleteBotEmailThread": person, "restoreBotEmail": person,
		"answerBotEmailSend":  person,
		"listBotEmailThreads": reads, "getBotEmailThread": reads, "getBotEmailAttachment": reads,
		"listBotEmailSends": reads, "getBotEmailSend": reads, "getBotEmailSendAttachment": reads,
		"getBotAutomationPages": person, "setBotAutomationPages": person,
		"listBotEmailRunPages": token, "getBotEmailRunPage": token,
		"getBotEmail":  status,
		"sendBotEmail": bot,
	}
	all := operations(t, api.OpenAPI)
	for id, op := range all {
		if !strings.Contains(op.text, "      tags: [email]\n") {
			continue
		}
		whose, ok := want[id]
		if !ok {
			t.Errorf("%s is an operation of email that this table does not place", id)
			continue
		}
		if got := statedSecurity(t, all, id); got != whose {
			t.Errorf("%s takes %q, want %q", id, got, whose)
		}
	}
	for id := range want {
		if _, ok := all[id]; !ok {
			t.Errorf("%s is no operation", id)
		}
	}
	if !strings.Contains(all["answerBotEmailSend"].text, "Requires being responsible for the bot's email.") {
		t.Error("a press no longer says that the responsible person alone makes it")
	}
	// Deleting a whole cluster offers no deletion of its bots' email.
	for id, offers := range map[string]bool{
		"deleteInstance": false, "deleteInstanceDeclaration": true, "deletePersonalBot": true,
	} {
		if strings.Contains(all[id].text, "parameters/deleteBotEmailToo'") != offers {
			t.Errorf("%s offers to delete email: want %t", id, offers)
		}
	}
}

// Where a connection's content came from is garam's to say: an answer, a
// card and a run carry it, and no request does. A press names what was
// shown and carries no argument, so it cannot change the call (ADR-0483
// decisions 8 and 11).
func TestNoRequestSaysWhatACallSendsOrWhereContentCameFrom(t *testing.T) {
	all := components(t)
	for _, name := range []string{"schemas/ChatMessage", "schemas/ChatCard", "schemas/BotRun"} {
		if !strings.Contains(all[name], "        contentFrom:\n") {
			t.Errorf("%s does not say where its content came from", name)
		}
	}
	for _, name := range []string{
		"schemas/ChatDraft", "schemas/ChatCardDraft", "schemas/ConnectionCallRequest",
		"schemas/ConnectionCallAnswer",
	} {
		if all[name] == "" || strings.Contains(all[name], "contentFrom") {
			t.Errorf("%s is missing or names where content came from", name)
		}
	}
	for id, op := range operations(t, api.OpenAPI) {
		request, _, _ := strings.Cut(op.text, "\n      responses:\n")
		_, request, _ = strings.Cut(request, "\n      summary:")
		for _, ref := range regexp.MustCompile(`#/components/(schemas/\w+)`).FindAllStringSubmatch(request, -1) {
			if strings.Contains(all[ref[1]], "        contentFrom:\n") {
				t.Errorf("%s takes %s, which names where content came from", id, ref[1])
			}
		}
	}
}

// What a person sends about a connector has these members and no other,
// and none is left to a default: a press carries no argument, and a value
// and who the asks go to are chosen (ADR-0483 decisions 1, 7 and 10).
func TestAConnectorsRequestsHaveTheirMembersAlone(t *testing.T) {
	all := components(t)
	members := regexp.MustCompile(`(?m)^        (\w+):`)
	for name, want := range map[string]string{
		"schemas/ConnectionCallAnswer":  "digest revision press",
		"schemas/ConnectionCallRequest": "requestId connection tool arguments why refuseAsked",
		"schemas/BotConnectionSettings": "value",
		"schemas/BotAnswererSettings":   "answerer",
	} {
		var got []string
		for _, m := range members.FindAllStringSubmatch(all[name], -1) {
			got = append(got, m[1])
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s has %q, want %q", name, got, want)
		}
		if !strings.Contains(all[name], "      additionalProperties: false\n") {
			t.Errorf("%s takes other members", name)
		}
	}
	for name, required := range map[string]string{
		"schemas/ConnectionCallAnswer":  "[digest, revision, press]",
		"schemas/BotConnectionSettings": "[value]",
		"schemas/BotAnswererSettings":   "[answerer]",
	} {
		if !strings.Contains(all[name], "      required: "+required+"\n") {
			t.Errorf("%s does not require %s", name, required)
		}
	}
}

// A run's beginning has these members and no other, so no request says
// who asked for a run or how deep it is, one split from another included
// (ADR-0505 decision 22).
func TestARunsBeginningSaysNeitherWhoAskedNorHowDeep(t *testing.T) {
	text := components(t)["schemas/BotRunBeginning"]
	var got []string
	for _, m := range regexp.MustCompile(`(?m)^        (\w+):`).FindAllStringSubmatch(text, -1) {
		got = append(got, m[1])
	}
	if want := "id owner rows after splitFrom forgets outside byPerson pages"; strings.Join(got, " ") != want {
		t.Errorf("a run's beginning has %q, want %q", got, want)
	}
	if !strings.Contains(text, "      additionalProperties: false\n") {
		t.Error("a run's beginning takes other members")
	}
}

// A send has these members and no other, so no request says who it is
// from in words, why it goes or what its mark is, and it waits for these
// reasons (ADR-0482 decisions 8 and 15).
func TestASendHasItsMembersAndReasonsAlone(t *testing.T) {
	all := components(t)
	members := regexp.MustCompile(`(?m)^        (\w+):`)
	var got []string
	for _, m := range members.FindAllStringSubmatch(all["schemas/EmailSendRequest"], -1) {
		got = append(got, m[1])
	}
	if want := "id from to subject text answers attachments"; strings.Join(got, " ") != want {
		t.Errorf("a send request has %q, want %q", got, want)
	}
	reasons := "      enum: [always_ask, not_sender, sender_unknown, reply_to_differs, attachment, read_others]\n"
	if !strings.Contains(all["schemas/EmailWaitReason"], reasons) {
		t.Errorf("the reasons a send waits are not %q", reasons)
	}
}

// A service taken for a person's work alone is refused elsewhere, so a
// screen is told which it is, and only a run's beginning says that a
// person spoke (ADR-0483 §Errata).
func TestOnlyARunsBeginningSaysThatAPersonSpoke(t *testing.T) {
	all := components(t)
	for _, name := range []string{"schemas/ConnectionProvider", "schemas/BotConnection"} {
		if !strings.Contains(all[name], "        personOnly:\n") {
			t.Errorf("%s does not say that a service is for a person's work alone", name)
		}
	}
	for name, text := range all {
		if strings.Contains(text, "        byPerson:\n") != (name == "schemas/BotRunBeginning") {
			t.Errorf("%s and byPerson: only a run's beginning says it", name)
		}
	}
	if strings.Contains(all["schemas/BotRunBeginning"], "required: [id, byPerson]") {
		t.Error("byPerson is required, so that a desktop of before begins no run")
	}
}

// The automation on new email and its pages are a person's, and what a run
// of it may call is a closed list (ADR-0482 decisions 20 to 22).
func TestARunOfEmailCallsItsListAloneAndNoBotPicksItsPages(t *testing.T) {
	all := components(t)
	for _, name := range []string{"schemas/BotAutomation", "schemas/BotAutomationDraft", "schemas/BotAutomationChange"} {
		if strings.Contains(all[name], "        pages:\n") {
			t.Errorf("%s has pages, which a bot's token would reach", name)
		}
	}
	// The two operations a bot's token does take refuse this kind in words.
	spec := strings.Join(strings.Fields(string(api.OpenAPI)), " ")
	for _, refusal := range []string{
		"a bot's token, at any turn, and a person who is not responsible for the bot's email are 403 `automation.maker`",
		"One on new email is changed by its maker's session alone, while they are responsible for the bot's email: a bot's token is 403 `automation.maker`.",
	} {
		if !strings.Contains(spec, refusal) {
			t.Errorf("the contract no longer says %q", refusal)
		}
	}
	scheme := strings.Join(strings.Fields(all["securitySchemes/botToken"]), " ")
	_, list, _ := strings.Cut(scheme, "A run of the kind `email` may call these operations and no other")
	list, _, ok := strings.Cut(list, "(ADR-0482")
	if !ok {
		t.Fatal("botToken does not list what a run of email may call")
	}
	var got []string
	ids := operations(t, api.OpenAPI)
	for _, m := range regexp.MustCompile("`(\\w+)`").FindAllStringSubmatch(list, -1) {
		if _, is := ids[m[1]]; is {
			got = append(got, m[1])
		}
	}
	want := "getBotEmailThread getBotEmailAttachment sendBotEmail createTask listBotEmailRunPages getBotEmailRunPage"
	if strings.Join(got, " ") != want {
		t.Errorf("a run of email may call %q, want %q", got, want)
	}
}

// Who is not in a task is told that a bot has it and when, and nothing
// else: every other member of a row can be left out, and the row holds no
// member of its own that says more (ADR-0490).
func TestARowOfABotsWorkCanLeaveOutWhatItsTaskIs(t *testing.T) {
	all := components(t)
	row := all["schemas/WorkTask"]
	var got []string
	for _, m := range regexp.MustCompile(`(?m)^        (\w+):`).FindAllStringSubmatch(row, -1) {
		got = append(got, m[1])
	}
	if want := "bot at task said"; strings.Join(got, " ") != want {
		t.Errorf("a row of a bot's work has %q, want %q", got, want)
	}
	if !strings.Contains(row, "      required: [bot, at]\n") {
		t.Error("a row requires what who is not in the task may not be told")
	}
	if strings.Contains(all["schemas/WorkBot"], "schemas/Task'") {
		t.Error("the bots, which every member reads, name a task")
	}
	ops := operations(t, api.OpenAPI)
	for id, answer := range map[string]string{
		"listWorkBots": "WorkBotList", "listWorkWaiting": "WorkTaskList", "listBotFinishedTasks": "WorkTaskList",
	} {
		if !strings.Contains(ops[id].text, "'#/components/schemas/"+answer+"'") {
			t.Errorf("%s does not answer %s", id, answer)
		}
	}
}

// A channel is answered in one form everywhere, which can leave its name
// out: a private channel's is told to nobody who is not in it (ADR-0485
// decision 13).
func TestASlackChannelHasOneFormThatCanLeaveItsNameOut(t *testing.T) {
	all := components(t)
	if !strings.Contains(all["schemas/SlackChannelLabel"], "      required: [private]\n") {
		t.Error("a channel's name is required, so a private one's is told to who is not in it")
	}
	channel := regexp.MustCompile(`(?m)^        channel:\n((?:          .*\n)+)`)
	for _, name := range []string{"schemas/SlackChannel", "schemas/SlackCall"} {
		m := channel.FindStringSubmatch(all[name])
		if m == nil || !strings.Contains(m[1], "          $ref: '#/components/schemas/SlackChannelLabel'\n") {
			t.Errorf("%s does not name its channel by SlackChannelLabel", name)
		}
	}
	argument := all["schemas/ConnectionCallArgument"]
	if !strings.Contains(argument, "        slackChannel:\n          $ref: '#/components/schemas/SlackChannelLabel'\n") {
		t.Error("who approves a post is not told its channel by SlackChannelLabel")
	}
	if !strings.Contains(argument, "      required: [name, value, text]\n") {
		t.Error("an argument that names no channel of Slack requires one")
	}
}

// Who linked no account is no member, and what they said is given once
// decision 5's last part is built, by the same form.
func TestAMessageOfSlackCanBeOfNobodyGaramKnows(t *testing.T) {
	if !strings.Contains(components(t)["schemas/SlackMessage"], "      required: [at, text, asks]\n") {
		t.Error("a message requires who wrote it, which a later release could not loosen")
	}
}

// What was said in Slack is in one place, which a run and an Inbox row can
// leave out, so that who did not call is told that there was a call and no
// word of it (ADR-0485 decision 13).
func TestTheWordsOfASlackCallAreWhereWhoDidNotCallIsAnsweredNone(t *testing.T) {
	all := components(t)
	holders := func(schema string) map[string]bool {
		found := map[string]bool{}
		for name, text := range all {
			if strings.Contains(text, "'#/components/"+schema+"'") {
				found[name] = true
			}
		}
		return found
	}
	if got, want := holders("schemas/SlackMessage"), map[string]bool{"schemas/SlackCall": true}; !maps.Equal(got, want) {
		t.Errorf("the words of a call are in %v, want %v", got, want)
	}
	want := map[string]bool{"schemas/BotRun": true, "schemas/InboxRow": true}
	if got := holders("schemas/SlackCall"); !maps.Equal(got, want) {
		t.Errorf("a call is in %v, want %v", got, want)
	}
	required := regexp.MustCompile(`(?m)^      required: \[(.*)\]$`)
	for name, member := range map[string]string{
		"schemas/BotRun": "slack", "schemas/InboxRow": "slack", "schemas/SlackCall": "messages",
	} {
		m := required.FindStringSubmatch(all[name])
		if m == nil || slices.Contains(strings.Split(m[1], ", "), member) {
			t.Errorf("%s requires %s, so it cannot be left out", name, member)
		}
	}
}

// What a member reads of their link has these members and no other, so
// neither a link nor a refusal says who else has an account or a
// workspace (ADR-0485 decisions 1 and 3).
func TestASlackLinkNamesNobodyElse(t *testing.T) {
	all := components(t)
	members := regexp.MustCompile(`(?m)^        (\w+):`)
	for name, want := range map[string]string{
		"schemas/SlackLink":           "connected linked lastTry",
		"schemas/SlackLinked":         "name at",
		"schemas/SlackLinkTry":        "id startedAt state reason",
		"schemas/SlackLinkStart":      "authorizationUrl",
		"schemas/SlackChannelUnnamed": "bot",
	} {
		var got []string
		for _, m := range members.FindAllStringSubmatch(all[name], -1) {
			got = append(got, m[1])
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s has %q, want %q", name, got, want)
		}
	}
}

// Every operation of a person's own space says here how it takes the
// account, so that one added later fails until somebody decides it. Each
// names the account the device's items are of, in its query or its body,
// and none takes a bot's token (ADR-0522 decisions 3 and 13).
func TestEveryOperationOfASpaceNamesItsAccount(t *testing.T) {
	const query = "parameters/spaceAccount'"
	want := map[string]string{
		"getMySpace": query, "listMySpaceChanges": query, "getMySpaceFile": query, "putMySpaceFilePart": query,
		"finishMySpaceFile": query, "listMySpaceShares": query,
		"openMySpace": "MySpaceOpening", "closeMySpace": "MySpaceClosing", "writeMySpace": "MySpaceWrites",
		"beginMySpaceFile": "MySpaceFileDraft", "leaseMySpacePC": "MySpaceLeaseDraft", "setMySpaceShares": "MySpaceShareList",
	}
	parts := components(t)
	found := 0
	for id, op := range operations(t, api.OpenAPI) {
		if !strings.Contains(op.text, "      tags: [space]\n") {
			continue
		}
		found++
		by, ok := want[id]
		switch {
		case !ok:
			t.Errorf("%s is an operation of a space that this table does not place", id)
		case by == query && !strings.Contains(op.text, query):
			t.Errorf("%s names no account in its query", id)
		case by != query && (!strings.Contains(op.text, "schemas/"+by+"'") ||
			!regexp.MustCompile(`required: \[account\b`).MatchString(parts["schemas/"+by])):
			t.Errorf("%s does not take a %s that names the account", id, by)
		}
		if strings.Contains(op.text, "      security:\n") {
			t.Errorf("%s states its own security, want a person's sessions alone", id)
		}
	}
	if found != len(want) {
		t.Errorf("the space has %d operations, want %d", found, len(want))
	}
}

// Nothing garam says of an organization names a person's own space: no
// operation and no schema outside it has one of its, those of the access
// log, the organization's data and garam's staff among them (ADR-0522
// decision 4).
func TestNoOrganizationIsToldOfASpace(t *testing.T) {
	of := regexp.MustCompile(`schemas/MySpace|parameters/space[A-Z]`)
	all := operations(t, api.OpenAPI)
	if !of.MatchString(all["getMySpace"].text) {
		t.Error("control: getMySpace is not seen to be of a space")
	}
	for id, op := range all {
		if !strings.Contains(op.text, "      tags: [space]\n") && of.MatchString(op.text) {
			t.Errorf("%s names a person's own space", id)
		}
	}
	for name, text := range components(t) {
		if !strings.HasPrefix(name, "schemas/MySpace") && !strings.HasPrefix(name, "parameters/space") && of.MatchString(text) {
			t.Errorf("%s names a person's own space", name)
		}
	}
}
