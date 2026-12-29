// SPDX-License-Identifier: GPL-3.0-or-later

package job

import (
	"math"
	"slices"
)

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
		// The middle of a line finds one that leaves the shape between two points of its outline.
		samples := []Point{p}

		if i > 0 {
			from := inner[i-1]
			samples = append(samples, Point{X: (from.X + p.X) / 2, Y: (from.Y + p.Y) / 2}) //nolint:mnd // halfway

			if crosses(outer, from, p) {
				return false
			}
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
		a, b := shape[i-1], shape[i]
		dx, dy := b.X-a.X, b.Y-a.Y

		var along float64
		if squared := dx*dx + dy*dy; squared > 0 {
			along = min(1, max(0, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/squared))
		}

		if near(p, Point{X: a.X + along*dx, Y: a.Y + along*dy}, onOutline) {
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

// crosses reports whether the line from a to b goes through the outline, from clearly one side of one of
// its lines to clearly the other.
func crosses(shape Shape, a, b Point) bool {
	// side is how far p is from the line through from and to, with a sign for which side of it.
	side := func(from, to, p Point) float64 {
		length := math.Hypot(to.X-from.X, to.Y-from.Y)
		if length == 0 {
			return 0
		}

		return ((to.X-from.X)*(p.Y-from.Y) - (to.Y-from.Y)*(p.X-from.X)) / length
	}

	apart := func(s, t float64) bool { return min(s, t) < -onOutline && max(s, t) > onOutline }

	for i := 1; i < len(shape); i++ {
		c, d := shape[i-1], shape[i]
		if apart(side(c, d, a), side(c, d, b)) && apart(side(a, b, c), side(a, b, d)) {
			return true
		}
	}

	return false
}
