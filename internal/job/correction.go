// SPDX-License-Identifier: GPL-3.0-or-later

package job

import (
	"fmt"
	"math"
)

const (
	// CalibrationLength is how long each line of the calibration drawing is meant to be.
	CalibrationLength = 200.0
	// CalibrationTolerance is how far a measured length may be off and still count as no error.
	CalibrationTolerance = 0.25

	// maxError is how far off a measured length may be, as a part of CalibrationLength. A larger error is
	// more likely a misreading than the cutter's.
	maxError = 0.05

	// MinFactor and MaxFactor are for the longest and the shortest length that are accepted, as
	// CorrectionFor rounds them.
	MinFactor = 0.952381
	MaxFactor = 1.052632

	// The calibration drawing's lines start this far from the top and left edges, and their end marks
	// reach this far to either side.
	calibrationInset = 5.0
	markReach        = 2.0

	// CalibrationMaterial is the width and height of the smallest material that holds the calibration drawing.
	CalibrationMaterial = calibrationInset + CalibrationLength + calibrationInset
)

// Correction is what lengths are multiplied by to make up for the cutter's error. It is for what is sent
// to the cutter only. A factor of 0 means 1.
type Correction struct {
	Across, Down float64
}

// IsNone reports whether the correction changes nothing.
func (c Correction) IsNone() bool { return c.Factors() == Correction{Across: 1, Down: 1} }

// Factors returns the correction with 1 where there is 0.
func (c Correction) Factors() Correction {
	if c.Across == 0 {
		c.Across = 1
	}

	if c.Down == 0 {
		c.Down = 1
	}

	return c
}

// Point returns where the cutter has to be sent for the tool to reach p.
func (c Correction) Point(p Point) Point {
	f := c.Factors()

	return Point{X: p.X * f.Across, Y: p.Y * f.Down}
}

// Shape corrects every point of a shape.
func (c Correction) Shape(shape Shape) Shape {
	corrected := make(Shape, 0, len(shape))
	for _, p := range shape {
		corrected = append(corrected, c.Point(p))
	}

	return corrected
}

// ValidFactor reports whether a factor can be the result of a plausible measurement.
func ValidFactor(factor float64) bool { return factor >= MinFactor && factor <= MaxFactor }

// CorrectionFor returns the factor for a line of CalibrationLength that was measured to be this long.
func CorrectionFor(measured float64) (float64, error) {
	const (
		rounding = 1e-9 // differences of decimal fractions aren't exact
		digits   = 1e6
	)

	switch off := math.Abs(measured - CalibrationLength); {
	case !(off <= maxError*CalibrationLength+rounding): // NaN is refused too
		return 0, fmt.Errorf(
			"%g mm is more than %g%% off %g mm; measure again, from end mark to end mark",
			measured, maxError*100, CalibrationLength, //nolint:mnd // percent
		)
	case off <= CalibrationTolerance+rounding:
		return 1, nil
	default:
		return math.Round(CalibrationLength/measured*digits) / digits, nil
	}
}

// CalibrationShapes returns the artwork of the calibration drawing: a line across and a line down, each
// followed by a short mark across each of its ends.
func CalibrationShapes() []Shape {
	const (
		start = calibrationInset
		end   = calibrationInset + CalibrationLength
		near  = start - markReach
		far   = start + markReach
	)

	return []Shape{
		{{start, start}, {end, start}},
		{{start, near}, {start, far}},
		{{end, near}, {end, far}},
		{{start, start}, {start, end}},
		{{near, start}, {far, start}},
		{{near, end}, {far, end}},
	}
}
