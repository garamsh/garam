// Command icons draws the app's icon, packaging/garam-desktop.svg, as
// the files macOS and Windows take an app's icon from, so that none of
// them is committed beside it. It reads the shapes that file is made
// of and refuses any other.
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/tc-hib/winres"
)

func main() {
	source := flag.String("svg", "packaging/garam-desktop.svg", "the icon to draw")
	out := flag.String("out", "packaging/out/icons", "the folder to draw it into")
	syso := flag.String("syso", "", "where to write the icon the Windows build links into the executable")
	flag.Parse()
	err := write(*source, *out)
	if err == nil && *syso != "" {
		err = resource(filepath.Join(*out, "garam.ico"), *syso)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "icons:", err)
		os.Exit(1)
	}
}

// write draws source into out: garam.icns, garam.ico and the pictures a
// Windows package names.
func write(source, out string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	icon, err := parse(data)
	if err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	files := map[string][]byte{}
	if files["garam.icns"], err = icns(icon); err != nil {
		return err
	}
	if files["garam.ico"], err = ico(icon); err != nil {
		return err
	}
	for name, size := range map[string]int{"StoreLogo.png": 50, "Square44x44Logo.png": 44, "Square150x150Logo.png": 150} {
		if files[name], err = picture(icon, size); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(out, name), content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// executableIcon is the resource number Wails looks a window's icon up by.
const executableIcon = winres.ID(3)

// resource writes the object a Windows build for x86-64 links in, so
// that the executable and its windows carry the icon at ico.
func resource(ico, syso string) error {
	source, err := os.Open(ico)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	icon, err := winres.LoadICO(source)
	if err != nil {
		return fmt.Errorf("%s: %w", ico, err)
	}
	var set winres.ResourceSet
	if err := set.SetIcon(executableIcon, icon); err != nil {
		return err
	}
	var object bytes.Buffer
	if err := set.WriteObject(&object, winres.ArchAMD64); err != nil {
		return err
	}
	return os.WriteFile(syso, object.Bytes(), 0o644)
}

// icns is Apple's icon file: each entry is a type, its length and a PNG.
func icns(icon drawing) ([]byte, error) {
	var body bytes.Buffer
	for _, e := range []struct {
		kind string
		size int
	}{
		{"icp4", 16}, {"icp5", 32}, {"ic07", 128}, {"ic08", 256}, {"ic09", 512},
		{"ic10", 1024}, {"ic11", 32}, {"ic12", 64}, {"ic13", 256}, {"ic14", 512},
	} {
		content, err := picture(icon, e.size)
		if err != nil {
			return nil, err
		}
		body.WriteString(e.kind)
		body.Write(binary.BigEndian.AppendUint32(nil, uint32(8+len(content))))
		body.Write(content)
	}
	out := binary.BigEndian.AppendUint32([]byte("icns"), uint32(8+body.Len()))
	return append(out, body.Bytes()...), nil
}

// ico is Windows' icon file: a table of the pictures, then each as a PNG.
func ico(icon drawing) ([]byte, error) {
	sizes := []int{16, 24, 32, 48, 64, 256}
	table := []byte{0, 0, 1, 0, byte(len(sizes)), 0}
	offset := len(table) + 16*len(sizes)
	var body []byte
	for _, size := range sizes {
		content, err := picture(icon, size)
		if err != nil {
			return nil, err
		}
		// A side of 256 is written as 0.
		side := byte(size % 256)
		table = append(table, side, side, 0, 0, 1, 0, 32, 0)
		table = binary.LittleEndian.AppendUint32(table, uint32(len(content)))
		table = binary.LittleEndian.AppendUint32(table, uint32(offset+len(body)))
		body = append(body, content...)
	}
	return append(table, body...), nil
}

// drawing is one path filled with one colour on a square of side units,
// inside where a line out of it crosses its edges an odd number of times.
type drawing struct {
	side  float64
	fill  color.NRGBA
	rings [][]point
}

type point struct{ x, y float64 }

func parse(data []byte) (drawing, error) {
	var svg struct {
		ViewBox string `xml:"viewBox,attr"`
		Paths   []struct {
			Fill string `xml:"fill,attr"`
			Rule string `xml:"fill-rule,attr"`
			D    string `xml:"d,attr"`
		} `xml:"path"`
	}
	if err := xml.Unmarshal(data, &svg); err != nil {
		return drawing{}, err
	}
	var icon drawing
	box := strings.Fields(svg.ViewBox)
	if len(box) != 4 || box[0] != "0" || box[1] != "0" || box[2] != box[3] {
		return icon, fmt.Errorf("viewBox %q is not a square from 0 0", svg.ViewBox)
	}
	var err error
	if icon.side, err = strconv.ParseFloat(box[2], 64); err != nil {
		return icon, err
	}
	if len(svg.Paths) != 1 || svg.Paths[0].Rule != "evenodd" {
		return icon, errors.New("the icon is not one evenodd path")
	}
	p := svg.Paths[0]
	rgb, err := strconv.ParseUint(strings.TrimPrefix(p.Fill, "#"), 16, 32)
	if err != nil || len(p.Fill) != 7 {
		return icon, fmt.Errorf("fill %q is not #RRGGBB", p.Fill)
	}
	icon.fill = color.NRGBA{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 0xff}
	icon.rings, err = rings(p.D)
	return icon, err
}

// rings reads a path of M, H, V, A and Z, each written in full, an A
// being a quarter circle.
func rings(d string) ([][]point, error) {
	var tokens []string
	var number strings.Builder
	end := func() {
		if number.Len() > 0 {
			tokens = append(tokens, number.String())
			number.Reset()
		}
	}
	for _, r := range d {
		switch {
		case unicode.IsUpper(r):
			end()
			tokens = append(tokens, string(r))
		case r == ' ' || r == ',':
			end()
		default:
			number.WriteRune(r)
		}
	}
	end()

	var out [][]point
	var ring []point
	var at point
	for i := 0; i < len(tokens); {
		command := tokens[i]
		i++
		takes := map[string]int{"M": 2, "H": 1, "V": 1, "A": 7, "Z": 0}
		n, ok := takes[command]
		if !ok || i+n > len(tokens) {
			return nil, fmt.Errorf("path command %q is not one this reads", command)
		}
		v := make([]float64, n)
		for k := range v {
			f, err := strconv.ParseFloat(tokens[i+k], 64)
			if err != nil {
				return nil, fmt.Errorf("path command %q: %w", command, err)
			}
			v[k] = f
		}
		i += n
		switch command {
		case "M":
			at = point{v[0], v[1]}
			ring = []point{at}
		case "H":
			at.x = v[0]
			ring = append(ring, at)
		case "V":
			at.y = v[0]
			ring = append(ring, at)
		case "A":
			to := point{v[5], v[6]}
			arc, err := quarter(at, to, v[0], v[4] == 1)
			if err != nil {
				return nil, err
			}
			ring, at = append(ring, arc...), to
		case "Z":
			out = append(out, ring)
			ring = nil
		}
	}
	if len(out) == 0 || ring != nil {
		return nil, errors.New("the path does not close")
	}
	return out, nil
}

// quarter is the points of the quarter circle of radius r from a to b,
// turning with the clock where sweep is set.
func quarter(a, b point, r float64, sweep bool) ([]point, error) {
	if math.Abs(math.Abs(b.x-a.x)-r) > 1e-9 || math.Abs(math.Abs(b.y-a.y)-r) > 1e-9 {
		return nil, errors.New("an arc is not a quarter circle")
	}
	// Of the two corners of the square the ends span, the centre is the
	// one that turns the asked way.
	centre := point{a.x, b.y}
	if cross := (a.x-centre.x)*(b.y-centre.y) - (a.y-centre.y)*(b.x-centre.x); (cross > 0) != sweep {
		centre = point{b.x, a.y}
	}
	from := math.Atan2(a.y-centre.y, a.x-centre.x)
	turn := math.Pi / 2
	if !sweep {
		turn = -turn
	}
	const steps = 32
	out := make([]point, 0, steps)
	for i := 1; i <= steps; i++ {
		angle := from + turn*float64(i)/steps
		out = append(out, point{centre.x + r*math.Cos(angle), centre.y + r*math.Sin(angle)})
	}
	return out, nil
}

// inside reports whether p is filled.
func (d drawing) inside(p point) bool {
	in := false
	for _, ring := range d.rings {
		for i, a := range ring {
			b := ring[(i+1)%len(ring)]
			if (a.y > p.y) != (b.y > p.y) && p.x < a.x+(p.y-a.y)/(b.y-a.y)*(b.x-a.x) {
				in = !in
			}
		}
	}
	return in
}

// white shows through the letter's cuts, so that the letter reads on
// any desktop, dark or light.
var white = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}

// samples is how many points across a pixel decide its colour.
const samples = 4

// draw is the icon at size pixels a side.
func (d drawing) draw(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	// The square the letter is cut from, the first ring of the path,
	// bounds what is painted at all.
	square := drawing{rings: d.rings[:1]}
	unit := d.side / float64(size)
	for y := range size {
		for x := range size {
			filled, shape := 0, 0
			for j := range samples {
				for i := range samples {
					p := point{
						(float64(x) + (float64(i)+0.5)/samples) * unit,
						(float64(y) + (float64(j)+0.5)/samples) * unit,
					}
					if !square.inside(p) {
						continue
					}
					shape++
					if d.inside(p) {
						filled++
					}
				}
			}
			if shape == 0 {
				continue
			}
			mix := func(on, off uint8) uint8 {
				return uint8((int(on)*filled + int(off)*(shape-filled)) / shape)
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: mix(d.fill.R, white.R), G: mix(d.fill.G, white.G), B: mix(d.fill.B, white.B),
				A: uint8(255 * shape / (samples * samples)),
			})
		}
	}
	return img
}

func picture(icon drawing, size int) ([]byte, error) {
	var out bytes.Buffer
	if err := png.Encode(&out, icon.draw(size)); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
