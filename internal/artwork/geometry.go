// SPDX-License-Identifier: GPL-3.0-or-later

package artwork

import (
	"fmt"
	"math"
	"slices"

	"github.com/xo/okage/path"
	"github.com/xo/okage/svg"

	"github.com/asphaltbuffet/groundhog/internal/job"
)

// flatness is how far a straight line may be from the curve it stands for, in mm. It is a little under
// 0.02, which leaves room for the rounding of its ends.
const flatness = 0.019

// affine maps a point to (a x + c y + e, b x + d y + f).
type affine struct{ a, b, c, d, e, f float64 }

func scaling(by float64) affine { return affine{a: by, d: by} }

func fromTransform(t svg.Transform) affine {
	return affine{
		a: float64(t.SX), b: float64(t.KY), c: float64(t.KX), d: float64(t.SY),
		e: float64(t.TX), f: float64(t.TY),
	}
}

// then returns the map that applies m first, and then next.
func (m affine) then(next affine) affine {
	return affine{
		a: next.a*m.a + next.c*m.b,
		b: next.b*m.a + next.d*m.b,
		c: next.a*m.c + next.c*m.d,
		d: next.b*m.c + next.d*m.d,
		e: next.a*m.e + next.c*m.f + next.e,
		f: next.b*m.e + next.d*m.f + next.f,
	}
}

func (m affine) apply(p path.Point) job.Point {
	x, y := float64(p.X), float64(p.Y)

	return job.Point{X: m.a*x + m.c*y + m.e, Y: m.b*x + m.d*y + m.f}
}

// toPage returns the map through the transforms, in order, and then to millimeters.
func (r *reader) toPage(transforms ...svg.Transform) affine {
	m := scaling(1)
	for _, t := range transforms {
		m = m.then(fromTransform(t))
	}

	return m.then(scaling(r.mmPerPixel))
}

// path adds a path's outlines, or counts it as left out.
func (r *reader) path(p *svg.Path) {
	fill, filled := p.Fill()
	stroke, stroked := p.Stroke()

	var paint svg.Paint

	switch {
	case stroked:
		paint = stroke.Paint()
	case filled:
		paint = fill.Paint()
	default:
		r.unpainted++

		return
	}

	if !p.IsVisible() {
		r.hidden++

		return
	}

	var color string
	if c, plain := paint.(svg.Color); plain {
		color = fmt.Sprintf("#%02x%02x%02x", c.Red, c.Green, c.Blue)
	}

	toPage := r.toPage(p.AbsTransform())
	scaled := outlines(p.Data(), toPage, filled)

	// The corners of the bounding box of everything, at the size asked for and at the artwork's own. The
	// second is measured on its own lines: shrinking can flatten away how far a curve goes.
	r.corner = lowest(r.corner, scaled)
	if r.scale != 1 {
		r.ownCorner = lowest(r.ownCorner, outlines(p.Data(), toPage.then(scaling(1/r.scale)), filled))
	}

	for _, shape := range scaled {
		for i, point := range shape {
			shape[i] = job.Point{X: round(point.X), Y: round(point.Y)}
		}

		r.shapes = append(r.shapes, Shape{Outline: shape, Color: color, Layers: slices.Clone(r.open)})
	}
}

// lowest returns the top-left corner of the point and the shapes together.
func lowest(corner job.Point, shapes []job.Shape) job.Point {
	lo, _ := job.Bounds(shapes)

	return job.Point{X: min(corner.X, lo.X), Y: min(corner.Y, lo.Y)}
}

// anchor moves shapes that were scaled about the page's corner, so that the top-left corner of their
// bounding box goes from where it is now to where it was before scaling.
func anchor(shapes []Shape, from, to job.Point) {
	for _, shape := range shapes {
		for i, p := range shape.Outline {
			shape.Outline[i] = job.Point{X: round(p.X + to.X - from.X), Y: round(p.Y + to.Y - from.Y)}
		}
	}
}

func round(mm float64) float64 { return math.Round(mm/precision)*precision + 0 } // adding 0 turns -0 into 0

