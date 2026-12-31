// SPDX-License-Identifier: GPL-3.0-or-later

// Package artwork reads artwork files. Only this package knows the library that reads them, and it does no
// input or output. Lengths are in millimeters.
package artwork

import (
	"slices"

	"github.com/asphaltbuffet/groundhog/internal/job"
)

// Artwork is what a file holds that a tool can follow, and what is wrong with the rest of it.
type Artwork struct {
	// Shapes are everything visible, where it is on the page.
	Shapes []Shape

	// LayerNames are the names of the file's Inkscape layers, those without a visible shape too.
	LayerNames map[string]bool

	// Width and Height are the size of the page.
	Width, Height float64

	// Hidden and Unpainted count what is left out: what is hidden, and what has neither stroke nor fill.
	// What a clone leaves out counts as one or as each of its shapes, depending on how it was left out.
	Hidden, Unpainted int

	// Problems are what can't be reproduced, each with its fix. No job may use artwork that has any.
	Problems []string

	// Warnings are what the user should know before using the artwork.
	Warnings []string
}

// Shape is one outline in the artwork, with what a pass can choose it by.
type Shape struct {
	// Outline is where the shape is. Curves are straight lines within 0.02 mm of them.
	Outline job.Shape

	// Color is the stroke's, or the fill's if there is no stroke, as "#rrggbb". It is "" for a gradient
	// or a pattern.
	Color string

	// Layers are the groups that the shape is in, the outermost first.
	Layers []*Layer
}

// Layer is a group in the file that has a name. Two groups may have the same one.
type Layer struct {
	Name     string // its Inkscape layer name, or else its id
	Inkscape bool   // the name is that of an Inkscape layer
	ID       string // the group's own id, or "" without one
}

// Outlines returns where the shapes are.
func (a Artwork) Outlines() []job.Shape {
	outlines := make([]job.Shape, 0, len(a.Shapes))
	for _, shape := range a.Shapes {
		outlines = append(outlines, shape.Outline)
	}

	return outlines
}

// Layer returns the layer that a shape counts as being in: its innermost Inkscape layer, or without one
// the innermost group that has a name. It is nil for a shape in none.
func (s Shape) Layer() *Layer {
	for _, layer := range slices.Backward(s.Layers) {
		if layer.Inkscape {
			return layer
		}
	}

	if len(s.Layers) == 0 {
		return nil
	}

	return s.Layers[len(s.Layers)-1]
}

// Painted returns the shapes for a job to tidy, each with its [Shape.Layer].
func (a Artwork) Painted() []job.PaintedShape {
	painted := make([]job.PaintedShape, 0, len(a.Shapes))
	for _, shape := range a.Shapes {
		painted = append(painted, job.PaintedShape{Shape: shape.Outline, Color: shape.Color, Layer: shape.Layer()})
	}

	return painted
}

// Extent returns the width and height of what the shapes cover together.
func (a Artwork) Extent() (float64, float64) {
	if len(a.Shapes) == 0 {
		return 0, 0
	}

	lo, hi := job.Bounds(a.Outlines())

	return hi.X - lo.X, hi.Y - lo.Y
}
