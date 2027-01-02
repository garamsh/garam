package card

import (
	"encoding/json"
	"fmt"
)

type oneOf struct {
	Const string `json:"const"`
	Title string `json:"title"`
}

type property struct {
	Type     string  `json:"type"`
	OneOf    []oneOf `json:"oneOf,omitempty"`
	MinItems int     `json:"minItems,omitempty"`
	Items    *items  `json:"items,omitempty"`
}

type items struct {
	AnyOf []oneOf `json:"anyOf"`
}

type properties struct {
	Pick  *property `json:"pick,omitempty"`
	Picks *property `json:"picks,omitempty"`
	Words *property `json:"words,omitempty"`
}

// Schema is the answer c asks for as the flat schema of an MCP
// elicitation: pick is one of the buttons, picks several of a Multiple
// card's, and words is one's own. A send and a call take no words.
func Schema(c Card) (json.RawMessage, error) {
	var p properties
	if len(c.Choices) > 0 {
		var offered []oneOf
		for _, choice := range c.Choices {
			offered = append(offered, oneOf{Const: choice.Const, Title: title(c, choice)})
		}
		if c.Multiple {
			p.Picks = &property{Type: "array", MinItems: 1, Items: &items{AnyOf: offered}}
		} else {
			p.Pick = &property{Type: "string", OneOf: offered}
		}
	}
	if c.Kind != KindSend && c.Kind != KindCall {
		p.Words = &property{Type: "string"}
	}
	out, err := json.Marshal(struct {
		Type       string     `json:"type"`
		Properties properties `json:"properties"`
	}{"object", p})
	if err != nil {
		return nil, fmt.Errorf("write the card's schema: %w", err)
	}
	return out, nil
}

// title is a button's own, or the name garam gave its target.
func title(c Card, choice Choice) string {
	if choice.Title != "" {
		return choice.Title
	}
	for _, f := range c.Facts {
		if f.Name == FactName && f.Of == choice.Const {
			return f.Value
		}
	}
	return choice.Const
}
