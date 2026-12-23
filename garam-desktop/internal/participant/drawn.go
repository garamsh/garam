package participant

import (
	"encoding/json"
	"regexp"
	"unicode/utf16"
)

// Drawn is the look a bot is drawn with: the names of its body colour
// and of what it wears on its head, on its face and holds, each empty
// where it has none.
type Drawn struct {
	Color string `json:"color"`
	Head  string `json:"head"`
	Face  string `json:"face"`
	Tool  string `json:"tool"`
}

// characters are the looks a bot nobody decorated is given, in the
// order of BOT_CHARACTERS in lib/design's bot-look.ts, which draws
// them.
var characters = []Drawn{
	{Color: "indigo", Head: "headset"},
	{Color: "amber", Face: "glasses", Tool: "clipboard"},
	{Color: "teal", Head: "antenna", Tool: "magnifier"},
	{Color: "orange", Head: "hardhat", Tool: "wrench"},
	{Color: "rose", Head: "beanie", Tool: "pencil"},
	{Color: "lime", Head: "cap"},
}

// part is the form garam takes for the name of a part (ADR-0403).
var part = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// DrawnAs is the look the page draws the bot id with where saved is the
// look kept for it, as the page's parseBotLook reads it. A part this
// app's kit does not hold is answered all the same: a newer kit draws
// it.
func DrawnAs(id, saved string) Drawn {
	drawn := defaultLook(id)
	var kept map[string]any
	if json.Unmarshal([]byte(saved), &kept) != nil {
		return drawn
	}
	for _, slot := range []struct {
		name string
		to   *string
	}{{"color", &drawn.Color}, {"head", &drawn.Head}, {"face", &drawn.Face}, {"tool", &drawn.Tool}} {
		switch v, given := kept[slot.name]; v := v.(type) {
		case nil:
			if given && slot.name != "color" {
				*slot.to = ""
			}
		case string:
			if part.MatchString(v) {
				*slot.to = v
			}
		}
	}
	return drawn
}

// defaultLook is the character the bot's ID picks by its 32-bit FNV-1a
// hash over UTF-16 units, as the page's defaultBotLook does.
func defaultLook(id string) Drawn {
	hash := uint32(0x811c9dc5)
	for _, unit := range utf16.Encode([]rune(id)) {
		hash = (hash ^ uint32(unit)) * 0x01000193
	}
	return characters[hash%uint32(len(characters))]
}
