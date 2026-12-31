// SPDX-License-Identifier: GPL-3.0-or-later

package artwork

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/asphaltbuffet/groundhog/internal/job"

	"github.com/xo/okage/roxmltree"
	"github.com/xo/okage/svg"
	"golang.org/x/image/font/gofont/goregular"
)

const (
	mmPerInch = 25.4

	cssDPI = 96
	oldDPI = 90 // what Inkscape used before 0.92

	// precision is what positions are rounded to, in mm. The library's numbers have only about 7 digits, so
	// a shape on the edge of the mat could otherwise end up outside it.
	precision = 0.001
)

// ReadSVG reads an SVG file, which may be compressed. The shapes are scaled by the factor, keeping the
// top-left corner of their bounding box in place; the page's size is not. Scaling happens here, so that
// curves are as close to their lines at the finished size as they should be.
func ReadSVG(data []byte, scale float64) (Artwork, error) {
	doc, given, err := parseXML(data)
	if err != nil {
		return Artwork{}, err
	}

	page := readPage(doc.RootElement())
	dpi := page.dpi()

	tree, err := svg.FromXMLTree(doc,
		svg.WithDPI(float32(dpi)),
		svg.WithFontResolver(anyFont{}),
		// Without these, the library would read linked files and print its own warnings.
		svg.WithImageHrefResolver(svg.ImageHrefResolver{ResolveString: linkedImage}),
		svg.WithLogger(slog.New(slog.DiscardHandler)),
	)
	if err != nil {
		return Artwork{}, fmt.Errorf("reading the SVG: %w", err)
	}

	r := reader{mmPerPixel: mmPerInch / dpi * scale, scale: scale, named: layers(doc.RootElement(), given)}
	r.corner = job.Point{X: math.Inf(1), Y: math.Inf(1)}
	r.ownCorner = r.corner
	r.group(tree.Root())
	r.unread(doc.RootElement(), false)
	// Shapes scaled about the page's corner go back to where their own top-left corner was.
	var move job.Point
	if scale != 1 {
		move = job.Point{X: r.ownCorner.X - r.corner.X, Y: r.ownCorner.Y - r.corner.Y}
	}
	settle(r.shapes, move)

	size := tree.Size()
	art := Artwork{
		Shapes:     r.shapes,
		LayerNames: layerNames(doc.RootElement()),
		Width:      round(float64(size.Width()) * mmPerInch / dpi),
		Height:     round(float64(size.Height()) * mmPerInch / dpi),
		Hidden:     r.hidden,
		Unpainted:  r.unpainted,
		Problems:   r.problems(),
	}
	art.Warnings = append(art.Warnings, page.warnings(art.Width, art.Height)...)

	if r.images > 0 {
		art.Warnings = append(art.Warnings, fmt.Sprintf(
			"images are left out (%d here); only outlines can be drawn", r.images,
		))
	}

	return art, nil
}

func parseXML(data []byte) (*roxmltree.Document, map[string]bool, error) {
	if bytes.HasPrefix(data, []byte{0x1f, 0x8b}) {
		var err error
		if data, err = svg.DecompressSVGZ(data); err != nil {
			return nil, nil, fmt.Errorf("reading the compressed SVG: %w", err)
		}
	}

	if !utf8.Valid(data) {
		return nil, nil, errors.New("reading the SVG: it isn't UTF-8 text")
	}

	doc, err := parseText(string(data))
	if err != nil {
		return nil, nil, err
	}

	return nameLayers(doc, string(data))
}

func parseText(text string) (*roxmltree.Document, error) {
	options := roxmltree.DefaultParsingOptions()
	options.AllowDTD = true // some programs write one

	doc, err := roxmltree.ParseWithOptions(text, options)
	if err != nil {
		return nil, fmt.Errorf("reading the SVG: %w", err)
	}

	return doc, nil
}

// page is what the root of a file says about its size.
type page struct {
	hasSize  bool   // width and height are physical lengths
	viewBox  bool   // the size doesn't decide how big a pixel is
	inkscape string // the version that wrote the file, or ""
}

func readPage(root roxmltree.Node) page {
	var (
		p             page
		width, height bool
	)

	for a := range root.Attributes() {
		space, _ := a.Namespace()

		switch {
		case space == "" && a.Name() == "width":
			width = isPhysical(a.Value())
		case space == "" && a.Name() == "height":
			height = isPhysical(a.Value())
		case space == "" && a.Name() == "viewBox":
			p.viewBox = true
		case space == inkscapeSpace && a.Name() == "version":
			p.inkscape, _, _ = strings.Cut(strings.TrimSpace(a.Value()), " ")
		}
	}

	p.hasSize = width && height

	return p
}

// isPhysical reports whether a length has a unit of the real world. A pixel isn't one.
func isPhysical(length string) bool {
	length = strings.ToLower(strings.TrimSpace(length))

	for _, unit := range []string{"mm", "cm", "in", "pt", "pc", "q"} {
		if number, ok := strings.CutSuffix(length, unit); ok {
			_, err := strconv.ParseFloat(number, 64)

			return err == nil
		}
	}

	return false
}

// usesOldPixels reports whether the file's size depends on pixels, as Inkscape counted them before 0.92.
func (p page) usesOldPixels() bool {
	if p.hasSize && p.viewBox {
		return false
	}

	major, minor := p.version()

	const first96 = 92

	return major == 0 && minor >= 0 && minor < first96
}

