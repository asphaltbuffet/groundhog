// SPDX-License-Identifier: GPL-3.0-or-later

package job

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// joinWithin is how far apart two ends of open lines may be and still be joined, in mm.
const joinWithin = 0.05

// rounding is how far a distance may be over its limit, as sums of decimal fractions aren't exact.
const rounding = 1e-9

// The ends of line i are numbered 2i, its start, and 2i+1, so that end^1 is the other one of the same line.
const endsPerLine = 2

// segmentPoints is how many points a single straight line has.
const segmentPoints = 2

// PaintedShape is a shape of the artwork, with what decides which others it may be joined to.
type PaintedShape struct {
	Shape Shape
	Color string
	Layer any // shapes are only joined if this is the same, so it must be comparable
}

// Cleanup is what tidying a pass's shapes did to them.
type Cleanup struct {
	Joined  int  // lines that were joined
	Into    int  // the shapes that they became
	NoJoin  bool // joining was turned off
	Dropped int  // duplicates that are left out
}

// Tidy returns the shapes of one pass. Of identical ones, only the first is used. Then open shapes whose
// ends meet are joined, if they have the same color and layer and no third end is there, unless noJoin
// turns that off. A shape comes after those inside it, and otherwise in the file's order.
func Tidy(painted []PaintedShape, noJoin bool) ([]Shape, Cleanup) {
	// Duplicates go first: two copies of a line have ends that meet.
	kept := unique(painted, func(p PaintedShape) Shape { return p.Shape })
	dropped := len(painted) - len(kept)

	var (
		shapes  []Shape
		cleanup Cleanup
	)

	if noJoin {
		for _, p := range kept {
			shapes = append(shapes, p.Shape)
		}

		cleanup.NoJoin = true
	} else {
		shapes, cleanup = join(kept)
	}

	// Joining can make a shape that the file also has whole.
	whole := unique(shapes, func(s Shape) Shape { return s })
	cleanup.Dropped = dropped + len(shapes) - len(whole)

	return innerFirst(whole), cleanup
}

// identical is how far apart the points of identical shapes may be, in mm. It is far less than the
// cutter's step, but more than the rounding of the same curve from its other end.
const identical = 0.001

// unique returns the items without those whose shape an earlier one has.
func unique[T any](items []T, shapeOf func(T) Shape) []T {
	var kept []T

	seen := shapeSet{}

	for _, item := range items {
		if shape := shapeOf(item); !seen.has(shape) {
			seen.add(shape)
			kept = append(kept, item)
		}
	}

	return kept
}

// shapeSet finds identical shapes, by where the middle of each one is.
type shapeSet map[shapeKey][]Shape

type shapeKey struct {
	points int
	x, y   int // where the middle of the shape is
}

// Between identical shapes the middle differs by at most half a cell, so rounding puts them in the same
// cell or the next.
const shapeCell = 2 * identical

// place returns a shape as it is compared, and its cell.
func place(shape Shape) (Shape, shapeKey) {
	shape = plain(shape)
	lo, hi := Bounds([]Shape{shape})

	return shape, shapeKey{
		len(shape), int(math.Floor((lo.X/2 + hi.X/2) / shapeCell)), int(math.Floor((lo.Y/2 + hi.Y/2) / shapeCell)),
	}
}

func (s shapeSet) add(shape Shape) {
	shape, key := place(shape)
	s[key] = append(s[key], shape)
}

// has reports whether the set has a shape identical to this one.
func (s shapeSet) has(shape Shape) bool {
	shape, key := place(shape)
	equal := func(other Shape) bool { return sameShape(shape, other) }

	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if slices.ContainsFunc(s[shapeKey{key.points, key.x + dx, key.y + dy}], equal) {
				return true
			}
		}
	}

	return false
}

// Shared returns how many of the shapes are identical to one of the others, in either direction. Identical
// ones among them count once.
func Shared(others, shapes []Shape) int {
	all, counted := shapeSet{}, shapeSet{}
	added := map[string]bool{}

	// Near duplicates may each be identical to different shapes, so only exact repeats are left out, which
	// would make this slow.
	for _, other := range others {
		if exact := fmt.Sprint(other); !added[exact] {
			added[exact] = true
			all.add(other)
		}
	}

	count := 0

	for _, shape := range shapes {
		if all.has(shape) && !counted.has(shape) {
			counted.add(shape)
			count++
		}
	}

	return count
}

