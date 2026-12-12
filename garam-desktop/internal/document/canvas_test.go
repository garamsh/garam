package document_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	boxLine   = `{"id":"e1","type":"rectangle","x":10,"y":10,"width":100,"height":50,"strokeColor":"#e03131","backgroundColor":"transparent","seed":7}`
	labelLine = `{"id":"e2","type":"text","x":20,"y":20,"width":60,"height":25,"text":"Hi <b>&\nthere","fontSize":20}`
	arrowLine = `{"id":"e3","type":"arrow","x":0,"y":100,"width":80,"height":0,"points":[[0,0],[80,0]]}`
)

func canvas(lines ...string) string {
	return strings.Join(append([]string{"garam-canvas 1", `# {"id":"p1","name":"Page 1"}`}, lines...), "\n")
}

func canvasDraft(content string) document.Draft {
	return document.Draft{Title: "Board", Content: content, Format: document.FormatCanvas}
}

func TestCanvas_KeepsOnlyWhatReadsAsPagesOfElements(t *testing.T) {
	big := fmt.Sprintf(`{"id":"b","type":"freedraw","x":0,"y":0,"text":"%s"}`, strings.Repeat("a", document.MaxElementBytes))
	many := []string{}
	for i := range document.MaxPageElements + 1 {
		many = append(many, fmt.Sprintf(`{"id":"e%d","type":"line","x":0,"y":0}`, i))
	}
	pages := []string{"garam-canvas 1"}
	for i := range document.MaxCanvasPages + 1 {
		pages = append(pages, fmt.Sprintf(`# {"id":"p%d","name":"n"}`, i))
	}
	refused := map[string]string{
		"no signature":           "# {\"id\":\"p1\",\"name\":\"a\"}\n" + boxLine,
		"no page":                "garam-canvas 1",
		"an element first":       "garam-canvas 1\n" + boxLine,
		"a page that is no id":   "garam-canvas 1\n# {\"name\":\"a\"}",
		"two pages one id":       canvas() + "\n" + `# {"id":"p1","name":"again"}`,
		"a line that is no JSON": canvas("{not json"),
		"two objects a line":     canvas(boxLine + boxLine),
		"an unknown type":        canvas(`{"id":"e1","type":"script","x":0,"y":0}`),
		"no element id":          canvas(`{"type":"line","x":0,"y":0}`),
		"one id twice":           canvas(boxLine, boxLine),
		"a color that is code":   canvas(`{"id":"e1","type":"rectangle","x":0,"y":0,"strokeColor":"red\" onload=\"x"}`),
		"an opacity over 100":    canvas(`{"id":"e1","type":"line","x":0,"y":0,"opacity":101}`),
		"a place far off":        canvas(`{"id":"e1","type":"line","x":1e30,"y":0}`),
		"an empty line":          canvas(boxLine, "", boxLine),
		"a line too long":        canvas(big),
		"too many elements":      canvas(many...),
		"too many pages":         strings.Join(pages, "\n"),
	}
	h := newHub(t)
	for name, content := range refused {
		t.Run(name, func(t *testing.T) {
			_, err := h.Create(t.Context(), "mira", canvasDraft(content))
			require.ErrorIs(t, err, document.ErrCanvas)
		})
	}

	d, err := h.Create(t.Context(), "mira", canvasDraft(canvas(boxLine, labelLine, arrowLine)+"\n"))
	require.NoError(t, err, "control: the same shape with its elements is kept")
	assert.Equal(t, document.FormatCanvas, d.Format)
}

func TestCanvas_IsBoundByTheContentLimit(t *testing.T) {
	h := newHub(t)
	lines := []string{}
	for i := range 20 {
		lines = append(lines, fmt.Sprintf(`{"id":"e%d","type":"text","x":0,"y":0,"text":"%s"}`, i, strings.Repeat("a", 7<<10)))
	}

	_, err := h.Create(t.Context(), "mira", canvasDraft(canvas(lines...)))

	require.ErrorIs(t, err, document.ErrTooLarge)
}

