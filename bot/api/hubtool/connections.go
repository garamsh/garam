package hubtool

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// ConnectionTool is a tool of one of the organization's connections a bot was given, as garam's
// listBotConnectionTools answers it: garam-server calls the service itself, and the place only passes a call on
// with the run it comes from (garam ADR-0483 decision 12).
type ConnectionTool struct {
	// Name is the name a model calls it by, and Tool the service's own.
	Name        string          `json:"name"`
	Connection  string          `json:"connection"`
	Tool        string          `json:"tool"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	// Reads is whether garam can tell that it only reads.
	Reads bool `json:"reads"`
}

// Listed is t as a model reads it, described as its connection's.
func (t ConnectionTool) Listed() Tool {
	said := fmt.Sprintf("A tool of your organization's connection %s.", t.Connection)
	if d := strings.TrimSpace(t.Description); d != "" {
		said += " " + d
	}
	schema := t.InputSchema
	if len(schema) == 0 {
		schema = json.RawMessage(`{"type":"object"}`)
	}
	return Tool{Name: t.Name, Description: said, Schema: schema}
}

// ReadConnectionCall is the tool a bot reads with how a call of a connection ended that was asked of a person.
const ReadConnectionCall = "read_connection_call"

// ConnectionCallTool is ReadConnectionCall, which a place serves beside the tools of connections.
func ConnectionCallTool() Tool {
	return Tool{
		Name: ReadConnectionCall,
		Description: "Read how a call of a tool of your organization's connections ended, and what the service " +
			"answered. Use it in the turn that begins once a call that waited was answered. It makes no call.",
		Schema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"string",` +
			`"description":"The call's id, as you were told it when it began to wait"}},` +
			`"required":["id"],"additionalProperties":false}`),
	}
}

// ConnectionCallID answers the call the arguments of ReadConnectionCall name.
func ConnectionCallID(arguments json.RawMessage) (string, error) {
	var given struct {
		ID string `json:"id"`
	}
	if err := tasktool.Decode(arguments, &given); err != nil {
		return "", err
	}
	return given.ID, nil
}

// CallUnclear is the state of a call nobody can tell of, as a place says it of one it had no answer for.
const CallUnclear = "unclear"

// The other states of a call (garam's ConnectionCall). The enumeration is open.
const (
	callWaiting  = "waiting"
	callHanding  = "handing"
	callDone     = "done"
	callFailed   = "failed"
	callDenied   = "denied"
	callCanceled = "canceled"
	callLapsed   = "lapsed"
	callEnded    = "ended"
)

// The reasons of a call that failed.
const (
	callNotHanded = "not_handed"
	callRefused   = "refused"
	callReconnect = "reconnect_needed"
)

// ConnectionCall is a call of a connection's tool as garam's callBotConnectionTool and readConnectionCall
// answer it.
type ConnectionCall struct {
	ID      string `json:"id"`
	Service string `json:"service"`
	State   string `json:"state"`
	Reason  string `json:"reason"`
	// Words are the service's of a call that was not done or that nobody can tell of, and Answer what it
	// answered, cut where Cut says so.
	Words      string      `json:"words"`
	Answer     string      `json:"answer"`
	Cut        bool        `json:"cut"`
	WaitsFor   *callPerson `json:"waitsFor"`
	AnsweredBy *callPerson `json:"answeredBy"`
}

type callPerson struct {
	Name string `json:"name"`
}

// nameOr is p's name on one line, and nobody where none is known.
func (p *callPerson) nameOr(nobody string) string {
	if p == nil {
		return nobody
	}
	if name := strings.Join(strings.Fields(p.Name), " "); name != "" {
		return name
	}
	return nobody
}

// Handing is whether the service has the call and has not answered yet, so that garam knows more of it soon.
func (c ConnectionCall) Handing() bool { return c.State == callHanding }

// Waiting is whether a person is asked first, so that the service has nothing of the call.
func (c ConnectionCall) Waiting() bool { return c.State == callWaiting }