// sharp is how far off the line between its neighbors a point must be to be on no straight run.
const sharp = 2 * identical

// plain returns a shape without the points that are on a straight run, for comparing outlines. A closed
// one doesn't begin in the middle of a run either. The result doesn't depend on the shape's direction.
func plain(shape Shape) Shape {
	if len(shape) <= segmentPoints {
		return shape
	}

	kept, from := Shape{shape[0]}, 0

	for i := 1; i < len(shape); i++ {
		// A point this far off the line between its neighbors is on no straight run. Ending the runs at these
		// keeps them short where a shape zigzags.
		if i == len(shape)-1 || !onSegment(shape[i], shape[i-1], shape[i+1], sharp) {
			kept, from = straighten(kept, shape[from:i+1]), i
		}
	}

	// A closed shape with no more points than a triangle's has no other place to begin.
	const triangle = 4
	if n := len(kept); n > triangle && closed(kept) && onSegment(kept[0], kept[n-2], kept[1], identical) {
		kept = append(kept[1:n-1], kept[1])
	}

	return kept
}

// straighten appends to kept the points of a run that its outline needs, without the first. This is the
// Ramer-Douglas-Peucker method: if any point is too far from the line between the ends, the run is split at
// the farthest one.
func straighten(kept, run Shape) Shape {
	a, b := run[0], run[len(run)-1]

	var farthest float64
	for _, p := range run {
		farthest = max(farthest, offSegment(p, a, b))
	}

	if farthest <= identical+rounding {
		return append(kept, b)
	}

	// Of those equally far, the one nearest the middle, then the one with the lowest coordinates. That is the
	// same point from either end, and splits evenly.
	middle := Point{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2} //nolint:mnd // halfway
	split, best := 0, math.Inf(1)

	for i := 1; i < len(run)-1; i++ {
		p := run[i]
		if offSegment(p, a, b) < farthest-rounding {
			continue
		}

		off := math.Hypot(p.X-middle.X, p.Y-middle.Y)
		if off < best-rounding || off <= best+rounding && cmp.Or(cmp.Compare(p.X, run[split].X),
			cmp.Compare(p.Y, run[split].Y)) < 0 {
			split, best = i, off
		}
	}

	return straighten(straighten(kept, run[:split+1]), run[split:])
}

// sameShape reports whether two shapes of as many points follow the same outline, in either direction. A
// closed one may begin at any of its points.
func sameShape(a, b Shape) bool {
	// matches compares the first n points of a with those of b, read around from the given one.
	matches := func(n, from, step int) bool {
		for i := range n {
			if !near(a[i], b[((from+step*i)%n+n)%n], identical) {
				return false
			}
		}

		return true
	}

	if !closed(a) || !closed(b) {
		return matches(len(a), 0, 1) || matches(len(a), len(a)-1, -1)
	}

	corners := len(a) - 1 // the last point is the first again

	for from := range corners {
		if near(a[0], b[from], identical) && (matches(corners, from, 1) || matches(corners, from, -1)) {
			return true
		}
	}

	return false
}

func closed(shape Shape) bool { return len(shape) > 2 && shape[0] == shape[len(shape)-1] }

func near(a, b Point, within float64) bool {
	return math.Hypot(a.X-b.X, a.Y-b.Y) <= within+rounding
}

// offSegment returns how far p is from the straight line from a to b.
func offSegment(p, a, b Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y

	var along float64
	if squared := dx*dx + dy*dy; squared > 0 {
		along = min(1, max(0, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/squared))
	}

	return math.Hypot(p.X-a.X-along*dx, p.Y-a.Y-along*dy)
}

// onSegment reports whether p is within the given distance of the straight line from a to b.
func onSegment(p, a, b Point, within float64) bool { return offSegment(p, a, b) <= within+rounding }

func endPoint(lines []PaintedShape, end int) Point {
	shape := lines[end/endsPerLine].Shape

	return shape[(end%endsPerLine)*(len(shape)-1)]
}

// What partners has for an end that isn't joined, while it looks and in its result.
const (
	alone = -1
	crowd = -2 // more than one other end is near
)