// outlines returns each part of a path as straight lines, after mapping it. Mapping comes first, so that
// the lines are as close to the curve as they should be at its real size.
func outlines(p *path.Path, m affine, filled bool) []job.Shape {
	var (
		shapes []job.Shape
		shape  job.Shape
	)

	end := func() {
		// A fill has an edge back to the start, even if the path isn't closed. Two points enclose nothing.
		if filled && len(shape) > 2 && shape[0] != shape[len(shape)-1] {
			shape = append(shape, shape[0])
		}

		if len(shape) > 1 {
			shapes = append(shapes, shape)
		}

		shape = nil
	}

	points := p.Points()
	next := func() job.Point {
		point := m.apply(points[0])
		points = points[1:]

		return point
	}

	var start job.Point

	for _, verb := range p.Verbs() {
		// After a part is closed, the next one begins where that one did.
		if shape == nil && verb != path.PathVerbMove {
			shape = job.Shape{start}
		}

		switch verb {
		case path.PathVerbMove:
			end()

			start = next()
			shape = job.Shape{start}
		case path.PathVerbLine:
			shape = append(shape, next())
		case path.PathVerbQuad:
			from, control, to := shape[len(shape)-1], next(), next()
			// The same curve as a cubic.
			const third = 2.0 / 3
			shape = flatten(shape, from, toward(from, control, third), toward(to, control, third), to, 0)
		case path.PathVerbCubic:
			from := shape[len(shape)-1]
			shape = flatten(shape, from, next(), next(), next(), 0)
		case path.PathVerbClose:
			if shape[len(shape)-1] != start {
				shape = append(shape, start)
			}

			end()
		}
	}

	end()

	return shapes
}

// toward returns the point that is the given part of the way from a to b.
func toward(a, b job.Point, part float64) job.Point {
	return job.Point{X: a.X + (b.X-a.X)*part, Y: a.Y + (b.Y-a.Y)*part}
}

// flatten adds lines for a cubic Bézier curve that starts at the end of shape.
func flatten(shape job.Shape, p0, p1, p2, p3 job.Point, depth int) job.Shape {
	// A curve stays within the hull of its points, so if both control points are close to the line from
	// end to end, all of it is. The depth limit ends the splitting of numbers that are too big to compare.
	const maxDepth = 24
	if depth == maxDepth || max(distance(p1, p0, p3), distance(p2, p0, p3)) <= flatness {
		return append(shape, p3)
	}

	const half = 0.5

	p01, p12, p23 := toward(p0, p1, half), toward(p1, p2, half), toward(p2, p3, half)
	p012, p123 := toward(p01, p12, half), toward(p12, p23, half)
	middle := toward(p012, p123, half)

	shape = flatten(shape, p0, p01, p012, middle, depth+1)

	return flatten(shape, middle, p123, p23, p3, depth+1)
}

// distance returns how far p is from the line from a to b, which ends there.
func distance(p, a, b job.Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y

	var along float64
	if squared := dx*dx + dy*dy; squared > 0 {
		along = min(1, max(0, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/squared))
	}

	return math.Hypot(p.X-a.X-along*dx, p.Y-a.Y-along*dy)
}

// keepsAll reports whether a clip cuts nothing off the shapes of a group. The library clips what is in an
// svg or a symbol to its size, and some programs clip everything to the page, so such a clip is no reason
// to refuse a file. Only a rectangle whose sides are level or upright is recognized.
func (r *reader) keepsAll(clip *svg.ClipPath, g *svg.Group, shapes []Shape) bool {
	if _, ok := clip.ClipPath(); ok {
		return false
	}

	children := clip.Root().Children()
	for len(children) == 1 {
		group, ok := children[0].(*svg.Group)
		if !ok {
			break
		}

		// Something in the clip path may be clipped itself, which makes the clip smaller than it looks.
		if _, clipped := group.ClipPath(); clipped {
			return false
		}

		children = group.Children()
	}

	if len(children) != 1 {
		return false
	}

	rect, ok := children[0].(*svg.Path)
	if !ok {
		return false
	}

	toPage := r.toPage(rect.AbsTransform(), clip.Transform(), g.AbsTransform())

	lo, hi, ok := rectangle(outlines(rect.Data(), toPage, false))
	if !ok {
		return false
	}

	inside := func(p job.Point) bool {
		const slack = 2 * precision

		return p.X >= lo.X-slack && p.X <= hi.X+slack && p.Y >= lo.Y-slack && p.Y <= hi.Y+slack
	}

	return !slices.ContainsFunc(shapes, func(shape Shape) bool {
		return slices.ContainsFunc(shape.Outline, func(p job.Point) bool { return !inside(p) })
	})
}

// rectangle returns the corners of the one shape, if it is a rectangle with level and upright sides.
func rectangle(shapes []job.Shape) (job.Point, job.Point, bool) {
	const corners = 4
	if len(shapes) != 1 || len(shapes[0]) != corners+1 || shapes[0][0] != shapes[0][corners] {
		return job.Point{}, job.Point{}, false
	}

	level := func(a, b float64) bool { return math.Abs(a-b) < precision }
	shape := shapes[0]
	lo, hi := shape[0], shape[0]

	for i := range corners {
		a, b := shape[i], shape[i+1]
		if level(a.X, b.X) == level(a.Y, b.Y) { // a side changes one of the two
			return job.Point{}, job.Point{}, false
		}

		lo = job.Point{X: min(lo.X, b.X), Y: min(lo.Y, b.Y)}
		hi = job.Point{X: max(hi.X, b.X), Y: max(hi.Y, b.Y)}
	}

	return lo, hi, true
}