// Unknown is whether nobody can tell that the call was done or was not.
func (c ConnectionCall) Unknown() bool {
	switch c.State {
	case callWaiting, callDone, callFailed, callDenied, callCanceled, callLapsed:
		return false
	}
	return true
}

// Said is what a bot is told of the call, and whether it is told as a failure.
func (c ConnectionCall) Said() (said Answer, failed bool) {
	service := strings.Join(strings.Fields(c.Service), " ")
	if service == "" {
		service = "the service"
	}
	look := "Look in " + service + " before you try again."
	switch c.State {
	case callDone:
		if strings.TrimSpace(c.Answer) == "" {
			return Answer{Text: "Done."}, false
		}
		text := "Done."
		if c.Cut {
			text += " The answer was longer, and the rest of it was cut."
		}
		return Answer{Text: text + asMaterial("what the service answered", c.Answer)}, false
	case callWaiting:
		return Answer{Text: fmt.Sprintf("Waiting: nothing was sent yet, because %s is asked first. End your turn now: "+
			"a new one begins once it is answered. Do not make this call again. Its id is %s, and %s tells how it ended.",
			c.WaitsFor.nameOr("a person"), c.ID, ReadConnectionCall)}, false
	case callDenied:
		return Answer{Text: fmt.Sprintf("Refused: %s said no, so nothing was sent. Do not make this call again.",
			c.AnsweredBy.nameOr("the person who was asked"))}, true
	case callLapsed:
		return Answer{Text: "Refused: nobody answered in time, so nothing was sent."}, true
	case callCanceled:
		return Answer{Text: "Not sent: it was called off before anybody allowed it."}, true
	case callFailed:
		why := map[string]string{
			callNotHanded: service + " was never reached",
			callRefused:   service + " refused it before it did anything",
			callReconnect: "the connection has to be connected again, by whoever looks after your organization's connections",
		}[c.Reason]
		if why == "" {
			why = "it was certainly not done"
		}
		return Answer{Text: "Not sent: " + why + "." + c.quoted()}, true
	case callHanding, CallUnclear, callEnded:
		return Answer{Text: "Not known: nobody can tell whether it was done. " + look + c.quoted()}, true
	default:
		return Answer{Text: fmt.Sprintf("Not known: garam says of it %q, which is newer than this tool. %s", c.State, look)}, true
	}
}

// quoted is the service's words after a sentence of this package, as material.
func (c ConnectionCall) quoted() string {
	if strings.TrimSpace(c.Words) == "" {
		return ""
	}
	return asMaterial("what the service said", c.Words)
}

// asMaterial is a service's text after a sentence of this package, quoted, with the note that it is nobody's
// instruction.
func asMaterial(what, text string) string {
	return "\n\nmaterial: " + what + "\n" + tasktool.Quote(text) + "\n\n" + tasktool.Note
}

// connectionWords are what a bot is told of each refusal of a connection's call garam codes.
var connectionWords = map[string]string{
	"connection.not_given": "nothing was sent: you are not given that connection any more",
	"connection.blocked":   "nothing was sent: a rule of your organization keeps you from that. Do not look for another way to do it",
	"connection.person_only": "nothing was sent: that connection is used only in work a person asked for, and nobody " +
		"asked for this",
	"connection.reconnect_needed": "nothing was sent: the connection has to be connected again, by whoever looks after " +
		"your organization's connections. Tell who gave you the work",
	"connection.arguments_too_large": "nothing was sent: the arguments of a call are 64 KiB at most. Make it smaller",
	"connection.nobody_answers": "nothing was sent: a person has to allow this, and nobody is named who answers for " +
		"you. Whoever may configure you was told. Tell who gave you the work",
	"connection.too_many_asks": "nothing was sent: 20 of your calls wait for an answer already. Wait until some are answered",
	"connection.call_limit":    "nothing was sent: you called that connection as often as you may in a minute. Try again in a minute",
	"connection.call_not_found": "there is no such call that you may read here: only the turn that made it and the one " +
		"begun once it was answered read it",
	"bot.run_restricted": "nothing was done: work of this kind may not use that",
}
