package document

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

// A canvas is a document in FormatCanvas (ADR-0229). Its content is the
// text the page's Excalidraw editor writes: a signature line, then for
// each page a "# " line holding {"id","name"} and the page's elements,
// one JSON object a line in drawing order. One element is one line, so
// the line merge keeps two edits to different elements apart.
const (
	// CanvasSignature is the first line of a canvas.
	CanvasSignature = "garam-canvas 1"
	canvasPage      = "# "
)

// The limits on a canvas, beside MaxContentBytes for the whole of it.
const (
	MaxCanvasPages        = 32
	MaxPageElements       = 1000
	MaxElementBytes       = 16 << 10
	MaxPageNameRunes      = 200
	maxCanvasCoordinate   = 1e7
	maxCanvasStrokeWidth  = 100
	maxCanvasFontSize     = 1000
	maxCanvasPoints       = 5000
	maxCanvasTextBytes    = 8 << 10
	canvasMargin          = 20.0
	canvasDefaultFontSize = 20.0
)

// ErrCanvas is canvas content the hub cannot read as pages of elements;
// the error that wraps it says which line and why.
var ErrCanvas = errorx.NewWithCode(errorx.KindInvalidArgument, "document.canvas",
	fmt.Sprintf("a canvas is the line %q, then pages: a %q line with {\"id\",\"name\"}, and its elements, one JSON object a line", CanvasSignature, canvasPage), nil)

// ErrUnknownPage is a page a canvas does not have.
var ErrUnknownPage = errorx.NewWithCode(errorx.KindNotFound, "document.unknown_page", "the canvas has no such page", nil)

// CanvasPage is one page of a canvas.
type CanvasPage struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Elements []CanvasElement `json:"elements"`
}

// CanvasElement is one element of a page: the fields the hub draws and
// checks, and the line it came from, whole, so what the hub does not
// know of an Excalidraw element is kept.
type CanvasElement struct {
	ID              string       `json:"id"`
	Type            string       `json:"type"`
	X               float64      `json:"x"`
	Y               float64      `json:"y"`
	Width           float64      `json:"width"`
	Height          float64      `json:"height"`
	Angle           float64      `json:"angle"`
	StrokeColor     string       `json:"strokeColor"`
	BackgroundColor string       `json:"backgroundColor"`
	StrokeWidth     *float64     `json:"strokeWidth"`
	Opacity         *float64     `json:"opacity"`
	Points          [][2]float64 `json:"points"`
	Text            string       `json:"text"`
	FontSize        float64      `json:"fontSize"`
	Name            string       `json:"name"`
	FileID          string       `json:"fileId"`
	IsDeleted       bool         `json:"isDeleted"`
	Raw             string       `json:"-"`
}

// elementTypes are the types of element a canvas holds.
var elementTypes = []string{
	"rectangle", "diamond", "ellipse", "arrow", "line", "freedraw", "text", "frame", "image",
}

// canvasColor is a color the SVG may carry: a hex color, a function
// color of numbers, or a plain name.
var canvasColor = regexp.MustCompile(`^(?:#[0-9a-fA-F]{3,8}|[a-zA-Z]{1,30}|(?:rgb|hsl)a?\([0-9 ,.%/]{1,60}\))$`)