// version returns the major and minor numbers of the Inkscape that wrote the file, or -1 for one that
// can't be read.
func (p page) version() (int, int) {
	number := func(text string) int {
		n, err := strconv.Atoi(text)
		if err != nil {
			return -1
		}

		return n
	}

	major, rest, _ := strings.Cut(p.inkscape, ".")
	minor, _, _ := strings.Cut(rest, ".")

	return number(major), number(minor)
}

func (p page) dpi() float64 {
	if p.usesOldPixels() {
		return oldDPI
	}

	return cssDPI
}

// warnings says how a size that the file doesn't settle was read.
func (p page) warnings(width, height float64) []string {
	size := fmt.Sprintf("the page is %s x %s mm", formatMM(width), formatMM(height))

	switch {
	case p.usesOldPixels():
		major, minor := p.version()

		return []string{fmt.Sprintf(
			"the SVG is from Inkscape %d.%d, which had 90 px per inch, so it's read at 90 dpi: %s", major, minor, size,
		)}
	case !p.hasSize:
		return []string{"the SVG has no physical size, so it's read at 96 px per inch: " + size}
	default:
		return nil
	}
}

// formatMM writes a length to 0.01 mm, without digits that it doesn't need.
func formatMM(mm float64) string {
	text := strconv.FormatFloat(mm, 'f', 2, 64)

	return strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
}

func linkedImage(string) (svg.ImageKind, bool) {
	// A linked image is only counted, so a single pixel stands for it.
	const pixel = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89"

	return svg.ImageKindPNG(pixel), true
}

// anyFont gives every text a font. The library drops a text whose font it can't find, and then nobody
// would know that it's missing from the job.
type anyFont struct{}

func (anyFont) SelectFont(*svg.Font) (svg.FontKey, bool) { return 1, true }

func (anyFont) SelectFallback(rune, *svg.Font, []svg.FontKey) (svg.FontKey, bool) { return 0, false }

func (anyFont) Load(svg.FontKey) (svg.FontData, bool) { return svg.NewFontData(goregular.TTF, 0), true }

// reader collects what is in a tree.
type reader struct {
	mmPerPixel          float64
	scale               float64
	corner, ownCorner   job.Point         // the top-left one of all shapes' bounding box, scaled and not
	named               map[string]*Layer // the groups that have a name, by id
	open                []*Layer          // those that are being read
	shapes              []Shape
	hidden, unpainted   int
	texts, clips, masks []string // the ids of what can't be reproduced, "" without one
	filters             []string // likewise
	transforms          []string // likewise, of what CSS moves
	images              int
}

func (r *reader) group(g *svg.Group) {
	for _, node := range g.Children() {
		switch node := node.(type) {
		case *svg.Group:
			r.childGroup(node)
		case *svg.Path:
			r.path(node)
		case *svg.Text:
			if isShown(node) {
				r.texts = append(r.texts, node.ID())
			}
		case *svg.Image:
			if node.IsVisible() {
				r.images++
			}
		}
	}
}

// childGroup reads a group, and notes a clip or a mask that changes what it shows.
func (r *reader) childGroup(g *svg.Group) {
	if g.Opacity() == 0 {
		return // nothing in it is seen
	}

	before := len(r.shapes)

	if layer, ok := r.named[g.ID()]; ok {
		r.open = append(r.open, layer)
		r.group(g)
		r.open = r.open[:len(r.open)-1]
	} else {
		r.group(g)
	}

	added := r.shapes[before:]
	if len(added) == 0 {
		return
	}

	if len(g.Filters()) > 0 {
		r.filters = append(r.filters, nodeID(g))
	}

	if _, ok := g.Mask(); ok {
		r.masks = append(r.masks, nodeID(g))
	}

	if clip, ok := g.ClipPath(); ok && !r.keepsAll(clip, g, added) {
		r.clips = append(r.clips, nodeID(g))
	}
}

// nodeID returns the id of a node, or of the first thing in it that has one.
func nodeID(node svg.Node) string {
	group, ok := node.(*svg.Group)
	if !ok || group.ID() != "" {
		return node.ID()
	}

	for _, child := range group.Children() {
		if id := nodeID(child); id != "" {
			return id
		}
	}

	return ""
}

// isShown reports whether any of a text would be seen.
func isShown(text *svg.Text) bool {
	for _, chunk := range text.Chunks() {
		for _, span := range chunk.Spans() {
			_, filled := span.Fill()
			_, stroked := span.Stroke()

			if span.IsVisible() && (filled || stroked) {
				return true
			}
		}
	}

	return false
}

func (r *reader) problems() []string {
	var problems []string

	add := func(ids []string, format string) {
		if len(ids) > 0 {
			problems = append(problems, fmt.Sprintf(format, describe(ids)))
		}
	}

	add(r.texts, "text can't be drawn (%s); turn it into paths, in Inkscape with Path > Object to Path")
	add(r.clips, "clipping isn't supported (%s); release the clip and trim the paths themselves. A nested svg "+
		"or a symbol clips too, if something sticks out of it")
	add(r.masks, "masks aren't supported (%s); release the mask and trim the paths themselves")
	add(r.filters, "filters aren't supported (%s); remove the filter, in Inkscape with Filters > Remove Filters")
	add(r.transforms, "CSS transforms aren't read (%s); put them in transform attributes, or save the file "+
		"again with Inkscape")

	return problems
}

// describe says how many things there are, and which of them have an id.
func describe(ids []string) string {
	var named []string

	for _, id := range ids {
		if id != "" && !strings.HasPrefix(id, givenID) {
			named = append(named, strconv.Quote(id))
		}
	}

	text := strconv.Itoa(len(ids)) + " here"
	if len(named) > 0 {
		text += ": " + strings.Join(named, ", ")
	}

	return text
}
