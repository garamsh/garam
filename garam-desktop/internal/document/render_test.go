package document_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// hostile is content a bot may write to run script, reach the app, load
// from elsewhere or navigate, each with a word of its own to show that
// the safe part around it is kept.
var hostile = map[string]string{
	"a script":                    `<script>alert(1)</script>`,
	"a handler":                   `<img src="data:image/png;base64,iVBORw0KGgo=" onerror="alert(1)">`,
	"a handler on text":           `<p onclick="alert(1)" onmouseover="alert(1)">kept</p>`,
	"a remote image":              `<img src="https://evil.example/p.png">`,
	"a scheme-relative image":     `<img src="//evil.example/p.png">`,
	"a relative image":            `<img src="p.png">`,
	"a srcset":                    `<img srcset="https://evil.example/p.png 2x" src="data:image/png;base64,iVBORw0KGgo=">`,
	"a javascript link":           `<a href="javascript:alert(1)">kept</a>`,
	"a remote link":               `<a href="https://evil.example" target="_top">kept</a>`,
	"a form":                      `<form action="https://evil.example"><input name="q"><button formaction="https://evil.example">kept</button></form>`,
	"a refresh":                   `<meta http-equiv="refresh" content="0;url=https://evil.example">`,
	"a base":                      `<base href="https://evil.example/">`,
	"a style sheet":               `<link rel="stylesheet" href="https://evil.example/a.css">`,
	"a style element":             `<style>@import url(https://evil.example/a.css); p{background:url(https://evil.example/b)}</style>`,
	"a style attribute's url":     `<div style="background-image:url(https://evil.example/c)">kept</div>`,
	"a frame":                     `<iframe src="https://evil.example" srcdoc="<script>alert(1)</script>"></iframe>`,
	"an object":                   `<object data="https://evil.example/o"></object><embed src="https://evil.example/e">`,
	"svg":                         `<svg><script>alert(1)</script><image href="https://evil.example/i"/><a xlink:href="javascript:alert(1)">x</a></svg>`,
	"media":                       `<video src="https://evil.example/v.mp4" poster="https://evil.example/p"></video><audio><source src="https://evil.example/a"></audio>`,
	"mutation":                    `<noscript><p title="</noscript><img src=x onerror=alert(1)>">kept</p></noscript>`,
	"a wails call":                `<img src=x onerror="window._wails.invoke('x')">`,
	"a data URL that is no image": `<img src="data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==">`,
}

// forbidden is what no shown document holds.
var forbidden = regexp.MustCompile(`(?i)<script|<iframe|<frame|<object|<embed|<form|<button|<meta|<base|<link|` +
	`<style|<svg|<video|<audio|<source|\son\w+\s*=|href|srcset|action|javascript:|evil\.example|url\(|@import|` +
	`src="(?:[^d]|d[^a])|text/html|_wails`)

func TestHTML_KeepsNothingThatRunsLoadsOrNavigates(t *testing.T) {
	for name, content := range hostile {
		t.Run(name, func(t *testing.T) {
			for _, format := range []document.Format{document.FormatHTML, document.FormatMarkdown} {
				shown, err := document.HTML(document.Document{Content: "<p>before</p>\n\n" + content, Format: format}, nil)
				require.NoError(t, err)

				assert.NotRegexp(t, forbidden, shown, format)
				assert.Contains(t, shown, "before", format)
			}
		})
	}
}

func TestHTML_MarkdownCarryingNothingButMarkdownIsHeldTheSame(t *testing.T) {
	shown, err := document.HTML(document.Document{Format: document.FormatMarkdown, Content: "" +
		"[a link](https://evil.example) and <https://evil.example/auto> and " +
		"![an image](https://evil.example/i.png) and [js](javascript:alert(1))\n"}, nil)
	require.NoError(t, err)

	// An autolink's address stays, as text and not as a link.
	assert.Contains(t, shown, " https://evil.example/auto ")
	assert.NotRegexp(t, forbidden, strings.ReplaceAll(shown, " https://evil.example/auto ", ""))
	assert.Contains(t, shown, "a link")
	assert.Contains(t, shown, "js")
}

func TestHTML_ShowsWhatADocumentSays(t *testing.T) {
	image := `data:image/png;base64,iVBORw0KGgo=`
	for name, c := range map[string]struct {
		format  document.Format
		content string
		holds   []string
	}{
		"markdown": {
			document.FormatMarkdown,
			"# Plan\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n- [x] done\n- [ ] next\n\n```go\nx := 1\n```\n\n~~old~~ **new**\n",
			[]string{
				"<h1", "Plan</h1>", "<table>", "<td>1</td>", `<input checked="" disabled="" type="checkbox"`,
				`<code class="language-go">`, "<del>old</del>", "<strong>new</strong>",
			},
		},
		"html": {
			document.FormatHTML,
			`<h2 title="t">Report</h2><p style="color: red; text-align: center">red</p><img src="` + image + `" alt="dot">` +
				`<details open><summary>more</summary>hidden</details>`,
			[]string{
				`<h2 title="t">Report</h2>`, `style="color: red; text-align: center"`, `src="` + image + `"`, `alt="dot"`,
				"<details open", "<summary>more</summary>",
			},
		},
		"text": {
			document.FormatText,
			"<script>alert(1)</script> & more",
			[]string{"<pre>&lt;script&gt;alert(1)&lt;/script&gt; &amp; more</pre>"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			shown, err := document.HTML(document.Document{Format: c.format, Content: c.content}, nil)
			require.NoError(t, err)
			for _, want := range c.holds {
				assert.Contains(t, shown, want)
			}
		})
	}
}

func TestHTML_RefusesAnotherFormat(t *testing.T) {
	_, err := document.HTML(document.Document{Format: "pdf", Content: "x"}, nil)
	require.ErrorIs(t, err, document.ErrFormat)
}
