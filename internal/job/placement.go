// SPDX-License-Identifier: GPL-3.0-or-later

package job

import "math"

// Placement is where a job's artwork goes on the mat. It applies to every pass alike.
type Placement struct {
	// Scale is how much larger than in its file the artwork is. The artwork has to be read at this size, so
	// that curves and joins are as exact as they should be: New doesn't apply it. 0 means 1.
	Scale  float64
	Rotate float64 // degrees clockwise
	Offset Point

	// Columns and Rows are how many copies go across and down, and Gap is the room between their bounding
	// boxes. 0 columns or rows means 1.
	Columns, Rows int
	Gap           float64
}

// Grid returns how many copies go across and down.
func (p Placement) Grid() (int, int) { return max(p.Columns, 1), max(p.Rows, 1) }

// copies returns the shapes once for each copy, row by row, with one copy finished before the next begins.
func copies(shapes []Shape, columns, rows int, step Point) []Shape {
	all := make([]Shape, 0, len(shapes)*columns*rows)

	for row := range rows {
		for column := range columns {
			move := mapping{cos: 1, move: Point{X: float64(column) * step.X, Y: float64(row) * step.Y}}
			for _, shape := range shapes {
				all = append(all, move.apply(shape))
			}
		}
	}

	return all
}

// mapping is where a placement takes a point: turned about the origin, and then moved.
type mapping struct {
	sin, cos float64
	move     Point
}

// mapping returns the map for the artwork, and the width and height that the artwork then has. Turning keeps
// the top-left corner of the artwork's bounding box where it is, and the offset then moves the result.
func (p Placement) mapping(artwork []Shape) (mapping, Point) {
	const turn = 360.0

	// Whole turns are taken off first, so that a huge number of degrees doesn't overflow.
	sin, cos := math.Sincos(math.Mod(p.Rotate, turn) / turn * 2 * math.Pi)
	m := mapping{sin: sin, cos: cos}

	turned := make([]Shape, 0, len(artwork))
	for _, shape := range artwork {
		turned = append(turned, m.apply(shape))
	}

	before, _ := Bounds(artwork)
	after, end := Bounds(turned)
	m.move = Point{X: before.X - after.X + p.Offset.X, Y: before.Y - after.Y + p.Offset.Y}

	return m, Point{X: end.X - after.X, Y: end.Y - after.Y}
}

func (m mapping) apply(shape Shape) Shape {
	placed := make(Shape, 0, len(shape))
	for _, p := range shape {
		// Down is positive, so this turns clockwise.
		placed = append(placed, Point{X: p.X*m.cos - p.Y*m.sin + m.move.X, Y: p.X*m.sin + p.Y*m.cos + m.move.Y})
	}

	return placed
}
