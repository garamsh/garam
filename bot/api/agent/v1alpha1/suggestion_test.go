package v1alpha1_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

func TestShowableSuggestion_SUGG1(t *testing.T) {
	for _, text := range []string{"run the tests", "테스트를 돌려 줘", "일본어로　바꿔", "ship it 🚀", "café — 50%"} {
		assert.True(t, v1alpha1.ShowableSuggestion(text), "%q", text)
	}
	assert.False(t, v1alpha1.ShowableSuggestion(""))
	assert.False(t, v1alpha1.ShowableSuggestion("   "))
	assert.False(t, v1alpha1.ShowableSuggestion(strings.Repeat("a", v1alpha1.MaxSuggestionBytes+1)))
	assert.False(t, v1alpha1.ShowableSuggestion("run \xff"), "not UTF-8")
	for kind, r := range map[string]rune{
		"a line break, Cc":             '\n',
		"an escape, Cc":                '\x1b',
		"a zero width space, Cf":       '\u200b',
		"a right-to-left override, Cf": '\u202e',
		"a tag character, Cf":          '\U000e0061',
		"a line separator, Zl":         '\u2028',
		"a paragraph separator, Zp":    '\u2029',
		"a private use character, Co":  '\ue000',
		"an unassigned code point":     '\U000e0080',
		"a variation selector":         '\ufe0f',
		"a supplementary selector":     '\U000e0100',
		"a Hangul choseong filler":     '\u115f',
		"a Hangul jungseong filler":    '\u1160',
		"a Hangul filler":              '\u3164',
		"a halfwidth Hangul filler":    '\uffa0',
		"a blank braille pattern":      '\u2800',
		"a combining grapheme joiner":  '\u034f',
	} {
		assert.False(t, v1alpha1.ShowableSuggestion("run "+string(r)+"the tests"), "%s", kind)
	}
}