// partners returns for each end the one that it is joined to, or alone. Two ends are joined if each is the
// only other end near the other, with the same color and layer.
func partners(lines []PaintedShape) []int {
	meets := nearEnds(lines)

	joined := make([]int, len(meets))
	for end, other := range meets {
		joined[end] = alone
		if other >= 0 && meets[other] == end {
			joined[end] = other
		}
	}

	// The two ends of a single straight line would only make it go there and back.
	for i, line := range lines {
		start := i * endsPerLine
		if joined[start] == start+1 && len(line.Shape) == segmentPoints {
			joined[start], joined[start+1] = alone, alone
		}
	}

	return joined
}

// matching reports whether two ends are near each other, on shapes with the same color and layer. A
// gradient or a pattern is no color, so only the two ends of one shape match without one.
func matching(lines []PaintedShape, a, b int) bool {
	first, second := lines[a/endsPerLine], lines[b/endsPerLine]

	colored := first.Color != "" || a/endsPerLine == b/endsPerLine

	return colored && first.Color == second.Color && first.Layer == second.Layer &&
		near(endPoint(lines, a), endPoint(lines, b), joinWithin)
}

// nearEnds returns for each end of an open line the one other end near it, or alone or crowd.
func nearEnds(lines []PaintedShape) []int {
	// Wider than joinWithin, so that two ends that far apart are in the same cell or neighboring ones.
	const cellSize = 2 * joinWithin

	type cell struct{ x, y int }

	meets := make([]int, len(lines)*endsPerLine)
	grid := map[cell][]int{} // the ends that have been looked at, by where they are

	meet := func(a, b int) {
		if meets[a] == alone {
			meets[a] = b
		} else {
			meets[a] = crowd
		}
	}

	for b := range meets {
		meets[b] = alone

		if closed(lines[b/endsPerLine].Shape) {
			continue
		}

		to := endPoint(lines, b)
		at := cell{int(math.Floor(to.X / cellSize)), int(math.Floor(to.Y / cellSize))}

		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				for _, a := range grid[cell{at.x + dx, at.y + dy}] {
					if matching(lines, a, b) {
						meet(a, b)
						meet(b, a)
					}
				}
			}
		}

		grid[at] = append(grid[at], b)
	}

	return meets
}

// Add counts in what was done to another pass.
func (c *Cleanup) Add(other Cleanup) {
	c.Joined += other.Joined
	c.Into += other.Into
	c.NoJoin = c.NoJoin || other.NoJoin
	c.Dropped += other.Dropped
}

// join follows the joined ends from line to line. Each result takes the place of the first of its lines
// in the file, and is drawn in that line's direction.
func join(lines []PaintedShape) ([]Shape, Cleanup) {
	var (
		shapes  []Shape
		cleanup Cleanup
	)

	joined := partners(lines)
	done := make([]bool, len(lines))

	for i := range lines {
		if done[i] {
			continue
		}

		shape, count, ring := follow(lines, joined, chainStart(joined, i), done)
		if count > 1 || ring {
			cleanup.Joined += count
			cleanup.Into++
		}

		shapes = append(shapes, shape)
	}

	return shapes, cleanup
}

// chainStart returns the end where the chain with line i begins. A ring begins where line i does.
func chainStart(joined []int, i int) int {
	start := i * endsPerLine

	for end := start; joined[end] >= 0; {
		end = joined[end] ^ 1
		if end/endsPerLine == i {
			return start
		}

		if joined[end] < 0 {
			return end
		}
	}

	return start
}

// follow makes one shape of the lines from the given end on, and marks them done. It also returns how
// many there are, and whether they make a ring, which the shape then closes.
func follow(lines []PaintedShape, joined []int, from int, done []bool) (Shape, int, bool) {
	var (
		shape Shape
		count int
		end   = from
	)

	for end >= 0 && !done[end/endsPerLine] {
		points := lines[end/endsPerLine].Shape
		if end%endsPerLine == 1 {
			points = slices.Clone(points)
			slices.Reverse(points)
		}

		if len(shape) > 0 && shape[len(shape)-1] == points[0] {
			points = points[1:]
		}

		shape = append(shape, points...)
		done[end/endsPerLine] = true
		count++

		end = joined[end^1]
	}

	ring := end >= 0
	if ring && shape[len(shape)-1] != shape[0] {
		shape = append(shape, shape[0])
	}

	return shape, count, ring
}
