package hubtool

import (
	"encoding/json"
	"fmt"
	"slices"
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
	Description: "Name the work you are doing, in a few words of your person's language: call it together with your " +
		"first other tool, and again when the work changes. " +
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
		return Work{}, fmt.Errorf("the name is empty, too long or holds what looks like a secret, so it was not kept: name the work in your own words")
	}
	if args.Done != nil && *args.Done < 0 || args.Total != nil && *args.Total < 1 ||
		args.Done != nil && args.Total != nil && *args.Done > *args.Total {
		return Work{}, fmt.Errorf("done is 0 or more and total 1 or more, with done no more than total")
	}

	return Work{Name: name, Done: args.Done, Total: args.Total}, nil
}

// maxWorkArgument is the most bytes of a name that is read; what is kept of it is far shorter.
const maxWorkArgument = 1 << 10

// WorkName makes name one line of at most 60 characters, and answers false where nothing is left to
// see of it, where it is longer than a name could be, or where it holds what has the form of a
// secret, also one that unseen characters, spaces or line breaks part.
func WorkName(name string) (string, bool) {
	if len(name) > maxWorkArgument || secretform.HoldsInName(name) {
		return "", false
	}
	// seen is the line as it is checked, without any unseen character, and kept as it is shown.
	var seen, kept []rune
	var before rune
	runes := []rune(name)
	for i, r := range runes {
		switch {
		case unicode.IsSpace(r):
			seen, kept = append(seen, ' '), append(kept, ' ')
		case r == zeroWidthJoiner:
			// It makes one picture of the two it stands between.
			if picture(before) && i+1 < len(runes) && picture(runes[i+1]) {
				kept = append(kept, r)
			}
		case unicode.Is(unicode.Variation_Selector, r):
			kept = append(kept, r)
		case unseen(r):
		default:
			seen, kept = append(seen, r), append(kept, r)
		}
		if !unicode.Is(unicode.Variation_Selector, r) {
			before = r
		}
	}
	checked := strings.Fields(string(seen))
	if !slices.ContainsFunc(seen, func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)
	}) || secretform.HoldsInName(strings.Join(checked, " ")) {
		return "", false
	}
	for i := range checked {
		if secretform.HasForm(strings.Join(checked[i:], "")) {
			return "", false
		}
	}

	line := strings.Join(strings.Fields(string(kept)), " ")
	if runes := []rune(line); len(runes) > maxWorkName {
		line = strings.TrimSpace(string(runes[:maxWorkName]))
	}

	return line, true
}

const zeroWidthJoiner = '\u200d'

// picture says whether r is a picture character, or a tone of one.
func picture(r rune) bool { return unicode.Is(unicode.So, r) || r >= 0x1f3fb && r <= 0x1f3ff }

// unseen says whether r shows nothing: a control or format character, and the characters drawn
// blank, which are letters or symbols by their category.
func unseen(r rune) bool {
	switch r {
	case '\u115f', '\u1160', '\u3164', '\uffa0', '\u2800':
		return true
	}
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) ||
		unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
}
