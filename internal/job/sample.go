// SPDX-License-Identifier: GPL-3.0-or-later

package job

import "math"

// flatness is how far a straight line may be from the curve it stands for.
const flatness = 0.02

// SampleShapes returns the artwork of a test cut or test drawing: a circle centered in a square. The
// circle comes first, because cutting the square first could let the material shift.
func SampleShapes() []Shape {
	const (
		side     = 10.0
		center   = side / 2
		diameter = 6.0
	)

	square := Shape{{0, 0}, {side, 0}, {side, side}, {0, side}, {0, 0}}

	return []Shape{circle(Point{X: center, Y: center}, diameter/2), square} //nolint:mnd // half a diameter
}

// circle returns a closed shape of straight lines whose ends are on the circle.
func circle(center Point, radius float64) Shape {
	const quarters = 4 // with a multiple of 4 lines, the shape is as wide and high as the circle

	// A line that spans twice this angle is exactly as far from the circle as allowed.
	halfSpan := math.Acos(1 - flatness/radius)
	lines := quarters * int(math.Ceil(math.Pi/halfSpan/quarters))

	shape := make(Shape, 0, lines+1)

	for i := range lines {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(lines))
		shape = append(shape, Point{X: center.X + radius*cos, Y: center.Y + radius*sin})
	}

	return append(shape, shape[0])
}