// ParseCanvas reads content as a canvas, or says why it is none.
func ParseCanvas(content string) ([]CanvasPage, error) {
	if len(content) > MaxContentBytes {
		return nil, ErrTooLarge
	}
	lines := strings.Split(content, "\n")
	if lines[0] != CanvasSignature {
		return nil, canvasLine(1, "line 1 is not the signature")
	}
	var pages []CanvasPage
	ids := map[string]bool{}
	elements := map[string]bool{}
	for i, line := range lines[1:] {
		n := i + 2
		switch {
		case strings.HasPrefix(line, canvasPage):
			if len(pages) == MaxCanvasPages {
				return nil, canvasLine(n, fmt.Sprintf("line %d: a canvas has at most %d pages", n, MaxCanvasPages))
			}
			var p CanvasPage
			if err := json.Unmarshal([]byte(line[len(canvasPage):]), &p); err != nil {
				return nil, canvasLine(n, fmt.Sprintf("line %d: the page is not JSON with an id and a name", n))
			}
			if p.ID == "" || ids[p.ID] {
				return nil, canvasLine(n, fmt.Sprintf("line %d: a page needs an id no other has", n))
			}
			if utf8.RuneCountInString(p.Name) > MaxPageNameRunes {
				return nil, canvasLine(n, fmt.Sprintf("line %d: a page's name is at most %d characters", n, MaxPageNameRunes))
			}
			ids[p.ID] = true
			p.Elements = []CanvasElement{}
			pages = append(pages, p)
			elements = map[string]bool{}
		case line == "":
			if i != len(lines)-2 {
				return nil, canvasLine(n, fmt.Sprintf("line %d is empty", n))
			}
		default:
			if len(pages) == 0 {
				return nil, canvasLine(n, fmt.Sprintf("line %d: an element comes before any page", n))
			}
			e, err := parseElement(line)
			if err != nil {
				return nil, canvasLine(n, fmt.Sprintf("line %d: %s", n, err))
			}
			if elements[e.ID] {
				return nil, canvasLine(n, fmt.Sprintf("line %d: the element id %q stands twice on the page", n, e.ID))
			}
			elements[e.ID] = true
			p := &pages[len(pages)-1]
			if len(p.Elements) == MaxPageElements {
				return nil, canvasLine(n, fmt.Sprintf("line %d: a page has at most %d elements", n, MaxPageElements))
			}
			p.Elements = append(p.Elements, e)
		}
	}
	if len(pages) == 0 {
		return nil, errorx.Wrap(ErrCanvas, "a canvas has a page")
	}
	return pages, nil
}

func parseElement(line string) (CanvasElement, error) {
	if len(line) > MaxElementBytes {
		return CanvasElement{}, fmt.Errorf("an element is at most %d bytes", MaxElementBytes)
	}
	var e CanvasElement
	dec := json.NewDecoder(strings.NewReader(line))
	if err := dec.Decode(&e); err != nil || dec.More() {
		return CanvasElement{}, fmt.Errorf("the element is not one JSON object with the fields of an Excalidraw element")
	}
	e.Raw = line
	if e.ID == "" {
		return CanvasElement{}, fmt.Errorf("an element needs an id")
	}
	if !slices.Contains(elementTypes, e.Type) {
		return CanvasElement{}, fmt.Errorf("an element's type is one of %s", strings.Join(elementTypes, ", "))
	}
	for _, v := range []float64{e.X, e.Y, e.Width, e.Height} {
		if math.IsNaN(v) || math.Abs(v) > maxCanvasCoordinate {
			return CanvasElement{}, fmt.Errorf("a position and a size are numbers within ±%g", maxCanvasCoordinate)
		}
	}
	if e.StrokeWidth != nil && (*e.StrokeWidth < 0 || *e.StrokeWidth > maxCanvasStrokeWidth) {
		return CanvasElement{}, fmt.Errorf("strokeWidth is 0 to %d", maxCanvasStrokeWidth)
	}
	if e.Opacity != nil && (*e.Opacity < 0 || *e.Opacity > 100) {
		return CanvasElement{}, fmt.Errorf("opacity is 0 to 100")
	}
	if e.FontSize < 0 || e.FontSize > maxCanvasFontSize {
		return CanvasElement{}, fmt.Errorf("fontSize is 0 to %d", maxCanvasFontSize)
	}
	if len(e.Points) > maxCanvasPoints {
		return CanvasElement{}, fmt.Errorf("an element has at most %d points", maxCanvasPoints)
	}
	for _, p := range e.Points {
		if math.Abs(p[0]) > maxCanvasCoordinate || math.Abs(p[1]) > maxCanvasCoordinate {
			return CanvasElement{}, fmt.Errorf("a point is within ±%g", maxCanvasCoordinate)
		}
	}
	if len(e.Text) > maxCanvasTextBytes {
		return CanvasElement{}, fmt.Errorf("an element's text is at most %d bytes", maxCanvasTextBytes)
	}
	for _, c := range []string{e.StrokeColor, e.BackgroundColor} {
		if c != "" && !canvasColor.MatchString(c) {
			return CanvasElement{}, fmt.Errorf("%q is not a color", c)
		}
	}
	return e, nil
}

// CanvasSVG draws the page of a canvas with the id as an SVG image, the
// first page where id is empty. It is made of the numbers, colors and
// escaped text the canvas passed ParseCanvas with, and holds no script,
// style sheet or address.
func CanvasSVG(content, page string, images []Image) (string, error) {
	pages, err := ParseCanvas(content)
	if err != nil {
		return "", err
	}
	i := 0
	if page != "" {
		if i = slices.IndexFunc(pages, func(p CanvasPage) bool { return p.ID == page }); i < 0 {
			return "", ErrUnknownPage
		}
	}
	return drawPage(pages[i], imageSet(images)), nil
}

