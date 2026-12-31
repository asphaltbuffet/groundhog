// SPDX-License-Identifier: GPL-3.0-or-later

// Package job builds what a cutter is asked to draw or cut. It does no input or output. Lengths are in
// millimeters.
package job

import (
	"errors"
	"fmt"
	"math"
)

// Point is a place on the mat, measured from the top-left corner of the cutting area.
type Point struct {
	X float64 // across the mat
	Y float64 // down the mat
}

// Shape is an outline that a tool follows, as the ends of its straight lines. A closed one ends where
// it starts.
type Shape []Point

// Tool is what touches the material.
type Tool struct {
	Name        string
	Holder      int
	Code        string // what the cutter reports for it
	BladeOffset int    // how far a blade's tip trails behind, as the cutter's own number
}

// Pen returns the tool that draws.
func Pen() Tool { return Tool{Name: "pen", Holder: 1, Code: "7", BladeOffset: 0} }

// Pass is one part of a job. Its settings are final, so nothing needs to look at the preset again.
type Pass struct {
	Preset string // where the settings came from
	Tool   Tool
	Force  int // the cutter's own number
	Speed  int // cm/s
	Repeat int // how often each shape is done before the next one begins
	Shapes []Shape

	Selects string // what chose the shapes, such as a color; "" for every shape
	Layers  int    // how many layers share the name that chose them; 0 if no layer did

	Cleanup Cleanup // how the shapes were made from the artwork's
}

// Length returns how long the pass's shapes are together, each counted once.
func (p Pass) Length() float64 {
	var length float64

	for _, shape := range p.Shapes {
		for i := 1; i < len(shape); i++ {
			length += math.Hypot(shape[i].X-shape[i-1].X, shape[i].Y-shape[i-1].Y)
		}
	}

	return length
}

// Job is everything that is sent to the cutter for one piece of artwork.
type Job struct {
	Mat       Mat
	Placement Placement
	// Correction is for the cutter only. The shapes here are as intended, without it.
	Correction Correction
	Passes     []Pass // in order, with their shapes where they go on the mat

	// LeftOut are the artwork's shapes that no pass has, where they would be. The tool doesn't follow them.
	LeftOut []Shape
}

// New returns a job that draws or cuts the passes' shapes at the given placement. The artwork is every
// visible shape, whether or not a pass has it: its bounding box is what the placement goes by. Those that
// no pass has are given as left out, and are placed and copied too, but need not fit. It is an
// error if any movement, once corrected, would leave the mat's cutting area, or if there is nothing to
// move along.
func New(
	mat Mat, placement Placement, correction Correction, artwork []Shape, passes []Pass, leftOut []Shape,
) (Job, error) {
	job := Job{Mat: mat, Placement: placement, Correction: correction}

	place, size := placement.mapping(artwork)

	for _, pass := range passes {
		shapes := make([]Shape, 0, len(pass.Shapes))
		for _, shape := range pass.Shapes {
			shapes = append(shapes, place.apply(shape))
		}

		pass.Shapes = shapes
		job.Passes = append(job.Passes, pass)
	}

	for _, shape := range leftOut {
		job.LeftOut = append(job.LeftOut, place.apply(shape))
	}

	lo, hi := job.bounds()

	// Without a point, the bounds would be infinite and fit any mat.
	if lo.X > hi.X {
		return Job{}, errors.New("there is nothing to draw")
	}

	// Checked before the copies are made, so that far too many of them are refused and not built.
	columns, rows := placement.Grid()
	step := Point{X: size.X + placement.Gap, Y: size.Y + placement.Gap}
	hi = Point{X: hi.X + float64(columns-1)*step.X, Y: hi.Y + float64(rows-1)*step.Y}

	if err := job.checkFit(lo, hi); err != nil {
		return Job{}, err
	}

	for i := range job.Passes {
		job.Passes[i].Shapes = copies(job.Passes[i].Shapes, columns, rows, step)
	}

	job.LeftOut = copies(job.LeftOut, columns, rows, step)

	return job, nil
}

// Tool returns the tool that the job needs. Every pass uses the same one.
func (j Job) Tool() Tool { return j.Passes[0].Tool }

// Size returns the width and height of everything in the job.
func (j Job) Size() (float64, float64) {
	lo, hi := j.bounds()

	return hi.X - lo.X, hi.Y - lo.Y
}

// checkFit returns an error if the corners of what the job covers aren't both on the mat.
func (j Job) checkFit(lo, hi Point) error {
	const rounding = 1e-6 // sums of decimal fractions aren't exact

	covers := "the job covers"
	if !j.Correction.IsNone() {
		covers = "with the scale correction, the job covers"
	}

	lo, hi = j.Correction.Point(lo), j.Correction.Point(hi)

	if lo.X >= -rounding && lo.Y >= -rounding && hi.X <= j.Mat.Width+rounding && hi.Y <= j.Mat.Height+rounding {
		return nil
	}

	return fmt.Errorf(
		"%s %.9g to %.9g mm across and %.9g to %.9g mm down, but the cutting area of the %s mat "+
			"is only %g x %g mm",
		covers, lo.X, hi.X, lo.Y, hi.Y, j.Mat.Name, j.Mat.Width, j.Mat.Height,
	)
}

// bounds returns the top-left and bottom-right corners of everything in the job.
func (j Job) bounds() (Point, Point) {
	var shapes []Shape
	for _, pass := range j.Passes {
		shapes = append(shapes, pass.Shapes...)
	}

	return Bounds(shapes)
}

// Bounds returns the top-left and bottom-right corners of the shapes together. Without a point, the first
// is infinitely far beyond the second.
func Bounds(shapes []Shape) (Point, Point) {
	lo := Point{X: math.Inf(1), Y: math.Inf(1)}
	hi := Point{X: math.Inf(-1), Y: math.Inf(-1)}

	for _, shape := range shapes {
		for _, p := range shape {
			lo = Point{X: min(lo.X, p.X), Y: min(lo.Y, p.Y)}
			hi = Point{X: max(hi.X, p.X), Y: max(hi.Y, p.Y)}
		}
	}

	return lo, hi
}