func TestCanvas_TwoEditorsMovingDifferentElementsConverge(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, "mira", canvasDraft(canvas(boxLine, labelLine)))
	require.NoError(t, err)
	moved := strings.Replace(labelLine, `"x":20`, `"x":99`, 1)
	_, err = h.Change(ctx, participant.OwnerID, d.ID, canvasDraftOver(canvas(boxLine, moved), 1))
	require.NoError(t, err)

	merged, err := h.Change(ctx, "mira", d.ID, canvasDraftOver(canvas(strings.Replace(boxLine, `"x":10`, `"x":11`, 1), labelLine, arrowLine), 1))

	require.NoError(t, err)
	assert.Equal(t, canvas(strings.Replace(boxLine, `"x":10`, `"x":11`, 1), moved, arrowLine), merged.Content)
}

func canvasDraftOver(content string, version int) document.Draft {
	d := canvasDraft(content)
	d.Version = version
	return d
}

func TestCanvas_ALiveEditThatBreaksTheShapeEndsTheSession(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	d, err := h.Create(ctx, "mira", canvasDraft(canvas(boxLine)))
	require.NoError(t, err)
	e := h.join(participant.OwnerID, d.ID)

	good := e.edit(document.Op{Retain: len(canvas(boxLine))}, document.Op{Insert: "\n" + labelLine})
	require.NoError(t, e.push(good), "control: a line added is kept")
	bad := e.edit(document.Op{Retain: 1}, document.Op{Insert: "X"})

	require.ErrorIs(t, e.push(bad), document.ErrResync)
	got, err := h.Get(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, canvas(boxLine, labelLine), got.Content, "the broken text is not kept")
}

func TestCanvas_IsShownAsOneSVGAPageThatRunsNothing(t *testing.T) {
	hostile := `{"id":"e9","type":"text","x":0,"y":0,"text":"</text><script>alert(1)</script>","name":"\"><script>"}`
	content := canvas(boxLine, labelLine, arrowLine, hostile) + "\n" + `# {"id":"p2","name":"<img src=x onerror=alert(1)>"}`

	shown, err := document.HTML(document.Document{Summary: document.Summary{Format: document.FormatCanvas}, Content: content}, nil)
	require.NoError(t, err)
	svg, err := document.CanvasSVG(content, "p1", nil)
	require.NoError(t, err)

	assert.Equal(t, 2, strings.Count(shown, "<svg "), "one image a page")
	assert.Contains(t, svg, `<rect x="10" y="10" width="100" height="50"`)
	assert.Contains(t, svg, `stroke="#e03131"`)
	assert.Contains(t, svg, "Hi &lt;b&gt;&amp;")
	assert.Contains(t, svg, "<path d=\"M0 100 L80 100\"", "the arrow's line")
	assert.NotRegexp(t, regexp.MustCompile(`(?i)<script|<img|<style|href|url\(|<foreignObject`), shown)
	assert.NotContains(t, shown, "Hi <b>")
}

func TestCanvas_ExportsOnePageOrRefusesOneItDoesNotHave(t *testing.T) {
	content := canvas(boxLine) + "\n" + `# {"id":"p2","name":"Two"}` + "\n" + labelLine

	first, err := document.CanvasSVG(content, "", nil)
	require.NoError(t, err)
	second, err := document.CanvasSVG(content, "p2", nil)
	require.NoError(t, err)
	_, missing := document.CanvasSVG(content, "p9", nil)

	assert.Contains(t, first, "<rect x=\"10\"")
	assert.NotContains(t, first, "<text")
	assert.Contains(t, second, "<text")
	require.ErrorIs(t, missing, document.ErrUnknownPage)
}

func TestCanvas_DoesNotDrawADeletedElement(t *testing.T) {
	gone := strings.Replace(boxLine, `"seed":7`, `"isDeleted":true`, 1)

	svg, err := document.CanvasSVG(canvas(gone), "", nil)

	require.NoError(t, err)
	assert.NotContains(t, svg, "#e03131")
}

func TestCanvas_NamesTheLineItCannotRead(t *testing.T) {
	_, err := newHub(t).Create(t.Context(), "mira", canvasDraft(canvas(boxLine, "{not json")))
	require.ErrorIs(t, err, document.ErrCanvas)
	code, params, ok := errorx.CodeOf(err)
	require.True(t, ok)
	assert.Equal(t, "document.canvas_line", code)
	assert.Equal(t, map[string]string{"line": "4"}, params)
}
