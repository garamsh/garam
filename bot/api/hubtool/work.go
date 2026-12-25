package hubtool

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/garamsh/garam/bot/api/secretform"
	"github.com/garamsh/garam/bot/api/tasktool"
)

// NameWork names the work a bot is doing, which its owner is shown (bot ADR 0117 decision 9). It is
// none of Tools: a place lists it once it keeps the name.
const NameWork = "name_work"

// WorkAnnotations are NameWork's MCP tool annotations.
const WorkAnnotations = `{"readOnlyHint":true,"idempotentHint":true,"destructiveHint":false,"openWorldHint":false}`

// maxWorkName is the most characters of a work's name.
const maxWorkName = 60

var workTool = Tool{
	Name: NameWork,
	Description: "Name the work you are doing, in a few words, so your owner sees what it is: call it when you start work " +
		"that takes several steps, and again when the work changes. A later call replaces the name. " +
		"Write nothing personal, such as a person's name, a contact or a secret value, and copy nobody's text.",
	Schema: json.RawMessage(`{"type":"object","properties":{` +
		`"name":{"type":"string","description":"What the work is, in one short line"},` +
		`"done":{"type":"integer","minimum":0,"description":"How many of its parts are done"},` +
		`"total":{"type":"integer","minimum":1,"description":"How many parts it has"}},` +
		`"required":["name"],"additionalProperties":false}`),
}

// WorkTool is the tool NameWork.
func WorkTool() Tool { return workTool }

// Work is what a call of NameWork says: the name, one line of at most 60 characters, and how many of
// its parts are done of how many, each nil where the call gave none.
type Work struct {
	Name        string
	Done, Total *int
}

// ReadWork reads a call of NameWork. Every place that serves the tool, and a bot's process that reads
// the call, takes the name from here, so a name is checked before it leaves. An error is for the
// bot's model, and names nothing of the arguments.
func ReadWork(arguments json.RawMessage) (Work, error) {
	var args struct {
		Name  string `json:"name"`
		Done  *int   `json:"done"`
		Total *int   `json:"total"`
	}
	if err := tasktool.Decode(arguments, &args); err != nil {
		return Work{}, tasktool.ErrArguments
	}
	name, ok := WorkName(args.Name)
	if !ok {
		return Work{}, fmt.Errorf("the name is empty or holds what looks like a secret, so it was not kept: name the work in your own words")
	}
	if args.Done != nil && *args.Done < 0 || args.Total != nil && *args.Total < 1 ||
		args.Done != nil && args.Total != nil && *args.Done > *args.Total {
		return Work{}, fmt.Errorf("done is 0 or more and total 1 or more, with done no more than total")
	}

	return Work{Name: name, Done: args.Done, Total: args.Total}, nil
}

// WorkName makes name one line of at most 60 characters, and answers false where nothing is left of
// it or where it holds what has the form of a secret.
func WorkName(name string) (string, bool) {
	if secretform.Holds(name) {
		return "", false
	}
	line := strings.Join(strings.FieldsFunc(name, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}), " ")
	// Once more of the one line, where a form that a line break parted is whole again.
	if line == "" || secretform.Holds(line) {
		return "", false
	}
	if runes := []rune(line); len(runes) > maxWorkName {
		line = strings.TrimSpace(string(runes[:maxWorkName]))
	}

	return line, true
}