// canvasHTML is every page's SVG, one after the other, as a canvas's
// document is shown.
func canvasHTML(content string, images []Image) (string, error) {
	pages, err := ParseCanvas(content)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	set := imageSet(images)
	for _, p := range pages {
		b.WriteString("<figure><figcaption>" + html.EscapeString(p.Name) + "</figcaption>" + drawPage(p, set) + "</figure>")
	}
	return b.String(), nil
}

func num(v float64) string { return strconv.FormatFloat(round(v), 'f', -1, 64) }

func round(v float64) float64 { return math.Round(v*100) / 100 }

func drawPage(p CanvasPage, images map[string]Image) string {
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, e := range p.Elements {
		if e.IsDeleted {
			continue
		}
		x0, y0, x1, y1 := bounds(e)
		minX, minY, maxX, maxY = math.Min(minX, x0), math.Min(minY, y0), math.Max(maxX, x1), math.Max(maxY, y1)
	}
	if minX > maxX {
		minX, minY, maxX, maxY = 0, 0, 0, 0
	}
	minX, minY, maxX, maxY = minX-canvasMargin, minY-canvasMargin, maxX+canvasMargin, maxY+canvasMargin
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="%s %s %s %s" width="%s" height="%s">`,
		num(minX), num(minY), num(maxX-minX), num(maxY-minY), num(maxX-minX), num(maxY-minY))
	fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s" fill="#ffffff"/>`,
		num(minX), num(minY), num(maxX-minX), num(maxY-minY))
	for _, e := range p.Elements {
		if !e.IsDeleted {
			drawElement(&b, e, images)
		}
	}
	b.WriteString("</svg>")
	return b.String()
}

// bounds is the box an element covers, over its points where it has
// them.
func bounds(e CanvasElement) (x0, y0, x1, y1 float64) {
	x0, y0, x1, y1 = e.X, e.Y, e.X+e.Width, e.Y+e.Height
	for _, pt := range e.Points {
		x0, x1 = math.Min(x0, e.X+pt[0]), math.Max(x1, e.X+pt[0])
		y0, y1 = math.Min(y0, e.Y+pt[1]), math.Max(y1, e.Y+pt[1])
	}
	if e.Type == "text" {
		w, h := textSize(e)
		x1, y1 = math.Max(x1, e.X+w), math.Max(y1, e.Y+h)
	}
	return min(x0, x1), min(y0, y1), max(x0, x1), max(y0, y1)
}

func fontSize(e CanvasElement) float64 {
	if e.FontSize > 0 {
		return e.FontSize
	}
	return canvasDefaultFontSize
}

// textSize estimates the box of an element's text, which a font would
// measure.
func textSize(e CanvasElement) (w, h float64) {
	lines := strings.Split(e.Text, "\n")
	for _, l := range lines {
		w = math.Max(w, float64(utf8.RuneCountInString(l))*fontSize(e)*0.6)
	}
	return w, float64(len(lines)) * fontSize(e) * 1.25
}

