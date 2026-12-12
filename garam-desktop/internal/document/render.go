package document

import (
	"bytes"
	"html"
	"regexp"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	goldmarkhtml "github.com/yuin/goldmark/renderer/html"

	"github.com/garamsh/garam/lib/errorx"
)

// markdown renders md as GitHub does, passing the HTML it carries on to
// the same sanitizing as an html document's.
var markdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithRendererOptions(goldmarkhtml.WithUnsafe()),
)

// shown is what a document's HTML may keep (ADR-0221): text, structure,
// tables, a disabled checkbox and an image whose bytes it carries. It
// keeps no script, no event handler, no style sheet, no frame, form or
// meta element, and no URL but an image's data: one, so nothing in it
// runs, loads from elsewhere or navigates.
var shown = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowStandardAttributes()
	p.AllowElements(
		"article", "aside", "section", "header", "footer", "main", "nav", "div", "span", "p", "br", "hr",
		"h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "pre", "code", "kbd", "samp", "var",
		"em", "strong", "b", "i", "u", "s", "del", "ins", "mark", "small", "sub", "sup",
		"abbr", "cite", "dfn", "q", "time", "ul", "ol", "li", "dl", "dt", "dd",
		"table", "thead", "tbody", "tfoot", "tr", "th", "td", "caption", "colgroup", "col",
		"figure", "figcaption", "details", "summary", "a",
	)
	p.AllowAttrs("colspan", "rowspan").Matching(bluemonday.Integer).OnElements("td", "th")
	p.AllowAttrs("align").Matching(regexp.MustCompile(`^(?i)(left|right|center|justify)$`)).
		OnElements("td", "th", "col", "p", "div")
	p.AllowAttrs("start").Matching(bluemonday.Integer).OnElements("ol")
	p.AllowAttrs("open").Matching(regexp.MustCompile(`^(open)?$`)).OnElements("details")
	p.AllowAttrs("class").Matching(regexp.MustCompile(`^language-[\w+-]+$`)).OnElements("code")
	// The task list of GitHub's Markdown, which no form holds.
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	p.AllowAttrs("checked", "disabled").Matching(regexp.MustCompile(`^(checked|disabled)?$`)).OnElements("input")
	// Its source is a data: URL of an image and nothing else: no scheme
	// but data is allowed, and no relative URL.
	p.AllowDataURIImages()
	p.AllowAttrs("src").OnElements("img")
	p.AllowAttrs("alt").Matching(bluemonday.Paragraph).OnElements("img")
	p.AllowAttrs("width", "height").Matching(bluemonday.NumberOrPercent).OnElements("img")
	p.AllowStyles(
		"color", "background-color", "text-align", "font-weight", "font-style", "font-size",
		"text-decoration", "white-space", "vertical-align", "line-height",
		"margin", "margin-top", "margin-right", "margin-bottom", "margin-left",
		"padding", "padding-top", "padding-right", "padding-bottom", "padding-left",
		"border-width", "border-style", "border-color", "border-collapse",
		"width", "height", "max-width", "list-style-type",
	).Globally()
	return p
}()

// HTML answers d's content as HTML the page shows in its sandboxed frame
// (ADR-0221): md rendered, html as it is, each kept to what shown
// allows, txt as preformatted text, and a canvas as the SVG of each
// page, with the images it holds.
func HTML(d Document, images []Image) (string, error) {
	switch d.Format {
	case FormatText:
		return "<pre>" + html.EscapeString(d.Content) + "</pre>", nil
	case FormatMarkdown:
		var rendered bytes.Buffer
		if err := markdown.Convert([]byte(d.Content), &rendered); err != nil {
			return "", errorx.Wrap(err, "render the document", errorx.KindInternal)
		}
		return shown.Sanitize(rendered.String()), nil
	case FormatHTML:
		return shown.Sanitize(d.Content), nil
	case FormatCanvas:
		return canvasHTML(d.Content, images)
	default:
		return "", ErrFormat
	}
}
