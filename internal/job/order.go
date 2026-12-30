// SPDX-License-Identifier: GPL-3.0-or-later

package job

import "slices"

// onOutline is how close to a shape's outline a point counts as on it, in mm. Two outlines of the same
// curve, begun at different places, are up to this far apart.
const onOutline = 0.02

// innerFirst returns the shapes with each one after all those that it contains. Otherwise they keep their
// order: the next is always the first whose contents are all done.
func innerFirst(shapes []Shape) []Shape {
	boxes := make([][2]Point, len(shapes))
	for i, shape := range shapes {
		boxes[i][0], boxes[i][1] = Bounds([]Shape{shape})
	}

	within := func(a, b int) bool {
		return boxes[a][0].X >= boxes[b][0].X-onOutline && boxes[a][0].Y >= boxes[b][0].Y-onOutline &&
			boxes[a][1].X <= boxes[b][1].X+onOutline && boxes[a][1].Y <= boxes[b][1].Y+onOutline
	}

	contents := make([]int, len(shapes)) // how many of those inside a shape aren't done yet
	around := make([][]int, len(shapes)) // the shapes that each one is inside

	for outer, shape := range shapes {
		if !closed(shape) {
			continue
		}

		for inner := range shapes {
			if inner != outer && within(inner, outer) && contains(shape, shapes[inner]) {
				contents[outer]++
				around[inner] = append(around[inner], outer)
			}
		}
	}

	return sortByContents(shapes, contents, around)
}

// sortByContents returns the first shape whose contents are all done, over and over. Shapes drawn to fool
// [contains] can each seem to be inside the other; then the first that is left goes next.
func sortByContents(shapes []Shape, contents []int, around [][]int) []Shape {
	ordered := make([]Shape, 0, len(shapes))
	done := make([]bool, len(shapes))

	for next := 0; len(ordered) < len(shapes); {
		if next == len(shapes) {
			next = slices.Index(done, false)
			contents[next] = 0
		}

		if done[next] || contents[next] > 0 {
			next++

			continue
		}

		ordered = append(ordered, shapes[next])
		done[next] = true

		first := next + 1

		for _, outer := range around[next] {
			contents[outer]--
			if contents[outer] <= 0 && !done[outer] {
				first = min(first, outer)
			}
		}

		next = first
	}

	return ordered
}

// contains reports whether the inner shape is inside the closed one. It may touch the outline, but not
// cross it, and it isn't inside if all of it is on the outline.
func contains(outer, inner Shape) bool {
	inside := false

	for i, p := range inner {
		// The points between find a line that leaves the shape between two of its own points.
		samples := []Point{p}

		if i > 0 {
			samples = append(samples, middles(outer, inner[i-1], p)...)
		}

		for _, sample := range samples {
			switch {
			case onEdge(outer, sample):
			case encloses(outer, sample):
				inside = true
			default:
				return false
			}
		}
	}

	return inside
}

func onEdge(shape Shape, p Point) bool {
	for i := 1; i < len(shape); i++ {
		if onSegment(p, shape[i-1], shape[i], onOutline) {
			return true
		}
	}

	return false
}

// encloses reports whether a point is inside a closed shape: a line from it to the right then crosses the
// outline an odd number of times.
func encloses(shape Shape, p Point) bool {
	inside := false

	for i := 1; i < len(shape); i++ {
		a, b := shape[i-1], shape[i]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < a.X+(p.Y-a.Y)/(b.Y-a.Y)*(b.X-a.X) {
			inside = !inside
		}
	}

	return inside
}

// middles returns the middle of each piece of the line from a to b, cut wherever it meets the outline, so
// that each piece that is outside has a point there.
func middles(shape Shape, a, b Point) []Point {
	dx, dy := b.X-a.X, b.Y-a.Y
	at := func(t float64) Point { return Point{X: a.X + t*dx, Y: a.Y + t*dy} }
	cuts := []float64{0, 1}
	cut := func(t float64) {
		if t > 0 && t < 1 {
			cuts = append(cuts, t)
		}
	}

	for i := 1; i < len(shape); i++ {
		c := shape[i-1]
		ex, ey := shape[i].X-c.X, shape[i].Y-c.Y

		// A corner of the outline on the line.
		if squared := dx*dx + dy*dy; squared > 0 {
			if t := ((c.X-a.X)*dx + (c.Y-a.Y)*dy) / squared; near(c, at(t), onOutline) {
				cut(t)
			}
		}

		// A side of the outline that the line meets.
		if across := dx*ey - dy*ex; across != 0 {
			if u := ((c.X-a.X)*dy - (c.Y-a.Y)*dx) / across; u >= 0 && u <= 1 {
				cut(((c.X-a.X)*ey - (c.Y-a.Y)*ex) / across)
			}
		}
	}

	slices.Sort(cuts)

	points := make([]Point, 0, len(cuts)-1)
	for i := 1; i < len(cuts); i++ {
		points = append(points, at((cuts[i-1]+cuts[i])/2)) //nolint:mnd // halfway
	}

	return points
}