func drawElement(b *bytes.Buffer, e CanvasElement, images map[string]Image) {
	stroke, fill := e.StrokeColor, e.BackgroundColor
	if stroke == "" {
		stroke = "#1e1e1e"
	}
	if fill == "" {
		fill = "transparent"
	}
	width := 2.0
	if e.StrokeWidth != nil {
		width = *e.StrokeWidth
	}
	opacity := 1.0
	if e.Opacity != nil {
		opacity = *e.Opacity / 100
	}
	transform := ""
	if e.Angle != 0 {
		transform = fmt.Sprintf(` transform="rotate(%s %s %s)"`, num(e.Angle*180/math.Pi),
			num(e.X+e.Width/2), num(e.Y+e.Height/2))
	}
	style := fmt.Sprintf(`stroke="%s" stroke-width="%s" fill="%s" opacity="%s"%s`,
		html.EscapeString(stroke), num(width), html.EscapeString(fill), num(opacity), transform)
	switch e.Type {
	case "rectangle", "frame":
		fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" %s/>`, num(e.X), num(e.Y), num(e.Width), num(e.Height), style)
		if e.Type == "frame" && e.Name != "" {
			fmt.Fprintf(b, `<text x="%s" y="%s" font-size="14" fill="#555555">%s</text>`, num(e.X), num(e.Y-6), html.EscapeString(e.Name))
		}
	case "image":
		if img, ok := images[e.FileID]; ok {
			fmt.Fprintf(b, `<image x="%s" y="%s" width="%s" height="%s" preserveAspectRatio="none" opacity="%s"%s href="data:%s;base64,%s"/>`,
				num(e.X), num(e.Y), num(e.Width), num(e.Height), num(opacity), transform, img.Mime, base64.StdEncoding.EncodeToString(img.Data))
			break
		}
		fmt.Fprintf(b, `<rect x="%s" y="%s" width="%s" height="%s" stroke="#999999" stroke-dasharray="4 4" fill="#eeeeee" opacity="%s"%s/>`,
			num(e.X), num(e.Y), num(e.Width), num(e.Height), num(opacity), transform)
	case "ellipse":
		fmt.Fprintf(b, `<ellipse cx="%s" cy="%s" rx="%s" ry="%s" %s/>`,
			num(e.X+e.Width/2), num(e.Y+e.Height/2), num(math.Abs(e.Width)/2), num(math.Abs(e.Height)/2), style)
	case "diamond":
		cx, cy := e.X+e.Width/2, e.Y+e.Height/2
		fmt.Fprintf(b, `<polygon points="%s,%s %s,%s %s,%s %s,%s" %s/>`,
			num(cx), num(e.Y), num(e.X+e.Width), num(cy), num(cx), num(e.Y+e.Height), num(e.X), num(cy), style)
	case "line", "arrow", "freedraw":
		if len(e.Points) < 2 {
			return
		}
		var d strings.Builder
		for i, pt := range e.Points {
			op := "L"
			if i == 0 {
				op = "M"
			}
			fmt.Fprintf(&d, "%s%s %s ", op, num(e.X+pt[0]), num(e.Y+pt[1]))
		}
		linefill := "none"
		if e.Type == "freedraw" {
			linefill = stroke
		}
		fmt.Fprintf(b, `<path d="%s" stroke="%s" stroke-width="%s" fill="%s" stroke-linecap="round" stroke-linejoin="round" opacity="%s"%s/>`,
			strings.TrimSpace(d.String()), html.EscapeString(stroke), num(width), html.EscapeString(linefill), num(opacity), transform)
		if e.Type == "arrow" {
			drawArrowhead(b, e, stroke, width, opacity)
		}
	case "text":
		for i, l := range strings.Split(e.Text, "\n") {
			fmt.Fprintf(b, `<text x="%s" y="%s" font-size="%s" fill="%s" opacity="%s" xml:space="preserve"%s>%s</text>`,
				num(e.X), num(e.Y+fontSize(e)*(1+1.25*float64(i))-fontSize(e)*0.2), num(fontSize(e)),
				html.EscapeString(stroke), num(opacity), transform, html.EscapeString(l))
		}
	}
}

func drawArrowhead(b *bytes.Buffer, e CanvasElement, stroke string, width, opacity float64) {
	a, z := e.Points[len(e.Points)-2], e.Points[len(e.Points)-1]
	angle := math.Atan2(z[1]-a[1], z[0]-a[0])
	size := 12 + width
	x, y := e.X+z[0], e.Y+z[1]
	fmt.Fprintf(b, `<path d="M%s %s L%s %s M%s %s L%s %s" stroke="%s" stroke-width="%s" fill="none" stroke-linecap="round" opacity="%s"/>`,
		num(x), num(y), num(x-size*math.Cos(angle-0.5)), num(y-size*math.Sin(angle-0.5)),
		num(x), num(y), num(x-size*math.Cos(angle+0.5)), num(y-size*math.Sin(angle+0.5)),
		html.EscapeString(stroke), num(width), num(opacity))
}

// imageSet is images by id, the ones a canvas draws its image elements
// with.
func imageSet(images []Image) map[string]Image {
	set := make(map[string]Image, len(images))
	for _, i := range images {
		set[i.ID] = i
	}
	return set
}

// canvasLine is ErrCanvas for the line n of the content, which the page
// words with the number so the person finds it.
func canvasLine(n int, why string) error {
	return errorx.WrapWithCode(ErrCanvas, "document.canvas_line", why,
		map[string]string{"line": strconv.Itoa(n)})
}
